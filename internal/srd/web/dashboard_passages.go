package web

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
	"golang.org/x/text/unicode/norm"
)

const dashboardPassagePageSize = 20

type DashboardPassageItem struct {
	Href    string `json:"href"`
	Heading string `json:"heading"`
	Before  string `json:"before"`
	Match   string `json:"match"`
	After   string `json:"after"`
	At      string `json:"at"`
}

type DashboardPassagesResponse struct {
	Items []DashboardPassageItem `json:"items"`
	Next  string                 `json:"next"`
}

type passageLocator struct {
	Revision string `json:"r"`
	Href     string `json:"h"`
	Section  string `json:"s"`
	Start    int    `json:"b"`
	End      int    `json:"e"`
	Digest   string `json:"d"`
}

type passageSection struct {
	href, heading, id, text string
	folded                  string
	foldedToByte            []int
}

type passageEdition struct {
	mu       sync.Mutex
	revision string
	sections []passageSection
}

type DashboardPassageIndex struct {
	snapshots *catalog.SearchSnapshots
	embedded  EmbeddedPassageReader
	mu        sync.Mutex
	editions  map[string]*passageEdition
}

func NewDashboardPassageIndex(snapshots *catalog.SearchSnapshots, embedded ...EmbeddedPassageReader) *DashboardPassageIndex {
	index := &DashboardPassageIndex{snapshots: snapshots, editions: make(map[string]*passageEdition)}
	if len(embedded) > 0 {
		index.embedded = embedded[0]
	}
	return index
}

func (index *DashboardPassageIndex) Search(ctx context.Context, edition, query, after string) (DashboardPassagesResponse, error) {
	query = strings.TrimSpace(query)
	if utf8.RuneCountInString(query) < 3 {
		return DashboardPassagesResponse{Items: []DashboardPassageItem{}}, nil
	}
	if index.snapshots == nil && index.embedded == nil {
		return DashboardPassagesResponse{}, fmt.Errorf("catalog passages unavailable")
	}
	entry := index.edition(edition)
	entry.mu.Lock()
	if entry.revision == "" {
		if index.snapshots != nil {
			snapshot, err := index.snapshots.Read(ctx, edition)
			if err != nil {
				entry.mu.Unlock()
				return DashboardPassagesResponse{}, err
			}
			entry.revision = snapshot.Revision
			for _, document := range snapshot.Items {
				href := catalogHref(edition, document.ResourceType, document.Slug, document.ClassSlug)
				if href == "" {
					continue
				}
				for _, section := range document.Sections {
					if section.ID == "" || section.Text == "" {
						continue
					}
					entry.sections = append(entry.sections, newPassageSection(href, section.Heading, section.ID, section.Text))
				}
			}
		}
		if index.embedded != nil {
			sections, revision, err := index.embedded.ListDashboardPassages(ctx, edition)
			if err != nil {
				entry.mu.Unlock()
				return DashboardPassagesResponse{}, err
			}
			if entry.revision == "" {
				entry.revision = revision
			} else {
				entry.revision += "|" + revision
			}
			for _, section := range sections {
				entry.sections = append(entry.sections, newPassageSection(section.Href, section.Heading, section.ID, section.Text))
			}
		}
		sort.Slice(entry.sections, func(i, j int) bool {
			if entry.sections[i].href != entry.sections[j].href {
				return entry.sections[i].href < entry.sections[j].href
			}
			return entry.sections[i].id < entry.sections[j].id
		})
	}
	sections := entry.sections
	revision := entry.revision
	entry.mu.Unlock()
	if after != "" {
		return DashboardPassagesResponse{}, fmt.Errorf("unsupported continuation token")
	}
	matches := make([]DashboardPassageItem, 0)
	needle := foldPassageText(query).text
	for _, section := range sections {
		searchText := section.folded
		from := 0
		for from <= len(searchText)-len(needle) {
			indexAt := strings.Index(searchText[from:], needle)
			if indexAt < 0 {
				break
			}
			foldedStart := from + indexAt
			foldedEnd := foldedStart + len(needle)
			start := section.foldedToByte[foldedStart]
			end := section.foldedToByte[foldedEnd]
			if end > len(section.text) || !utf8.RuneStart(section.text[start]) || end < len(section.text) && !utf8.RuneStart(section.text[end]) {
				from = start + 1
				continue
			}
			beforeStart := start - 80
			if beforeStart < 0 {
				beforeStart = 0
			}
			for beforeStart < start && !utf8.RuneStart(section.text[beforeStart]) {
				beforeStart++
			}
			afterEnd := end + 80
			if afterEnd > len(section.text) {
				afterEnd = len(section.text)
			}
			for afterEnd > end && afterEnd < len(section.text) && !utf8.RuneStart(section.text[afterEnd]) {
				afterEnd--
			}
			matches = append(matches, DashboardPassageItem{
				Href: section.href, Heading: section.heading, Before: section.text[beforeStart:start], Match: section.text[start:end], After: section.text[end:afterEnd],
				At: makePassageLocator(revision, section, start, end),
			})
			from = foldedEnd
		}
	}
	if len(matches) > dashboardPassagePageSize {
		matches = matches[:dashboardPassagePageSize]
	}
	return DashboardPassagesResponse{Items: matches, Next: ""}, nil
}

