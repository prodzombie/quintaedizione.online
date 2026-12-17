package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/domain/collections"
	domainsearch "github.com/emiliopalmerini/quintaedizione.online/internal/srd/domain/search"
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

func RegisterDashboardRoutes(mux *http.ServeMux, snapshots *catalog.SearchSnapshots, embedded EmbeddedNameReader, defaultEdition string) {
	mux.Handle("GET /dashboard/names", DashboardNamesHandler(snapshots, embedded, defaultEdition))
}

type EmbeddedSearchIndex interface {
	ListSearchableItems(context.Context, string) ([]domainsearch.SearchableItem, error)
}

type IndexedEmbeddedNames struct {
	index EmbeddedSearchIndex
}

func NewIndexedEmbeddedNames(index EmbeddedSearchIndex) *IndexedEmbeddedNames {
	return &IndexedEmbeddedNames{index: index}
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
			result = append(result, DashboardNameItem{Href: href, Name: item.Title, Kind: embeddedKindLabel(collection.String())})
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
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		edition := r.URL.Query().Get("edition")
		if edition == "" {
			edition = defaultEdition
		}
		if edition != "5e" && edition != "5.5e" {
			http.Error(w, "catalog edition unavailable", http.StatusServiceUnavailable)
			return
		}
		if snapshots == nil {
			http.Error(w, "catalog names unavailable", http.StatusServiceUnavailable)
			return
		}
		snapshot, err := snapshots.Read(r.Context(), edition)
		if err != nil {
			http.Error(w, "catalog names unavailable", http.StatusServiceUnavailable)
			return
		}
		response := DashboardNamesResponse{Revision: snapshot.Revision, Items: make([]DashboardNameItem, 0, len(snapshot.Items))}
		for _, document := range snapshot.Items {
			href := catalogHref(edition, document.ResourceType, document.Slug, document.ClassSlug)
			kind := catalogResourceLabels[document.ResourceType]
			if href == "" || kind == "" || strings.TrimSpace(document.Name) == "" {
				continue
			}
			response.Items = append(response.Items, DashboardNameItem{
				Href: href, Name: document.Name, Kind: kind, Alias: document.EnglishName, Facts: dashboardFacts(document),
			})
		}
		if embedded != nil {
			embeddedItems, embeddedRevision, err := embedded.ListDashboardNames(r.Context(), edition)
			if err != nil {
				http.Error(w, "embedded names unavailable", http.StatusServiceUnavailable)
				return
			}
			response.Items = append(response.Items, embeddedItems...)
			response.Revision = fmt.Sprintf("%s|%s", response.Revision, embeddedRevision)
		}
		sort.Slice(response.Items, func(i, j int) bool { return response.Items[i].Href < response.Items[j].Href })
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
