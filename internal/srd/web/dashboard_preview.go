package web

import (
	"crypto/sha256"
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
		var section *passageSection
		for i := range sections {
			if sections[i].href == ref {
				section = &sections[i]
				break
			}
		}
		if section == nil {
			http.NotFound(w, r)
			return
		}
		preview := DashboardPreview{Available: true, Href: ref, Name: selected.Name, Kind: selected.Kind, Alias: selected.Alias, Facts: selected.Facts}
		locator := r.URL.Query().Get("at")
		if locator == "" {
			end := previewEnd(section.text, 180)
			preview.Heading = section.heading
			preview.Match = section.text[:end]
			preview.At = makePassageLocator(revision, *section, 0, end)
		} else if !restorePassage(&preview, revision, *section, locator) {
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

func restorePassage(preview *DashboardPreview, revision string, section passageSection, encoded string) bool {
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return false
	}
	var locator passageLocator
	if json.Unmarshal(data, &locator) != nil || locator.Revision != revision || locator.Href != section.href || locator.Section != section.id {
		return false
	}
	digest := sha256.Sum256([]byte(section.text))
	if locator.Digest != base64.RawURLEncoding.EncodeToString(digest[:8]) {
		return false
	}
	preview.At = encoded
	if locator.Heading {
		if locator.Start != 0 || locator.End != 0 || !strings.HasPrefix(section.id, "bonus-actions/") {
			return false
		}
		preview.Heading = "Azione bonus"
		preview.Match = section.heading
		preview.After = section.text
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
