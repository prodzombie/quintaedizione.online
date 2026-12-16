package web

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/application/search"
	domainsearch "github.com/emiliopalmerini/quintaedizione.online/internal/srd/domain/search"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/datastore"
	persistence "github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
	webpkg "github.com/emiliopalmerini/quintaedizione.online/pkg/web"
)

type namesSnapshotReader struct {
	items []catalog.SearchDocument
}

func (r namesSnapshotReader) ListSearchDocuments(context.Context) ([]catalog.SearchDocument, string, error) {
	return r.items, "catalog-r7", nil
}

type countingNamesReader struct {
	calls int
}

type embeddedItemsIndex map[string][]domainsearch.SearchableItem

func (i embeddedItemsIndex) ListSearchableItems(_ context.Context, collection string) ([]domainsearch.SearchableItem, error) {
	return i[collection], nil
}

type monsterAliasFixture map[string]string

func (r monsterAliasFixture) CanonicalSlug(_ context.Context, edition, slug string) (string, bool, error) {
	canonical, ok := r[edition+"/"+slug]
	return canonical, ok, nil
}

func (r *countingNamesReader) ListSearchDocuments(context.Context) ([]catalog.SearchDocument, string, error) {
	r.calls++
	return nil, "snapshot", nil
}

type embeddedNamesFixture struct{}

func (embeddedNamesFixture) ListDashboardNames(_ context.Context, edition string) ([]DashboardNameItem, string, error) {
	if edition != "5.5e" {
		return nil, "embedded-r7", nil
	}
	return []DashboardNameItem{{Href: "/srd/glossario/5.5e/concentrazione", Name: "Concentrazione", Kind: "Glossario"}}, "embedded-r7", nil
}

type countedEmbeddedNames struct {
	calls map[string]int
}

func (r *countedEmbeddedNames) ListDashboardNames(_ context.Context, edition string) ([]DashboardNameItem, string, error) {
	r.calls[edition]++
	return []DashboardNameItem{{Href: embeddedHref("glossario", edition, "term"), Name: "Termine", Kind: "Glossario", Embedded: true}}, "embedded-" + edition, nil
}

func TestS09DashboardNamesReturnsOneEditionCompactNames(t *testing.T) {
	level := int32(3)
	armor, hitPoints := int32(15), int32(10)
	challenge := 0.25
	snapshot := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{
		"5.5e": namesSnapshotReader{items: []catalog.SearchDocument{
			{ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco", EnglishName: "Fireball", SpellLevel: &level, SpellRange: "45 metri", SpellCastingTime: "azione", Sections: []catalog.SearchSection{{ID: "effect", Heading: "Effetto", Text: "DO_NOT_SEND_THIS_SECTION"}}},
			{ResourceType: "monsters", Slug: "goblin", Name: "Goblin guerriero", MonsterArmorClass: &armor, MonsterHitPoints: &hitPoints, MonsterChallengeRating: &challenge},
			{ResourceType: "subclasses", Slug: "path-of-the-berserker", ClassSlug: "barbarian", Name: "Via del berserker"},
		}},
		"5e": namesSnapshotReader{items: []catalog.SearchDocument{{ResourceType: "spells", Slug: "fireball", Name: "Fireball"}}},
	})
	mux := http.NewServeMux()
	RegisterDashboardRoutes(mux, snapshot, embeddedNamesFixture{}, "5.5e")
	handler := webpkg.CompressionMiddleware(mux)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/dashboard/names?edition=5.5e", nil)
	request.Header.Set("Accept-Encoding", "gzip")
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("names status = %d: %s", response.Code, response.Body)
	}
	compressed, err := gzip.NewReader(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(compressed)
	if err != nil {
		t.Fatal(err)
	}
	_ = compressed.Close()
	if strings.Contains(string(data), "DO_NOT_SEND_THIS_SECTION") {
		t.Fatal("compact names response included section text")
	}
	var payload struct {
		Revision string              `json:"revision"`
		Items    []DashboardNameItem `json:"items"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Items) != 4 || payload.Revision == "" {
		t.Fatalf("names payload = %#v", payload)
	}
	byHref := map[string]DashboardNameItem{}
	for _, item := range payload.Items {
		byHref[item.Href] = item
	}
	spell := byHref["/catalog/spells/5.5e/fireball"]
	if spell.Name != "Palla di fuoco" || spell.Alias != "Fireball" || spell.Kind != "Incantesimo" || spell.Facts != "3° livello · 45 metri · azione" {
		t.Fatalf("spell name = %#v", spell)
	}
	if byHref["/catalog/subclasses/5.5e/path-of-the-berserker?class_slug=barbarian"].Name == "" {
		t.Fatalf("subclass destination missing: %#v", byHref)
	}
	if byHref["/srd/glossario/5.5e/concentrazione"].Name != "Concentrazione" {
		t.Fatalf("embedded title missing: %#v", byHref)
	}
	if monster := byHref["/catalog/monsters/5.5e/goblin"]; monster.Facts != "CA 15 · PF 10 · GS 1/4" {
		t.Fatalf("monster facts = %#v", monster)
	}
}

func TestS09ChallengeRatingKeepsSimpleNumbersAndFractions(t *testing.T) {
	for value, want := range map[float64]string{0: "0", 0.125: "1/8", 0.25: "1/4", 0.5: "1/2", 2: "2"} {
		if got := challengeRating(value); got != want {
			t.Errorf("challengeRating(%v) = %q, want %q", value, got, want)
		}
	}
}

func TestS10BrowseAndToolPagesDoNotReadDashboardLists(t *testing.T) {
	reader := &countingNamesReader{}
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": reader})
	mux := http.NewServeMux()
	RegisterDashboardRoutes(mux, snapshots, nil, "5.5e")
	mux.HandleFunc("GET /srd/glossario", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /generatori/", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	for _, path := range []string{"/srd/glossario", "/generatori/"} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusNoContent {
			t.Errorf("GET %s status = %d", path, response.Code)
		}
	}
	if reader.calls != 0 {
		t.Fatalf("browse/tool pages triggered %d dashboard list reads", reader.calls)
	}
}

func TestS10DashboardNamesRemainAvailableWithoutCatalogEndpoints(t *testing.T) {
	mux := http.NewServeMux()
	RegisterDashboardRoutes(mux, nil, embeddedNamesFixture{}, "5.5e")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/dashboard/names", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"revision":"embedded-r7"`) || !strings.Contains(response.Body.String(), "Concentrazione") {
		t.Fatalf("embedded fallback status=%d body=%s", response.Code, response.Body)
	}
}

