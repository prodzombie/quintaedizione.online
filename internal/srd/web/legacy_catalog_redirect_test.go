package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
)

type testLegacyCatalogSearcher struct {
	results map[string][]catalog.SearchResult
	queries []string
}

type legacyCatalogDetailReader map[string]catalog.Detail

func (r legacyCatalogDetailReader) GetDetail(_ context.Context, resourceType, slug, _ string) (catalog.Detail, error) {
	_ = resourceType
	return r[slug], nil
}

func (s *testLegacyCatalogSearcher) Search(_ context.Context, query string) ([]catalog.SearchResult, error) {
	s.queries = append(s.queries, query)
	return s.results[query], nil
}

func TestLegacyCatalogKeepsPartialResourcesEmbeddedAndRedirectsCompleteMonster(t *testing.T) {
	searcher := &testLegacyCatalogSearcher{results: map[string][]catalog.SearchResult{
		"Palla di fuoco": {{ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco"}},
		"Ghoul":          {{ResourceType: "monsters", Slug: "ghoul-api", Name: "Ghoul"}},
		"Specter":        {{ResourceType: "monsters", Slug: "specter-api", Name: "Specter"}},
	}}
	details := legacyCatalogDetailReader{
		"ghoul-api":   {ResourceType: "monsters", Slug: "ghoul-api", Name: "Ghoul", Complete: true, Monster: &catalog.MonsterResource{Slug: "ghoul-api", Name: "Ghoul", HasCombatStats: true}},
		"specter-api": {ResourceType: "monsters", Slug: "specter-api", Name: "Specter", Complete: false, Monster: &catalog.MonsterResource{Slug: "specter-api", Name: "Specter"}},
	}
	fallback := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("legacy detail")) })
	lookup := func(_ context.Context, _ string, _ string, slug string) (string, error) {
		return map[string]string{"palla-di-fuoco": "Palla di fuoco", "ghoul": "Ghoul", "specter": "Specter"}[slug], nil
	}
	mux := http.NewServeMux()
	mux.Handle("GET /srd/{collection}/{source}/{slug}", LegacyCatalogDetailHandler(map[string]CatalogSearcher{"5e": searcher}, map[string]CatalogDetailReader{"5e": details}, lookup, fallback))

	cases := []struct {
		path         string
		wantLocation string
		wantBody     string
	}{
		{path: "/srd/incantesimi/5e/palla-di-fuoco", wantBody: "legacy detail"},
		{path: "/srd/mostri/5e/ghoul", wantLocation: "/catalog/monsters/5e/ghoul-api"},
		{path: "/srd/mostri/5e/specter", wantBody: "legacy detail"},
	}
	for _, test := range cases {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
		if test.wantLocation != "" {
			if response.Code != http.StatusMovedPermanently || response.Header().Get("Location") != test.wantLocation {
				t.Errorf("GET %s = status %d, Location %q, want %q", test.path, response.Code, response.Header().Get("Location"), test.wantLocation)
			}
		} else if response.Code != http.StatusOK || response.Body.String() != test.wantBody {
			t.Errorf("GET %s = status %d, body %q, want legacy fallback", test.path, response.Code, response.Body.String())
		}
	}
}
