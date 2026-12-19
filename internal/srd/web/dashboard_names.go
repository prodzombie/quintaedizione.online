package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/legacy"
)

type DashboardNameItem struct {
	LegacyTitle string `json:"legacyTitle,omitempty"`
	Href        string `json:"href"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Alias       string `json:"alias,omitempty"`
	Facts       string `json:"facts"`
}

type DashboardNamesResponse struct {
	Revision   string              `json:"revision"`
	Items      []DashboardNameItem `json:"items"`
	spellHrefs map[string]string
}

type dashboardEditionProjection struct {
	mu    sync.Mutex
	ready *DashboardNamesResponse
}

type DashboardNameIndex struct {
	mu          sync.Mutex
	projections map[string]*dashboardEditionProjection
	snapshots   *catalog.SearchSnapshots
}

func NewDashboardNameIndex(snapshots *catalog.SearchSnapshots) *DashboardNameIndex {
	return &DashboardNameIndex{projections: make(map[string]*dashboardEditionProjection), snapshots: snapshots}
}

func (index *DashboardNameIndex) Read(ctx context.Context, edition string) (DashboardNamesResponse, error) {
	index.mu.Lock()
	projection := index.projections[edition]
	if projection == nil {
		projection = &dashboardEditionProjection{}
		index.projections[edition] = projection
	}
	index.mu.Unlock()
	projection.mu.Lock()
	defer projection.mu.Unlock()
	if projection.ready != nil {
		return cloneDashboardNames(*projection.ready), nil
	}
	response, err := index.build(ctx, edition)
	if err != nil {
		return DashboardNamesResponse{}, err
	}
	projection.ready = &response
	return cloneDashboardNames(response), nil
}

func cloneDashboardNames(response DashboardNamesResponse) DashboardNamesResponse {
	response.Items = append([]DashboardNameItem(nil), response.Items...)
	return response
}

func (index *DashboardNameIndex) build(ctx context.Context, edition string) (DashboardNamesResponse, error) {
	if index.snapshots == nil {
		return DashboardNamesResponse{}, fmt.Errorf("catalog unavailable")
	}
	snapshot, err := index.snapshots.Read(ctx, edition)
	if err != nil {
		return DashboardNamesResponse{}, err
	}
	response := DashboardNamesResponse{Revision: snapshot.Revision, Items: make([]DashboardNameItem, 0, len(snapshot.Items))}
	response.spellHrefs = make(map[string]string)
	seen := make(map[string]bool, len(snapshot.Items))
	for _, document := range snapshot.Items {
		href := dashboardHref(edition, document)
		if href == "" || seen[href] {
			continue
		}
		seen[href] = true
		// Some 2014 monster spells have no slug. Only a unique spell title
		// from this edition is a safe destination for those references.
		if document.ResourceType == "spells" {
			key := strings.ToLower(document.Name)
			if _, found := response.spellHrefs[key]; found {
				response.spellHrefs[key] = ""
			} else {
				response.spellHrefs[key] = href
			}
		}
		response.Items = append(response.Items, DashboardNameItem{
			Href: href, Name: document.Name, Kind: catalogResourceLabel(document.ResourceType, document.Slug),
			Alias: document.EnglishName, LegacyTitle: legacy.Title(href), Facts: dashboardFacts(document),
		})
	}
	sort.Slice(response.Items, func(i, j int) bool { return response.Items[i].Href < response.Items[j].Href })
	return response, nil
}

func dashboardHref(edition string, document catalog.SearchDocument) string {
	if strings.TrimSpace(document.Name) == "" {
		return ""
	}
	return catalogHref(edition, document.ResourceType, document.Slug, document.ClassSlug)
}

func RegisterDashboardRoutes(mux *http.ServeMux, snapshots *catalog.SearchSnapshots, defaultEdition string, readers map[string]CatalogDetailReader) {
	names := NewDashboardNameIndex(snapshots)
	passages := NewDashboardPassageIndex(snapshots)
	mux.Handle("GET /{$}", dashboardHome(names, passages, defaultEdition))
	// Only browsers with saved SRD references need the migration table.
	mux.HandleFunc("GET /dashboard/redirects", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		redirects := make(map[string]string)
		for path := range legacy.Paths() {
			redirects[path] = legacy.Target(path)
		}
		_ = json.NewEncoder(w).Encode(redirects)
	})
	mux.Handle("GET /dashboard/names", DashboardNamesHandler(names, defaultEdition))
	mux.Handle("GET /dashboard/passages", DashboardPassagesHandler(passages, defaultEdition))
	mux.Handle("GET /dashboard/preview", DashboardPreviewHandler(names, passages))
	if readers != nil {
		mux.Handle("GET /dashboard/entry", DashboardEntryHandler(names, readers, passages))
		mux.Handle("GET /catalog/{resource}/{edition}/{slug}", catalogDetailByEditionHandler(readers, defaultEdition, names))
	}
}

func DashboardNamesHandler(index *DashboardNameIndex, defaultEdition string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		edition := r.URL.Query().Get("edition")
		if edition == "" {
			edition = defaultEdition
		}
		if edition != "5e" && edition != "5.5e" {
			http.Error(w, "catalog edition unavailable", http.StatusServiceUnavailable)
			return
		}
		response, err := index.Read(r.Context(), edition)
		if err != nil {
			http.Error(w, "catalog names unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(response)
	})
}

func dashboardFacts(document catalog.SearchDocument) string {
	if document.ResourceType == "spells" {
		var facts []string
		if document.SpellLevel != nil {
			facts = append(facts, fmt.Sprintf("%d° livello", *document.SpellLevel))
		}
		if document.SpellRange != "" {
			facts = append(facts, document.SpellRange)
		}
		if document.SpellCastingTime != "" {
			facts = append(facts, document.SpellCastingTime)
		}
		if len(facts) > 0 {
			return strings.Join(facts, " · ")
		}
	}
	if document.ResourceType == "monsters" {
		var facts []string
		if document.MonsterArmorClass != nil {
			facts = append(facts, fmt.Sprintf("CA %d", *document.MonsterArmorClass))
		}
		if document.MonsterHitPoints != nil {
			facts = append(facts, fmt.Sprintf("PF %d", *document.MonsterHitPoints))
		}
		if document.MonsterChallengeRating != nil {
			facts = append(facts, "GS "+challengeRating(*document.MonsterChallengeRating))
		}
		if len(facts) > 0 {
			return strings.Join(facts, " · ")
		}
	}
	var facts []string
	for _, fact := range document.QuickFacts {
		label, value := strings.TrimSpace(fact.Label), strings.TrimSpace(fact.Value)
		if label == "" || value == "" {
			continue
		}
		field := dashboardFactEnumField(document.ResourceType, label)
		value = translateCatalogEnum(document.ResourceType, field, value)
		facts = append(facts, label+" "+value)
	}
	return strings.Join(facts, " · ")
}

func dashboardFactEnumField(kind, label string) string {
	switch kind {
	case "proficiencies", "languages":
		if label == "Categoria" {
			return "type"
		}
	case "feats":
		if label == "Tipo" {
			return "type"
		}
	case "monsters":
		switch label {
		case "Tipo":
			return "type"
		case "Taglia":
			return "size"
		}
	case "races", "species":
		if label == "Taglia" {
			return "size"
		}
	}
	return ""
}

func challengeRating(value float64) string {
	switch value {
	case 0:
		return "0"
	case 0.125:
		return "1/8"
	case 0.25:
		return "1/4"
	case 0.5:
		return "1/2"
	default:
		return strconv.FormatFloat(value, 'f', -1, 64)
	}
}
