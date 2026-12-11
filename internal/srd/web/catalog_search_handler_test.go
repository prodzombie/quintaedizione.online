package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
)

type recordingCatalogSearcher struct {
	queries []string
}

func (s *recordingCatalogSearcher) Search(_ context.Context, query string) ([]catalog.SearchResult, error) {
	s.queries = append(s.queries, query)
	return []catalog.SearchResult{}, nil
}

func TestCatalogSearchHandlerSkipsShortQueries(t *testing.T) {
	searcher := &recordingCatalogSearcher{}
	handler := CatalogSearchHandler(searcher)

	for _, query := range []string{"fu", "èa"} {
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

	request := httptest.NewRequest(http.MethodGet, "/catalog-search?q=fuo", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if len(searcher.queries) != 1 || searcher.queries[0] != "fuo" {
		t.Fatalf("eligible query calls = %v, want [fuo]", searcher.queries)
	}
}
