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
	"golang.org/x/net/html"
	"golang.org/x/text/unicode/norm"
)

const dashboardPassagePageSize = 20

type DashboardPassageItem struct {
	Href    string                 `json:"href"`
	Heading string                 `json:"heading"`
	Before  string                 `json:"before"`
	Match   string                 `json:"match"`
	After   string                 `json:"after"`
	At      string                 `json:"at"`
	Links   []DashboardPreviewLink `json:"links,omitempty"`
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
	Heading  bool   `json:"x,omitempty"`
	Opening  bool   `json:"o,omitempty"`
}

type passageSection struct {
	href, heading, id, text string
	folded                  string
	foldedToByte            []uint32
	links                   []DashboardPreviewLink
}

type passageEdition struct {
	mu       sync.Mutex
	revision string
	sections []passageSection
}

type DashboardPassageIndex struct {
	snapshots *catalog.SearchSnapshots
	embedded  *StoreEmbeddedPassages
	names     *DashboardNameIndex
	mu        sync.Mutex
	editions  map[string]*passageEdition
}

func NewDashboardPassageIndex(snapshots *catalog.SearchSnapshots, embedded *StoreEmbeddedPassages) *DashboardPassageIndex {
	return &DashboardPassageIndex{snapshots: snapshots, embedded: embedded, editions: make(map[string]*passageEdition)}
}

func filterPassageLinks(links []DashboardPreviewLink, known map[string]string) []DashboardPreviewLink {
	if len(links) == 0 || len(known) == 0 {
		return nil
	}
	result := make([]DashboardPreviewLink, 0, len(links))
	seen := make(map[string]struct{}, len(links))
	for _, link := range links {
		name, ok := known[link.Href]
		if !ok || name == "" {
			continue
		}
		if _, ok := seen[link.Href]; ok {
			continue
		}
		seen[link.Href] = struct{}{}
		result = append(result, DashboardPreviewLink{Href: link.Href, Name: name})
		if len(result) == 8 {
			break
		}
	}
	return result
}

func (index *DashboardPassageIndex) Search(ctx context.Context, edition, query, after string) (DashboardPassagesResponse, error) {
	response := DashboardPassagesResponse{Items: []DashboardPassageItem{}}
	query = strings.TrimSpace(query)
	if !utf8.ValidString(query) || utf8.RuneCountInString(query) < 3 {
		return response, nil
	}
	needle := foldPassageText(query).text
	if needle == "" {
		return response, nil
	}
	revision, sections, err := index.Sections(ctx, edition)
	if err != nil {
		return DashboardPassagesResponse{}, err
	}
	var matchedHref string
	for _, section := range sections {
		if err := ctx.Err(); err != nil {
			return DashboardPassagesResponse{}, err
		}
		// Sections are sorted by destination. Only the first hit per destination counts.
		if section.href == matchedHref {
			continue
		}
		item := DashboardPassageItem{Href: section.href, Links: section.links}
		heading := foldPassageText(section.heading)
		if at := strings.Index(heading.text, needle); at >= 0 && section.id != "content" && !syntheticPassageHeading(heading.text) {
			start, end := int(heading.toOriginal[at]), int(heading.toOriginal[at+len(needle)])
			if start >= len(section.heading) || end > len(section.heading) || end <= start {
				continue
			}
			item.Heading = passageTimingHeading(section.id, section.heading)
			item.Before, item.Match = section.heading[:start], section.heading[start:end]
			item.After = passageHeadingAfter(section, end)
			item.At = encodePassageLocator(revision, section, passageLocator{Start: start, End: end, Heading: true})
		} else {
			at := strings.Index(section.folded, needle)
			if at < 0 {
				continue
			}
			start, end := int(section.foldedToByte[at]), int(section.foldedToByte[at+len(needle)])
			if start >= len(section.text) || end > len(section.text) || !utf8.RuneStart(section.text[start]) || end < len(section.text) && !utf8.RuneStart(section.text[end]) {
				continue
			}
			item.Heading = section.heading
			item.Before, item.After = passageContext(section.text, start, end)
			item.Match = section.text[start:end]
			item.At = encodePassageLocator(revision, section, passageLocator{Start: start, End: end})
		}
		matchedHref = section.href
		if after != "" {
			if item.At == after {
				after = ""
			}
			continue
		}
		if len(response.Items) == dashboardPassagePageSize {
			response.Next = response.Items[len(response.Items)-1].At
			break
		}
		response.Items = append(response.Items, item)
	}
	if after != "" {
		return DashboardPassagesResponse{}, fmt.Errorf("invalid passage continuation")
	}
	return response, nil
}

func passageHeadingAfter(section passageSection, end int) string {
	suffix := section.heading[end:]
	body := section.text[:previewEnd(section.text, 180)]
	if body == "" {
		return suffix
	}
	return suffix + "\n" + body
}

func syntheticPassageHeading(foldedHeading string) bool {
	switch strings.TrimSpace(foldedHeading) {
	case "descrizione", "description", "definizione", "definition":
		return true
	default:
		return false
	}
}

func passageTimingHeading(id, heading string) string {
	group, _, _ := strings.Cut(id, "/")
	switch group {
	case "bonus-actions":
		return "Azione bonus"
	case "actions":
		return "Azione"
	case "reactions":
		return "Reazione"
	case "legendary-actions":
		return "Azione leggendaria"
	case "traits":
		return "Tratto"
	case "features":
		return "Privilegio"
	default:
		return heading
	}
}

