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
	passages.SetNameIndex(names)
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
		var selectedSection *passageSection
		if locator != "" {
			if !restorePassage(&preview, sections, ref, locator) {
				writePreview(w, http.StatusGone, DashboardPreview{Available: false})
				return
			}
			var decoded passageLocator
			bytes, err := base64.RawURLEncoding.DecodeString(locator)
			if err != nil || json.Unmarshal(bytes, &decoded) != nil {
				writePreview(w, http.StatusGone, DashboardPreview{Available: false})
				return
			}
			for i := range sections {
				if sections[i].href == ref && sections[i].id == decoded.Section {
					selectedSection = &sections[i]
					break
				}
			}
		} else if section := firstPreviewSection(sections, ref); section != nil {
			selectedSection = section
			end := previewEnd(section.text, 180)
			preview.Heading = section.heading
			preview.Match = section.text[:end]
			preview.At = makePassageLocator(revision, *section, 0, end)
		} else {
			writePreview(w, http.StatusOK, preview)
			return
		}
		if selectedSection != nil {
			preview.Links = passages.linksForSection(r.Context(), edition, *selectedSection)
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
	beforeStart := start - 80
	if beforeStart < 0 {
		beforeStart = 0
	}
	for beforeStart < start && !utf8.RuneStart(section.text[beforeStart]) {
		beforeStart++
	}
	afterEnd := previewEnd(section.text, end+80)
	preview.Heading = section.heading
	preview.Before = section.text[beforeStart:start]
	preview.Match = section.text[start:end]
	preview.After = section.text[end:afterEnd]
	return true
}

func previewEnd(text string, end int) int {
	if end > len(text) {
		end = len(text)
	}
	for end > 0 && end < len(text) && !utf8.RuneStart(text[end]) {
		end--
	}
	return end
}

func writePreview(w http.ResponseWriter, status int, preview DashboardPreview) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(preview)
}