type foldedPassageText struct {
	text       string
	toOriginal []int
}

func foldPassageText(value string) foldedPassageText {
	var folded strings.Builder
	positions := []int{0}
	for start, r := range value {
		end := start + utf8.RuneLen(r)
		if unicode.Is(unicode.Mn, r) {
			positions[len(positions)-1] = end
			continue
		}
		piece := strings.ToLower(norm.NFD.String(string(r)))
		piece = strings.Map(func(r rune) rune {
			if unicode.Is(unicode.Mn, r) {
				return -1
			}
			return r
		}, piece)
		folded.WriteString(piece)
		for i := 0; i < len(piece); i++ {
			if i == len(piece)-1 {
				positions = append(positions, end)
			} else {
				positions = append(positions, start)
			}
		}
		if len(piece) == 0 {
			positions[len(positions)-1] = end
		}
	}
	return foldedPassageText{text: folded.String(), toOriginal: positions}
}

func newPassageSection(href, heading, id, text string) passageSection {
	folded := foldPassageText(text)
	return passageSection{href: href, heading: heading, id: id, text: text, folded: folded.text, foldedToByte: folded.toOriginal}
}

func (index *DashboardPassageIndex) edition(edition string) *passageEdition {
	index.mu.Lock()
	defer index.mu.Unlock()
	entry := index.editions[edition]
	if entry == nil {
		entry = &passageEdition{}
		index.editions[edition] = entry
	}
	return entry
}

func makePassageLocator(revision string, section passageSection, start, end int) string {
	digest := sha256.Sum256([]byte(section.text))
	data, _ := json.Marshal(passageLocator{Revision: revision, Href: section.href, Section: section.id, Start: start, End: end, Digest: base64.RawURLEncoding.EncodeToString(digest[:8])})
	return base64.RawURLEncoding.EncodeToString(data)
}

func DashboardPassagesHandler(snapshots *catalog.SearchSnapshots, defaultEdition string, embedded ...EmbeddedPassageReader) http.Handler {
	index := NewDashboardPassageIndex(snapshots, embedded...)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		edition := r.URL.Query().Get("edition")
		if edition == "" {
			edition = defaultEdition
		}
		if edition != "5e" && edition != "5.5e" {
			http.Error(w, "catalog edition unavailable", http.StatusServiceUnavailable)
			return
		}
		response, err := index.Search(r.Context(), edition, r.URL.Query().Get("q"), r.URL.Query().Get("after"))
		if err != nil {
			http.Error(w, "catalog passages unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(response)
	})
}
