package web

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"
)

type DashboardPreviewLink struct {
	Href string `json:"href"`
	Name string `json:"name"`
}

type DashboardPreview struct {
	Available bool                   `json:"available"`
	Href      string                 `json:"href"`
	Name      string                 `json:"name"`
	Kind      string                 `json:"kind"`
	Alias     string                 `json:"alias,omitempty"`
	Facts     string                 `json:"facts"`
	Heading   string                 `json:"heading,omitempty"`
	Before    string                 `json:"before,omitempty"`
	Match     string                 `json:"match,omitempty"`
	After     string                 `json:"after,omitempty"`
	At        string                 `json:"at,omitempty"`
	Links     []DashboardPreviewLink `json:"links,omitempty"`
}

func DashboardPreviewHandler(names *DashboardNameIndex, passages *DashboardPassageIndex) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ref := r.URL.Query().Get("ref")
		edition, ok := referenceEdition(ref)
		if !ok || names == nil || passages == nil {
			http.NotFound(w, r)
			return
		}
		index, err := names.Read(r.Context(), edition)
		if err != nil {
			http.Error(w, "catalog names unavailable", http.StatusServiceUnavailable)
			return
		}
		var selected *DashboardNameItem
		for i := range index.Items {
			if index.Items[i].Href == ref {
				selected = &index.Items[i]
				break
			}
		}
		if selected == nil {
			http.NotFound(w, r)
			return
		}
		revision, sections, err := passages.Sections(r.Context(), edition)
		if err != nil {
			http.Error(w, "catalog passages unavailable", http.StatusServiceUnavailable)
			return
		}
		preview := DashboardPreview{Available: true, Href: ref, Name: selected.Name, Kind: selected.Kind, Alias: selected.Alias, Facts: selected.Facts}
		locator := r.URL.Query().Get("at")
		if locator != "" {
			if !restorePassage(&preview, sections, ref, locator) {
				writePreview(w, http.StatusGone, DashboardPreview{Available: false})
				return
			}
		} else if section := firstPreviewSection(sections, ref); section != nil {
			preview.Links = section.links
			end := previewEnd(section.text, 180)
			preview.Heading = section.heading
			preview.Match = section.text[:end]
			preview.At = encodePassageLocator(revision, *section, passageLocator{End: end, Opening: true})
		} else {
			writePreview(w, http.StatusOK, preview)
			return
		}
		if locator != "" && preview.At == "" {
			writePreview(w, http.StatusGone, DashboardPreview{Available: false})
			return
		}
		writePreview(w, http.StatusOK, preview)
	})
}

func referenceEdition(ref string) (string, bool) {
	if !strings.HasPrefix(ref, "/") || strings.Contains(ref, "\\") {
		return "", false
	}
	for _, edition := range []string{"5e", "5.5e"} {
		if strings.Contains(ref, "/"+edition+"/") {
			return edition, true
		}
	}
	return "", false
}

func firstPreviewSection(sections []passageSection, href string) *passageSection {
	for i := range sections {
		if sections[i].href == href && (sections[i].id == "definition" || sections[i].id == "description") && sections[i].text != "" {
			return &sections[i]
		}
	}
	for i := range sections {
		if sections[i].href == href && sections[i].text != "" && !strings.Contains(sections[i].id, "actions/") && !strings.Contains(sections[i].id, "traits/") && !strings.Contains(sections[i].id, "reactions/") {
			return &sections[i]
		}
	}
	return nil
}

func restorePassage(preview *DashboardPreview, sections []passageSection, href, encoded string) bool {
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return false
	}
	var locator passageLocator
	if json.Unmarshal(data, &locator) != nil || locator.Revision == "" || locator.Href != href {
		return false
	}
	var section *passageSection
	for i := range sections {
		if sections[i].href == href && sections[i].id == locator.Section {
			section = &sections[i]
			break
		}
	}
	if section == nil {
		return false
	}
	digest := passageSectionDigest(*section)
	if locator.Digest != base64.RawURLEncoding.EncodeToString(digest[:8]) {
		return false
	}
	preview.At = encoded
	preview.Links = section.links
	if locator.Heading {
		if locator.Start < 0 || locator.End <= locator.Start || locator.End > len(section.heading) || !utf8.RuneStart(section.heading[locator.Start]) || locator.End < len(section.heading) && !utf8.RuneStart(section.heading[locator.End]) {
			return false
		}
		preview.Heading = passageTimingHeading(section.id, section.heading)
		preview.Before = section.heading[:locator.Start]
		preview.Match = section.heading[locator.Start:locator.End]
		preview.After = passageHeadingAfter(*section, locator.End)
		return true
	}
	if locator.Start < 0 || locator.End <= locator.Start || locator.End > len(section.text) || !utf8.RuneStart(section.text[locator.Start]) || locator.End < len(section.text) && !utf8.RuneStart(section.text[locator.End]) {
		return false
	}
	start, end := locator.Start, locator.End
	preview.Heading = section.heading
	preview.Match = section.text[start:end]
	if !locator.Opening {
		preview.Before, preview.After = passageContext(section.text, start, end)
	}
	return true
}

const passageBreaks = " \t\r\n"

func passageContext(text string, start, end int) (before, after string) {
	left := max(0, start-80)
	if left > 0 && !strings.ContainsRune(passageBreaks, rune(text[left-1])) {
		if space := strings.IndexAny(text[left:start], passageBreaks); space >= 0 {
			left += space + 1
		}
	}
	for left < start && !utf8.RuneStart(text[left]) {
		left++
	}
	tail := text[end:]
	return text[left:start], tail[:previewEnd(tail, 80)]
}

func previewEnd(text string, end int) int {
	if end >= len(text) {
		return len(text)
	}
	// Allow a little more context to complete a ruling, even in a long section.
	for i := max(0, end-1); i < min(len(text), end+200); i++ {
		switch text[i] {
		case '.', '!', '?':
			if i+1 == len(text) || strings.ContainsRune(passageBreaks, rune(text[i+1])) {
				return i + 1
			}
		}
	}
	if !strings.ContainsRune(passageBreaks, rune(text[end])) {
		if space := strings.LastIndexAny(text[:end], passageBreaks); space > 0 {
			return space
		}
	}
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return end
}

func writePreview(w http.ResponseWriter, status int, preview DashboardPreview) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(preview)
}
