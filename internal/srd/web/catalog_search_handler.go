package web

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/application/search"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
)

type CatalogSearcher interface {
	Search(rctx context.Context, query string) ([]catalog.SearchResult, error)
}

func CatalogSearchByEditionHandler(searchers map[string]CatalogSearcher, defaultEdition string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		edition := r.URL.Query().Get("edition")
		if edition == "" {
			edition = defaultEdition
		}
		searcher, ok := searchers[edition]
		if !ok || searcher == nil {
			http.Error(w, "catalog edition unavailable", http.StatusServiceUnavailable)
			return
		}
		CatalogSearchHandler(searcher).ServeHTTP(w, r)
	})
}

func CatalogSearchHandler(searcher CatalogSearcher) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		query := r.URL.Query().Get("q")
		if !search.EligibleQuery(query) {
			_ = json.NewEncoder(w).Encode([]catalog.SearchResult{})
			return
		}
		results, err := searcher.Search(r.Context(), query)
		if err != nil {
			http.Error(w, "catalog search unavailable", http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(results)
	})
}
