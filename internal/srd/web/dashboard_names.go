package web

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/domain/collections"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/datastore"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
)

type DashboardNameItem struct {
	Href  string `json:"href"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Alias string `json:"alias,omitempty"`
	Facts string `json:"facts"`
}

type DashboardNamesResponse struct {
	Revision string              `json:"revision"`
	Items    []DashboardNameItem `json:"items"`
}

type EmbeddedNameReader interface {
	ListDashboardNames(context.Context, string) ([]DashboardNameItem, string, error)
}

type dashboardEditionProjection struct {
	mu    sync.Mutex
	ready *DashboardNamesResponse
}

type DashboardNameIndex struct {
	mu          sync.Mutex
	projections map[string]*dashboardEditionProjection
	snapshots   *catalog.SearchSnapshots
	embedded    EmbeddedNameReader
}

func NewDashboardNameIndex(snapshots *catalog.SearchSnapshots, embedded EmbeddedNameReader) *DashboardNameIndex {
	return &DashboardNameIndex{projections: make(map[string]*dashboardEditionProjection), snapshots: snapshots, embedded: embedded}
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
	response := DashboardNamesResponse{Items: make([]DashboardNameItem, 0)}
	catalogNames := make(map[string]string)
	if index.snapshots != nil {
		snapshot, err := index.snapshots.Read(ctx, edition)
		if err != nil {
			return DashboardNamesResponse{}, err
		}
		response.Revision = snapshot.Revision
		response.Items = make([]DashboardNameItem, 0, len(snapshot.Items))
		for _, document := range snapshot.Items {
			href := catalogHref(edition, document.ResourceType, document.Slug, document.ClassSlug)
			kind := catalogResourceLabels[document.ResourceType]
			if href == "" || kind == "" || strings.TrimSpace(document.Name) == "" {
				continue
			}
			catalogNames[href] = document.Name
			response.Items = append(response.Items, DashboardNameItem{
				Href: href, Name: document.Name, Kind: kind, Alias: document.EnglishName, Facts: dashboardFacts(document),
			})
		}
	}
	if index.embedded != nil {
		embeddedItems, embeddedRevision, err := index.embedded.ListDashboardNames(ctx, edition)
		if err != nil {
			return DashboardNamesResponse{}, err
		}
		for _, item := range embeddedItems {
			// A title or a shared slug cannot prove that a legacy detail redirects.
			// Require an observed route and the same destination in this snapshot.
			target := dashboardRedirects[item.Href]
			if name, ok := catalogNames[target]; ok && normalizeCatalogName(name) == normalizeCatalogName(item.Name) {
				continue
			}
			response.Items = append(response.Items, item)
		}
		if response.Revision == "" {
			response.Revision = embeddedRevision
		} else {
			response.Revision = fmt.Sprintf("%s|%s", response.Revision, embeddedRevision)
		}
	}
	seen := make(map[string]struct{}, len(response.Items))
	unique := response.Items[:0]
	for _, item := range response.Items {
		if _, ok := seen[item.Href]; ok {
			continue
		}
		seen[item.Href] = struct{}{}
		unique = append(unique, item)
	}
	response.Items = unique
	sort.Slice(response.Items, func(i, j int) bool { return response.Items[i].Href < response.Items[j].Href })
	return response, nil
}

// Generated from actual Location headers by TestDashboardReferenceCoverage.
// Monsters use the application's live alias resolver instead. Keeping the
// verified route pairs here avoids an extra API round trip per old URL.
//
//go:embed dashboard_redirects.tsv
var dashboardRedirectData string

var dashboardRedirects = func() map[string]string {
	redirects := make(map[string]string)
	for line := range strings.SplitSeq(dashboardRedirectData, "\n") {
		if from, to, ok := strings.Cut(line, "\t"); ok {
			redirects[from] = to
		}
	}
	return redirects
}()

func RegisterDashboardRoutes(mux *http.ServeMux, snapshots *catalog.SearchSnapshots, embedded EmbeddedNameReader, defaultEdition string, passageReaders ...EmbeddedPassageReader) {
	registerDashboardRoutes(mux, snapshots, embedded, defaultEdition, passageReaders, nil)
}

func RegisterDashboardRoutesWithDetails(mux *http.ServeMux, snapshots *catalog.SearchSnapshots, embedded EmbeddedNameReader, defaultEdition string, passageReader EmbeddedPassageReader, readers map[string]CatalogDetailReader) {
	registerDashboardRoutes(mux, snapshots, embedded, defaultEdition, []EmbeddedPassageReader{passageReader}, readers)
}

func registerDashboardRoutes(mux *http.ServeMux, snapshots *catalog.SearchSnapshots, embedded EmbeddedNameReader, defaultEdition string, passageReaders []EmbeddedPassageReader, readers map[string]CatalogDetailReader) {
	names := NewDashboardNameIndex(snapshots, embedded)
	passages := NewDashboardPassageIndex(snapshots, passageReaders...)
	passages.names = names
	mux.Handle("GET /dashboard/names", dashboardNamesIndexHandler(names, defaultEdition))
	mux.Handle("GET /dashboard/passages", dashboardPassagesIndexHandler(passages, defaultEdition))
	mux.Handle("GET /dashboard/preview", DashboardPreviewHandler(names, passages))
	if readers != nil {
		var embedded []*StoreEmbeddedPassages
		for _, reader := range passageReaders {
			if storeReader, ok := reader.(*StoreEmbeddedPassages); ok {
				embedded = append(embedded, storeReader)
			}
		}
		mux.Handle("GET /dashboard/entry", DashboardEntryHandler(names, readers, passages, embedded...))
	}
}

type StoreEmbeddedNames struct {
	store           *datastore.Store
	monsterResolver MonsterSlugResolver
}

func NewStoreEmbeddedNames(store *datastore.Store, resolver MonsterSlugResolver) *StoreEmbeddedNames {
	return &StoreEmbeddedNames{store: store, monsterResolver: resolver}
}

func (reader *StoreEmbeddedNames) ListDashboardNames(ctx context.Context, edition string) ([]DashboardNameItem, string, error) {
	if reader == nil || reader.store == nil {
		return nil, "", fmt.Errorf("embedded reference store unavailable")
	}
	// The browse index deliberately suppresses older versions. The dashboard
	// has a specific edition, so read that edition's titles at the source.
	var result []DashboardNameItem
	for _, collection := range collections.GetAllCollections() {
		items, _ := reader.store.Query(collection.String(), func(item map[string]any) bool {
			return item["_source_short"] == edition
		}, 0, 0)
		for _, item := range items {
			slug, _ := item["_id"].(string)
			title, _ := item["title"].(string)
			if strings.TrimSpace(title) == "" {
				continue
			}
			href := embeddedHref(collection.String(), edition, slug)
			if href == "" {
				continue
			}
			if collection == collections.Mostri && reader.monsterResolver != nil {
				canonical, found, err := reader.monsterResolver.CanonicalSlug(ctx, edition, slug)
				if err != nil {
					return nil, "", fmt.Errorf("resolve monster %s: %w", slug, err)
				}
				if found && canonical != "" {
					href = catalogHref(edition, "monsters", canonical, "")
				}
			}
			result = append(result, DashboardNameItem{Href: href, Name: title, Kind: embeddedKindLabel(collection.String())})
		}
	}
	return result, "embedded-" + edition, nil
}

func embeddedKindLabel(collection string) string {
	switch collection {
	case "glossario":
		return "Glossario"
	case "regole":
		return "Regola"
	case "incantesimi":
		return "Incantesimo"
	case "classi":
		return "Classe"
	case "backgrounds":
		return "Background"
	case "talenti":
		return "Talento"
	case "equipaggiamenti":
		return "Equipaggiamento"
	case "servizi":
		return "Servizio"
	case "oggetti_magici":
		return "Oggetto magico"
	case "mostri":
		return "Mostro"
	case "specie":
		return "Specie"
	default:
		return ""
	}
}

func DashboardNamesHandler(snapshots *catalog.SearchSnapshots, embedded EmbeddedNameReader, defaultEdition string) http.Handler {
	return dashboardNamesIndexHandler(NewDashboardNameIndex(snapshots, embedded), defaultEdition)
}

func dashboardNamesIndexHandler(index *DashboardNameIndex, defaultEdition string) http.Handler {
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
	if len(facts) == 0 {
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