func TestS03DashboardProjectionIsReadOncePerEdition(t *testing.T) {
	first := &countingNamesReader{}
	second := &countingNamesReader{}
	reads := &countedEmbeddedNames{calls: make(map[string]int)}
	index := NewDashboardNameIndex(catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5e": first, "5.5e": second}), reads)
	for _, edition := range []string{"5.5e", "5.5e", "5e"} {
		if _, err := index.Read(t.Context(), edition); err != nil {
			t.Fatal(err)
		}
	}
	if first.calls != 1 || second.calls != 1 || reads.calls["5e"] != 1 || reads.calls["5.5e"] != 1 {
		t.Fatalf("API reads 5e=%d 5.5e=%d embedded reads=%v", first.calls, second.calls, reads.calls)
	}
}

func TestS07EmbeddedMonsterAliasUsesVerifiedCatalogIdentity(t *testing.T) {
	index := embeddedItemsIndex{"mostri": {{ID: "5.5e/lupo-mannaro", Title: "Lupo mannaro"}}}
	reader := NewIndexedEmbeddedNames(index, monsterAliasFixture{"5.5e/lupo-mannaro": "werewolf-human"})
	items, _, err := reader.ListDashboardNames(t.Context(), "5.5e")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Href != "/catalog/monsters/5.5e/werewolf-human" || items[0].Slug != "werewolf-human" {
		t.Fatalf("verified alias item = %#v", items)
	}
}

func TestS05RealGlossaryIndexIncludesConcentrazioneDestination(t *testing.T) {
	data, err := os.ReadFile("../../../output/glossary.json")
	if err != nil {
		t.Fatal(err)
	}
	var records []struct {
		ID   string `json:"id"`
		Term string `json:"term"`
	}
	if err := json.Unmarshal(data, &records); err != nil {
		t.Fatal(err)
	}
	documents := make([]map[string]any, 0, len(records))
	for _, record := range records {
		documents = append(documents, map[string]any{"_id": record.ID, "_source_short": "5.5e", "title": record.Term})
	}
	documents = append(documents, map[string]any{"_id": "concentrazione-altro", "_source_short": "5.5e", "title": "Concentrazione"})
	store := datastore.NewStore(map[string][]map[string]any{"glossario": documents})
	index := search.NewFuzzySearchService(persistence.NewSearchRepository(store, "5.5e"))
	names := NewIndexedEmbeddedNames(index)
	items, _, err := names.ListDashboardNames(t.Context(), "5.5e")
	if err != nil {
		t.Fatal(err)
	}
	concentrationHrefs := map[string]bool{}
	for _, item := range items {
		if item.Name == "Concentrazione" {
			concentrationHrefs[item.Href] = true
		}
	}
	if len(concentrationHrefs) != 2 || !concentrationHrefs["/srd/glossario/5.5e/concentrazione"] || !concentrationHrefs["/srd/glossario/5.5e/concentrazione-altro"] {
		t.Fatalf("same-title embedded identities = %v", concentrationHrefs)
	}
}
