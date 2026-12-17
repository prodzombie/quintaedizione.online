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
		"ghoul-api":   {ResourceType: "monsters", Slug: "ghoul-api", Name: "Ghoul", Complete: true},
		"specter-api": {ResourceType: "monsters", Slug: "specter-api", Name: "Specter", Complete: false},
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

func TestS06LegacySpellTitleAndCatalogHitShareCanonicalHref(t *testing.T) {
	hit := catalog.SearchResult{ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco"}
	searcher := &testLegacyCatalogSearcher{results: map[string][]catalog.SearchResult{hit.Name: {hit}}}
	details := legacyCatalogDetailReader{"fireball": {ResourceType: "spells", Slug: "fireball", Name: hit.Name, Complete: true}}
	lookup := func(context.Context, string, string, string) (string, error) { return "Palla di fuoco", nil }
	mux := http.NewServeMux()
	mux.Handle("GET /srd/{collection}/{source}/{slug}", LegacyCatalogDetailHandler(
		map[string]CatalogSearcher{"5.5e": searcher}, map[string]CatalogDetailReader{"5.5e": details}, lookup, nil))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/srd/incantesimi/5.5e/palla-di-fuoco", nil))
	want := catalogHref("5.5e", hit.ResourceType, hit.Slug, hit.ClassSlug)
	if response.Code != http.StatusMovedPermanently || response.Header().Get("Location") != want {
		t.Fatalf("legacy spell redirected to %q, want canonical catalog key %q", response.Header().Get("Location"), want)
	}
}

func TestLegacyCollectionRedirectsOnlyToMatchingCatalogType(t *testing.T) {
	for _, tc := range []struct{ collection, edition, kind string }{
		{"incantesimi", "5e", "spells"},
		{"oggetti_magici", "5.5e", "magic-items"},
		{"classi", "5e", "classes"},
		{"backgrounds", "5e", "backgrounds"},
		{"talenti", "5.5e", "feats"},
		{"specie", "5e", "races"},
		{"specie", "5.5e", "species"},
		{"equipaggiamenti", "5e", "equipment"},
		{"regole", "5e", "rules"},
		{"glossario", "5.5e", "conditions"},
	} {
		t.Run(tc.collection+"/"+tc.edition, func(t *testing.T) {
			searcher := &testLegacyCatalogSearcher{results: map[string][]catalog.SearchResult{
				"Nome storico": {
					{ResourceType: "monsters", Slug: "other", Name: "Nome storico"},
					{ResourceType: tc.kind, Slug: "new", Name: "Nome Storico"},
				},
			}}
			reader := legacyCatalogDetailReader{"new": {ResourceType: tc.kind, Slug: "new", Name: "Nome storico", Complete: true}}
			lookup := func(context.Context, string, string, string) (string, error) { return "Nome storico", nil }
			mux := http.NewServeMux()
			mux.Handle("GET /srd/{collection}/{source}/{slug}", LegacyCatalogDetailHandler(
				map[string]CatalogSearcher{tc.edition: searcher}, map[string]CatalogDetailReader{tc.edition: reader}, lookup, nil))
			response := httptest.NewRecorder()
			path := "/srd/" + tc.collection + "/" + tc.edition + "/old?via=home"
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
			want := "/catalog/" + tc.kind + "/" + tc.edition + "/new?via=home"
			if response.Code != http.StatusMovedPermanently || response.Header().Get("Location") != want {
				t.Fatalf("GET %s returned %d %q, want %s", path, response.Code, response.Header().Get("Location"), want)
			}
		})
	}
}

func TestLegacyServicesKeepTheirExistingReader(t *testing.T) {
	searcher := &testLegacyCatalogSearcher{results: map[string][]catalog.SearchResult{
		"Nome storico": {{ResourceType: "equipment", Slug: "new", Name: "Nome storico"}},
	}}
	reader := legacyCatalogDetailReader{"new": {ResourceType: "equipment", Slug: "new", Name: "Nome storico", Complete: true}}
	lookup := func(context.Context, string, string, string) (string, error) { return "Nome storico", nil }
	fallback := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("services legacy reader")) })
	mux := http.NewServeMux()
	mux.Handle("GET /srd/{collection}/{source}/{slug}", LegacyCatalogDetailHandler(
		map[string]CatalogSearcher{"5e": searcher}, map[string]CatalogDetailReader{"5e": reader}, lookup, fallback))
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/srd/servizi/5e/old", nil))
	if response.Code != http.StatusOK || response.Header().Get("Location") != "" || response.Body.String() != "services legacy reader" {
		t.Fatalf("services detail returned %d, Location %q, body %q; want its existing reader", response.Code, response.Header().Get("Location"), response.Body.String())
	}
}

