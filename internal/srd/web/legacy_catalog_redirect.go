package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"unicode"

	catalogapi "github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
	"golang.org/x/text/unicode/norm"
)

type LegacyCatalogTitleLookup func(context.Context, string, string, string) (string, error)

var legacyCollectionResourceTypes = map[string]map[string]struct{}{
	"backgrounds":     {"backgrounds": {}},
	"classi":          {"classes": {}, "subclasses": {}},
	"equipaggiamenti": {"equipment": {}},
	"incantesimi":     {"spells": {}},
	"mostri":          {"monsters": {}},
	"oggetti_magici":  {"magic-items": {}},
	"regole":          {"rules": {}},
	"specie":          {"species": {}},
	"talenti":         {"feats": {}},
}

func LegacyCatalogDetailHandler(searchers map[string]CatalogSearcher, titleLookup LegacyCatalogTitleLookup, fallback http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		collection := r.PathValue("collection")
		source := r.PathValue("source")
		legacySlug := r.PathValue("slug")
		expectedTypes, supported := legacyCollectionResourceTypes[collection]
		searcher := searchers[source]
		if !supported || searcher == nil || titleLookup == nil {
			serveLegacyCatalogFallback(w, r, fallback)
			return
		}
		title, err := titleLookup(r.Context(), collection, source, legacySlug)
		if err != nil || strings.TrimSpace(title) == "" {
			serveLegacyCatalogFallback(w, r, fallback)
			return
		}
		results, err := searcher.Search(r.Context(), title)
		if err != nil {
			http.Error(w, "catalog detail unavailable", http.StatusServiceUnavailable)
			return
		}
		if len(results) >= 20 {
			serveLegacyCatalogFallback(w, r, fallback)
			return
		}
		var match *catalogapi.SearchResult
		for _, result := range results {
			if _, ok := expectedTypes[result.ResourceType]; !ok || result.Slug == "" {
				continue
			}
			if normalizeCatalogName(result.Name) != normalizeCatalogName(title) {
				continue
			}
			if match != nil {
				serveLegacyCatalogFallback(w, r, fallback)
				return
			}
			candidate := result
			match = &candidate
		}
		if match == nil {
			serveLegacyCatalogFallback(w, r, fallback)
			return
		}
		location := "/catalog/" + url.PathEscape(match.ResourceType) + "/" + url.PathEscape(source) + "/" + url.PathEscape(match.Slug)
		query := r.URL.Query()
		if match.ClassSlug != "" {
			query.Set("class_slug", match.ClassSlug)
		}
		if encoded := query.Encode(); encoded != "" {
			location += "?" + encoded
		}
		http.Redirect(w, r, location, http.StatusMovedPermanently)
	})
}

func normalizeCatalogName(value string) string {
	var normalized strings.Builder
	for _, char := range norm.NFD.String(strings.ToLower(value)) {
		if unicode.Is(unicode.Mn, char) {
			continue
		}
		if unicode.IsLetter(char) || unicode.IsNumber(char) {
			normalized.WriteRune(char)
		}
	}
	return normalized.String()
}

func serveLegacyCatalogFallback(w http.ResponseWriter, r *http.Request, fallback http.Handler) {
	if fallback == nil {
		http.NotFound(w, r)
		return
	}
	fallback.ServeHTTP(w, r)
}
