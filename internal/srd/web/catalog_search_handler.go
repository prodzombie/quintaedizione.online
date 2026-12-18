package web

import (
	"context"
	"encoding/json"
	"net/http"
	"unicode/utf8"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
)

type CatalogSearcher interface {
	Search(rctx context.Context, query string) ([]catalog.SearchResult, error)
}

type partialResult struct {
	catalog.SearchResult
	Href string `json:"href"`
	Kind string `json:"kind"`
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
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		query := r.URL.Query().Get("q")
		if utf8.RuneCountInString(query) < 3 {
			_ = json.NewEncoder(w).Encode([]catalog.SearchResult{})
			return
		}
		results, err := searcher.Search(r.Context(), query)
		if err != nil {
			http.Error(w, "catalog search unavailable", http.StatusServiceUnavailable)
			return
		}
		items := make([]partialResult, 0, len(results))
		for _, result := range results {
			href := catalogHref(edition, result.ResourceType, result.Slug, result.ClassSlug)
			if href != "" {
				items = append(items, partialResult{SearchResult: result, Href: href, Kind: catalogResourceLabel(result.ResourceType, result.Slug)})
			}
		}
		_ = json.NewEncoder(w).Encode(items)
	})
}