func (index *DashboardPassageIndex) Sections(ctx context.Context, edition string) (string, []passageSection, error) {
	if index.snapshots == nil && index.embedded == nil {
		return "", nil, fmt.Errorf("catalog passages unavailable")
	}
	entry := index.edition(edition)
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.revision == "" {
		revision := ""
		var sections []passageSection
		if index.snapshots != nil {
			snapshot, err := index.snapshots.Read(ctx, edition)
			if err != nil {
				return "", nil, err
			}
			revision = snapshot.Revision
			known := make(map[string]string, len(snapshot.Items))
			for _, document := range snapshot.Items {
				href := catalogHref(edition, document.ResourceType, document.Slug, document.ClassSlug)
				if href != "" {
					known[href] = document.Name
				}
			}
			for _, document := range snapshot.Items {
				href := catalogHref(edition, document.ResourceType, document.Slug, document.ClassSlug)
				if href == "" {
					continue
				}
				for _, section := range document.Sections {
					if section.ID == "" || section.Text == "" {
						continue
					}
					text, links := dashboardProse(section.Text)
					entry := newPassageSection(href, section.Heading, section.ID, text)
					entry.links = filterPassageLinks(links, known)
					sections = append(sections, entry)
				}
			}
		}
		if index.embedded != nil {
			embeddedSections, embeddedRevision, err := index.embedded.ListDashboardPassages(ctx, edition)
			if err != nil {
				return "", nil, err
			}
			if revision == "" {
				revision = embeddedRevision
			} else {
				revision += "|" + embeddedRevision
			}
			// Resolve the same destinations once for both the searchable sections
			// and their outgoing links. A legacy redirect must never consume a hit.
			var known map[string]string
			if index.names != nil {
				names, err := index.names.Read(ctx, edition)
				if err != nil {
					return "", nil, err
				}
				known = make(map[string]string, len(names.Items))
				for _, item := range names.Items {
					known[item.Href] = item.Name
				}
			}
			for _, section := range embeddedSections {
				if known != nil && known[section.Href] == "" {
					continue
				}
				entry := newPassageSection(section.Href, section.Heading, section.ID, section.Text)
				entry.links = filterPassageLinks(section.Links, known)
				sections = append(sections, entry)
			}
		}
		if revision == "" {
			return "", nil, fmt.Errorf("catalog passage revision is missing")
		}
		sort.Slice(sections, func(i, j int) bool {
			if sections[i].href != sections[j].href {
				return sections[i].href < sections[j].href
			}
			return sections[i].id < sections[j].id
		})
		entry.sections = sections
		entry.revision = revision
	}
	return entry.revision, entry.sections, nil
}

type foldedPassageText struct {
	text       string
	toOriginal []uint32
}

func foldPassageText(value string) foldedPassageText {
	var folded strings.Builder
	positions := []uint32{0}
	lastWasSpace := false
	for start, r := range value {
		end := start + utf8.RuneLen(r)
		if unicode.IsSpace(r) {
			if folded.Len() == 0 {
				positions[len(positions)-1] = uint32(end)
			} else if lastWasSpace {
				positions[len(positions)-1] = uint32(end)
			} else {
				folded.WriteByte(' ')
				positions = append(positions, uint32(end))
			}
			lastWasSpace = true
			continue
		}
		lastWasSpace = false
		if unicode.Is(unicode.Mn, r) {
			positions[len(positions)-1] = uint32(end)
			continue
		}
		piece := ""
		if r == '’' || r == '‘' || r == 'ʼ' {
			piece = "'"
		} else if r < utf8.RuneSelf {
			piece = string(unicode.ToLower(r))
		} else {
			piece = strings.ToLower(norm.NFD.String(string(r)))
			piece = strings.Map(func(r rune) rune {
				if unicode.Is(unicode.Mn, r) {
					return -1
				}
				return r
			}, piece)
		}
		folded.WriteString(piece)
		for i := 0; i < len(piece); i++ {
			if i == len(piece)-1 {
				positions = append(positions, uint32(end))
			} else {
				positions = append(positions, uint32(start))
			}
		}
		if len(piece) == 0 {
			positions[len(positions)-1] = uint32(end)
		}
	}
	return foldedPassageText{text: folded.String(), toOriginal: positions}
}

// Match the words a DM sees, so inline emphasis and links never interrupt
// a query or shift its highlight in the reader.
func dashboardProse(source string) (string, []DashboardPreviewLink) {
	if !strings.ContainsAny(source, "*_[`#|") {
		return source, nil
	}
	tokens := html.NewTokenizer(strings.NewReader(renderCatalogProse(source)))
	var visible strings.Builder
	var links []DashboardPreviewLink
	for {
		switch tokens.Next() {
		case html.ErrorToken:
			return strings.TrimSpace(visible.String()), links
		case html.StartTagToken:
			if token := tokens.Token(); token.Data == "a" {
				for _, attr := range token.Attr {
					if attr.Key == "href" && strings.HasPrefix(attr.Val, "/catalog/") {
						links = append(links, DashboardPreviewLink{Href: attr.Val})
					}
				}
			}
		case html.TextToken:
			visible.Write(tokens.Text())
		}
	}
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

func encodePassageLocator(revision string, section passageSection, locator passageLocator) string {
	digest := passageSectionDigest(section)
	locator.Revision, locator.Href, locator.Section = revision, section.href, section.id
	locator.Digest = base64.RawURLEncoding.EncodeToString(digest[:8])
	data, _ := json.Marshal(locator)
	return base64.RawURLEncoding.EncodeToString(data)
}

func passageSectionDigest(section passageSection) [32]byte {
	return sha256.Sum256([]byte(section.heading + "\x00" + section.text))
}

func DashboardPassagesHandler(index *DashboardPassageIndex, defaultEdition string) http.Handler {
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
