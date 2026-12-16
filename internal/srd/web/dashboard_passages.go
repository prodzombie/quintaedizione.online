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
	"unicode/utf8"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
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
}

type passageEdition struct {
	mu       sync.Mutex
	revision string
	sections []passageSection
}

type DashboardPassageIndex struct {
	snapshots *catalog.SearchSnapshots
	mu        sync.Mutex
	editions  map[string]*passageEdition
}

func NewDashboardPassageIndex(snapshots *catalog.SearchSnapshots) *DashboardPassageIndex {
	return &DashboardPassageIndex{snapshots: snapshots, editions: make(map[string]*passageEdition)}
}

func (index *DashboardPassageIndex) Search(ctx context.Context, edition, query, after string) (DashboardPassagesResponse, error) {
	query = strings.TrimSpace(query)
	if utf8.RuneCountInString(query) < 3 {
		return DashboardPassagesResponse{Items: []DashboardPassageItem{}}, nil
	}
	if index.snapshots == nil {
		return DashboardPassagesResponse{}, fmt.Errorf("catalog passages unavailable")
	}
	entry := index.edition(edition)
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.revision == "" {
		snapshot, err := index.snapshots.Read(ctx, edition)
		if err != nil {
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
				entry.sections = append(entry.sections, passageSection{href: href, heading: section.Heading, id: section.ID, text: section.Text})
			}
		}
		sort.Slice(entry.sections, func(i, j int) bool {
			if entry.sections[i].href != entry.sections[j].href {
				return entry.sections[i].href < entry.sections[j].href
			}
			return entry.sections[i].id < entry.sections[j].id
		})
	}
	if after != "" {
		return DashboardPassagesResponse{}, fmt.Errorf("unsupported continuation token")
	}
	var matches []DashboardPassageItem
	needle := strings.ToLower(query)
	for _, section := range entry.sections {
		searchText := strings.ToLower(section.text)
		from := 0
		for from <= len(searchText)-len(needle) {
			indexAt := strings.Index(searchText[from:], needle)
			if indexAt < 0 {
				break
			}
			start := from + indexAt
			end := start + len(needle)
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
				At: makePassageLocator(entry.revision, section, start, end),
			})
			from = end
		}
	}
	if len(matches) > dashboardPassagePageSize {
		matches = matches[:dashboardPassagePageSize]
	}
	return DashboardPassagesResponse{Items: matches, Next: ""}, nil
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

func DashboardPassagesHandler(snapshots *catalog.SearchSnapshots, defaultEdition string) http.Handler {
	index := NewDashboardPassageIndex(snapshots)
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
