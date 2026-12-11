package web

import (
	"context"
	"net/http"
	"net/url"
)

type MonsterSlugResolver interface {
	CanonicalSlug(context.Context, string, string) (string, bool, error)
}

func LegacyMonsterDetailHandler(resolver MonsterSlugResolver, fallback http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if resolver != nil {
			source := r.PathValue("source")
			legacyID := r.PathValue("slug")
			canonicalSlug, found, err := resolver.CanonicalSlug(r.Context(), source, legacyID)
			if err != nil {
				http.Error(w, "monster detail unavailable", http.StatusServiceUnavailable)
				return
			}
			if found {
				location := "/catalog/monsters/" + url.PathEscape(source) + "/" + url.PathEscape(canonicalSlug)
				if r.URL.RawQuery != "" {
					location += "?" + r.URL.RawQuery
				}
				http.Redirect(w, r, location, http.StatusMovedPermanently)
				return
			}
		}
		if fallback == nil {
			http.NotFound(w, r)
			return
		}
		fallback.ServeHTTP(w, r)
	})
}
