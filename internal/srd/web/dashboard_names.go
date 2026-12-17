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

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/domain/collections"
	domainsearch "github.com/emiliopalmerini/quintaedizione.online/internal/srd/domain/search"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
)

type DashboardNameItem struct {
	Href         string `json:"href"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Alias        string `json:"alias,omitempty"`
	Facts        string `json:"facts"`
	ResourceType string `json:"-"`
	Slug         string `json:"-"`
	ClassSlug    string `json:"-"`
	Embedded     bool   `json:"-"`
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
	catalogDocuments := make(map[string]catalog.SearchDocument)
	if index.snapshots != nil {
		snapshot, err := index.snapshots.Read(ctx, edition)
		if err != nil {
			return DashboardNamesResponse{}, err
		}
		response.Revision = snapshot.Revision
		response.Items = make([]DashboardNameItem, 0, len(snapshot.Items))
		for _, document := range snapshot.Items {
			catalogDocuments[catalogDocumentKey(document.ResourceType, document.Slug, document.ClassSlug)] = document
			href := catalogHref(edition, document.ResourceType, document.Slug, document.ClassSlug)
			kind := catalogResourceLabels[document.ResourceType]
			if href == "" || kind == "" || strings.TrimSpace(document.Name) == "" {
				continue
			}
			response.Items = append(response.Items, DashboardNameItem{
				Href: href, Name: document.Name, Kind: kind, Alias: document.EnglishName, Facts: dashboardFacts(document), ResourceType: document.ResourceType, Slug: document.Slug, ClassSlug: document.ClassSlug,
			})
		}
	}
	if index.embedded != nil {
		embeddedItems, embeddedRevision, err := index.embedded.ListDashboardNames(ctx, edition)
		if err != nil {
			return DashboardNamesResponse{}, err
		}
		for i := range embeddedItems {
			embeddedItems[i].Embedded = true
		}
		response.Items = append(response.Items, embeddedItems...)
		if response.Revision == "" {
			response.Revision = embeddedRevision
		} else {
			response.Revision = fmt.Sprintf("%s|%s", response.Revision, embeddedRevision)
		}
	}
	for i := range response.Items {
		item := &response.Items[i]
		if !item.Embedded {
			continue
		}
		if document, ok := catalogDocuments[catalogDocumentKey(item.ResourceType, item.Slug, item.ClassSlug)]; ok && normalizeCatalogName(document.Name) == normalizeCatalogName(item.Name) {
			item.Href = catalogHref(edition, document.ResourceType, document.Slug, document.ClassSlug)
			item.Kind = catalogResourceLabels[document.ResourceType]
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

func catalogDocumentKey(resourceType, slug, classSlug string) string {
	return resourceType + "/" + slug + "/" + classSlug
}

func RegisterDashboardRoutes(mux *http.ServeMux, snapshots *catalog.SearchSnapshots, embedded EmbeddedNameReader, defaultEdition string, passageReaders ...EmbeddedPassageReader) {
	registerDashboardRoutes(mux, snapshots, embedded, defaultEdition, passageReaders, nil)
}

func RegisterDashboardRoutesWithDetails(mux *http.ServeMux, snapshots *catalog.SearchSnapshots, embedded EmbeddedNameReader, defaultEdition string, passageReader EmbeddedPassageReader, readers map[string]CatalogDetailReader) {
	registerDashboardRoutes(mux, snapshots, embedded, defaultEdition, []EmbeddedPassageReader{passageReader}, readers)
}

func registerDashboardRoutes(mux *http.ServeMux, snapshots *catalog.SearchSnapshots, embedded EmbeddedNameReader, defaultEdition string, passageReaders []EmbeddedPassageReader, readers map[string]CatalogDetailReader) {
	names := NewDashboardNameIndex(snapshots, embedded)
	passages := NewDashboardPassageIndex(snapshots, passageReaders...)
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

type EmbeddedSearchIndex interface {
	ListSearchableItems(context.Context, string) ([]domainsearch.SearchableItem, error)
}

type IndexedEmbeddedNames struct {
	index           EmbeddedSearchIndex
	monsterResolver MonsterSlugResolver
}

func NewIndexedEmbeddedNames(index EmbeddedSearchIndex, resolvers ...MonsterSlugResolver) *IndexedEmbeddedNames {
	reader := &IndexedEmbeddedNames{index: index}
	if len(resolvers) > 0 {
		reader.monsterResolver = resolvers[0]
	}
	return reader
}

func (reader *IndexedEmbeddedNames) ListDashboardNames(ctx context.Context, edition string) ([]DashboardNameItem, string, error) {
	if reader == nil || reader.index == nil {
		return nil, "", fmt.Errorf("embedded search index unavailable")
	}
	collectionNames := collections.GetAllCollections()
	sort.Slice(collectionNames, func(i, j int) bool { return collectionNames[i] < collectionNames[j] })
	var result []DashboardNameItem
	for _, collection := range collectionNames {
		items, err := reader.index.ListSearchableItems(ctx, collection.String())
		if err != nil {
			return nil, "", err
		}
		for _, item := range items {
			source, slug, ok := strings.Cut(item.ID, "/")
			if !ok || source != edition {
				continue
			}
			href := embeddedHref(collection.String(), edition, slug)
			if href == "" {
				continue
			}
			resourceType := embeddedResourceType(collection.String(), edition)
			if collection == collections.Mostri && reader.monsterResolver != nil {
				if canonical, found, err := reader.monsterResolver.CanonicalSlug(ctx, edition, slug); err == nil && found && canonical != "" {
					slug = canonical
					resourceType = "monsters"
					href = catalogHref(edition, resourceType, slug, "")
				}
			}
			result = append(result, DashboardNameItem{Href: href, Name: item.Title, Kind: embeddedKindLabel(collection.String()), ResourceType: resourceType, Slug: slug})
		}
	}
	return result, "embedded-" + edition, nil
}

func embeddedResourceType(collection string, edition string) string {
	switch collection {
	case "incantesimi":
		return "spells"
	case "mostri":
		return "monsters"
	case "classi":
		return "classes"
	case "backgrounds":
		return "backgrounds"
	case "talenti":
		return "feats"
	case "equipaggiamenti":
		return "equipment"
	case "oggetti_magici":
		return "magic-items"
	case "specie":
		if edition == "5e" {
			return "races"
		}
		return "species"
	case "glossario":
		return "conditions"
	case "regole":
		return "rules"
	default:
		return ""
	}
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
		facts = append(facts, label+" "+value)
	}
	if len(facts) == 0 {
	}
	return strings.Join(facts, " · ")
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
