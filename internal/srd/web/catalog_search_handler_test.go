package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
)

type recordingCatalogSearcher struct {
	name    string
	queries []string
	hits    []catalog.SearchResult
}

func (s *recordingCatalogSearcher) Search(_ context.Context, query string) ([]catalog.SearchResult, error) {
	s.queries = append(s.queries, query)
	return s.hits, nil
}

func TestCatalogSearchHandlerRoutesByEdition(t *testing.T) {
	oldEdition := &recordingCatalogSearcher{name: "5e"}
	newEdition := &recordingCatalogSearcher{name: "5.5e"}
	handler := CatalogSearchByEditionHandler(map[string]CatalogSearcher{
		"5e":   oldEdition,
		"5.5e": newEdition,
	}, "5.5e")

	for _, target := range []struct {
		url  string
		want string
	}{
		{url: "/catalog-search?q=fuo&edition=5e", want: "5e"},
		{url: "/catalog-search?q=fuo", want: "5.5e"},
	} {
		request := httptest.NewRequest(http.MethodGet, target.url, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("%s returned status %d", target.url, response.Code)
		}
	}
	if len(oldEdition.queries) != 1 || len(newEdition.queries) != 1 {
		t.Fatalf("edition calls: 5e=%v 5.5e=%v", oldEdition.queries, newEdition.queries)
	}
}

func TestCatalogSearchHandlerSkipsShortQueries(t *testing.T) {
	searcher := &recordingCatalogSearcher{}
	handler := CatalogSearchByEditionHandler(map[string]CatalogSearcher{"5.5e": searcher}, "5.5e")

	for _, query := range []string{"fu", "è", "èa"} {
		request := httptest.NewRequest(http.MethodGet, "/catalog-search?q="+query, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("query %q returned status %d", query, response.Code)
		}
	}
	if len(searcher.queries) != 0 {
		t.Fatalf("short queries reached API: %v", searcher.queries)
	}

	request := httptest.NewRequest(http.MethodGet, "/catalog-search?q=èac", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if len(searcher.queries) != 1 || searcher.queries[0] != "èac" {
		t.Fatalf("eligible query calls = %v, want [èac]", searcher.queries)
	}
}

func TestPartialSearchResultsIncludeTheCatalogRouteAndLabel(t *testing.T) {
	searcher := &recordingCatalogSearcher{hits: []catalog.SearchResult{
		{ResourceType: "subclasses", Slug: "life", ClassSlug: "cleric", Name: "Dominio della vita"},
		{ResourceType: "rules", Slug: "glossary-concentration", Name: "Concentrazione"},
	}}
	handler := CatalogSearchByEditionHandler(map[string]CatalogSearcher{"5.5e": searcher}, "5.5e")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/catalog-search?q=vit", nil))
	var items []DashboardNameItem
	if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Href != "/catalog/subclasses/5.5e/life?class_slug=cleric" || items[0].Kind != "Sottoclasse" || items[1].Kind != "Glossario" {
		t.Errorf("wrong dashboard entries in partial search: %+v", items)
	}
}