func TestR27Unmatched2014MagoKeepsItsEmbeddedAddress(t *testing.T) {
	searcher := &testLegacyCatalogSearcher{results: map[string][]catalog.SearchResult{}}
	lookup := func(context.Context, string, string, string) (string, error) { return "Mago", nil }
	fallback := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("Mago embedded reader")) })
	mux := http.NewServeMux()
	mux.Handle("GET /srd/{collection}/{source}/{slug}", LegacyCatalogDetailHandler(
		map[string]CatalogSearcher{"5e": searcher},
		map[string]CatalogDetailReader{"5e": legacyCatalogDetailReader{}}, lookup, fallback))
	response := httptest.NewRecorder()
	path := "/srd/classi/5e/mago"
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	if response.Code != http.StatusOK || response.Header().Get("Location") != "" || response.Body.String() != "Mago embedded reader" {
		t.Fatalf("GET %s returned %d, Location %q, body %q; want embedded 2014 reader at the existing address", path, response.Code, response.Header().Get("Location"), response.Body.String())
	}
}

type unavailableLegacyCatalog struct{}

func (unavailableLegacyCatalog) Search(context.Context, string) ([]catalog.SearchResult, error) {
	return nil, context.DeadlineExceeded
}

func (unavailableLegacyCatalog) CanonicalSlug(context.Context, string, string) (string, bool, error) {
	return "", false, context.DeadlineExceeded
}

func TestLegacyLinksSurviveCatalogOutage(t *testing.T) {
	fallback := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	lookup := func(context.Context, string, string, string) (string, error) { return "Palla di fuoco", nil }
	mux := http.NewServeMux()
	mux.Handle("GET /srd/{collection}/{source}/{slug}", LegacyCatalogDetailHandler(
		map[string]CatalogSearcher{"5e": unavailableLegacyCatalog{}},
		map[string]CatalogDetailReader{"5e": legacyCatalogDetailReader{}}, lookup, fallback))
	mux.Handle("GET /srd/mostri/{source}/{slug}", LegacyMonsterDetailHandler(unavailableLegacyCatalog{}, fallback))
	for _, path := range []string{"/srd/incantesimi/5e/palla-di-fuoco", "/srd/mostri/5e/ghoul"} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusNoContent {
			t.Errorf("%s returned %d, want embedded handler", path, response.Code)
		}
	}
}

func TestUnverifiedCatalogMatchesStayEmbedded(t *testing.T) {
	hit := catalog.SearchResult{ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco"}
	page := make([]catalog.SearchResult, 20)
	page[0] = hit
	valid := catalog.Detail{ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco", Complete: true}
	for _, tc := range []struct {
		reason  string
		results []catalog.SearchResult
		detail  catalog.Detail
	}{
		{"ambiguous name", []catalog.SearchResult{hit, hit}, valid},
		{"truncated search", page, valid},
		{"changed title", []catalog.SearchResult{hit}, catalog.Detail{ResourceType: "spells", Slug: "fireball", Name: "Luce", Complete: true}},
		{"changed slug", []catalog.SearchResult{hit}, catalog.Detail{ResourceType: "spells", Slug: "light", Name: "Palla di fuoco", Complete: true}},
		{"partial detail", []catalog.SearchResult{hit}, catalog.Detail{ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco"}},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			searcher := &testLegacyCatalogSearcher{results: map[string][]catalog.SearchResult{hit.Name: tc.results}}
			reader := legacyCatalogDetailReader{hit.Slug: tc.detail}
			lookup := func(context.Context, string, string, string) (string, error) { return hit.Name, nil }
			fallback := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
			mux := http.NewServeMux()
			mux.Handle("GET /srd/{collection}/{source}/{slug}", LegacyCatalogDetailHandler(
				map[string]CatalogSearcher{"5e": searcher}, map[string]CatalogDetailReader{"5e": reader}, lookup, fallback))
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/srd/incantesimi/5e/palla-di-fuoco", nil))
			if response.Code != http.StatusNoContent {
				t.Fatalf("unverified redirect to %q", response.Header().Get("Location"))
			}
		})
	}
}
