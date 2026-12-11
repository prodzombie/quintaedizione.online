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

func (s *testLegacyCatalogSearcher) Search(_ context.Context, query string) ([]catalog.SearchResult, error) {
	s.queries = append(s.queries, query)
	return s.results[query], nil
}

func TestLegacyCatalogDetailRedirectsOnlyExactUnambiguousAPIIdentities(t *testing.T) {
	spells := []catalog.SearchResult{
		{ResourceType: "monsters", Slug: "fire-monster", Name: "Palla di fuoco"},
		{ResourceType: "spells", Slug: "fireball", Name: "Palla di Fuoco"},
	}
	subclasses := []catalog.SearchResult{
		{ResourceType: "subclasses", Slug: "evocation", ClassSlug: "wizard", Name: "Evocazione"},
	}
	capped := make([]catalog.SearchResult, 20)
	capped[0] = catalog.SearchResult{ResourceType: "spells", Slug: "capped", Name: "Capped"}
	for i := 1; i < len(capped); i++ {
		capped[i] = catalog.SearchResult{ResourceType: "spells", Slug: "decoy", Name: "Altro"}
	}
	searcher := &testLegacyCatalogSearcher{results: map[string][]catalog.SearchResult{
		"Palla di fuoco": spells,
		"Evocazione":     subclasses,
		"Capped":         capped,
	}}
	fallback := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("legacy detail"))
	})
	lookup := func(_ context.Context, _ string, source, slug string) (string, error) {
		return map[string]string{
			"5.5e/palla-di-fuoco": "Palla di fuoco",
			"5.5e/evocazione":     "Evocazione",
			"5.5e/capped":         "Capped",
		}[source+"/"+slug], nil
	}
	mux := http.NewServeMux()
	mux.Handle("GET /srd/{collection}/{source}/{slug}", LegacyCatalogDetailHandler(map[string]CatalogSearcher{
		"5.5e": searcher,
	}, lookup, fallback))

	cases := []struct {
		path         string
		wantLocation string
		wantBody     string
	}{
		{path: "/srd/incantesimi/5.5e/palla-di-fuoco", wantLocation: "/catalog/spells/5.5e/fireball"},
		{path: "/srd/classi/5.5e/evocazione", wantLocation: "/catalog/subclasses/5.5e/evocation?class_slug=wizard"},
		{path: "/srd/incantesimi/5.5e/capped", wantBody: "legacy detail"},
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
	if len(searcher.queries) != 3 || searcher.queries[0] != "Palla di fuoco" || searcher.queries[1] != "Evocazione" || searcher.queries[2] != "Capped" {
		t.Fatalf("legacy title queries were %#v", searcher.queries)
	}
}
