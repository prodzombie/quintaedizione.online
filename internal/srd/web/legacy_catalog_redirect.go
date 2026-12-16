package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"unicode"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/domain/collections"
	catalogapi "github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
	"golang.org/x/text/unicode/norm"
)

type LegacyCatalogTitleLookup func(context.Context, string, string, string) (string, error)

var legacyCatalogTypes = map[collections.CollectionName]string{
	collections.Incantesimi:     "spells",
	collections.Mostri:          "monsters",
	collections.OggettiMagici:   "magic-items",
	collections.Classi:          "classes",
	collections.Backgrounds:     "backgrounds",
	collections.Talenti:         "feats",
	collections.Specie:          "species",
	collections.Equipaggiamenti: "equipment",
	collections.Regole:          "rules",
	collections.Glossario:       "conditions",
}

func LegacyCatalogDetailHandler(searchers map[string]CatalogSearcher, details map[string]CatalogDetailReader, titleLookup LegacyCatalogTitleLookup, fallback http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		collection := r.PathValue("collection")
		source := r.PathValue("source")
		legacySlug := r.PathValue("slug")
		detailReader := details[source]
		searcher := searchers[source]
		resourceType := legacyCatalogTypes[collections.CollectionName(collection)]
		if resourceType == "species" && source == "5e" {
			resourceType = "races"
		}
		if resourceType == "" || searcher == nil || detailReader == nil || titleLookup == nil {
			serveLegacyCatalogFallback(w, r, fallback)
			return
		}
		title, err := titleLookup(r.Context(), collection, source, legacySlug)
		name := normalizeCatalogName(title)
		if err != nil || name == "" {
			serveLegacyCatalogFallback(w, r, fallback)
			return
		}
		results, err := searcher.Search(r.Context(), title)
		if err != nil {
			serveLegacyCatalogFallback(w, r, fallback)
			return
		}
		if len(results) >= 20 {
			serveLegacyCatalogFallback(w, r, fallback)
			return
		}
		var match *catalogapi.SearchResult
		for _, result := range results {
			if result.ResourceType != resourceType || result.Slug == "" {
				continue
			}
			if normalizeCatalogName(result.Name) != name {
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
		detail, err := detailReader.GetDetail(r.Context(), resourceType, match.Slug, "")
		if err != nil || !detail.Complete || detail.Slug != match.Slug || detail.ResourceType != match.ResourceType ||
			normalizeCatalogName(detail.Name) != name {
			serveLegacyCatalogFallback(w, r, fallback)
			return
		}
		location := catalogHref(source, match.ResourceType, match.Slug, match.ClassSlug)
		parsed, err := url.Parse(location)
		if err != nil || parsed.Path == "" {
			serveLegacyCatalogFallback(w, r, fallback)
			return
		}
		query := r.URL.Query()
		if match.ClassSlug != "" {
			query.Set("class_slug", match.ClassSlug)
		}
		parsed.RawQuery = query.Encode()
		location = parsed.String()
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
