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

type embeddedNamesFixture struct{}

func (embeddedNamesFixture) ListDashboardNames(_ context.Context, edition string) ([]DashboardNameItem, string, error) {
	if edition != "5.5e" {
		return nil, "embedded-r7", nil
	}
	return []DashboardNameItem{{Href: "/srd/glossario/5.5e/concentrazione", Name: "Concentrazione", Kind: "Glossario"}}, "embedded-r7", nil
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
