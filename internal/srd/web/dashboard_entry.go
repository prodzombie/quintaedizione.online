package web

import (
	"net/http"
	"net/url"
	"slices"
	"strings"

	siteTemplates "github.com/emiliopalmerini/quintaedizione.online/web/templates"
)

func DashboardEntryHandler(names *DashboardNameIndex, readers map[string]CatalogDetailReader, passages *DashboardPassageIndex) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ref := r.URL.Query().Get("ref")
		edition, ok := referenceEdition(ref)
		if !ok || names == nil || passages == nil {
			http.NotFound(w, r)
			return
		}
		known, err := names.Read(r.Context(), edition)
		if err != nil {
			http.Error(w, "catalog names unavailable", http.StatusServiceUnavailable)
			return
		}
		if !slices.ContainsFunc(known.Items, func(item DashboardNameItem) bool { return item.Href == ref }) {
			http.NotFound(w, r)
			return
		}
		resource, slug, classSlug := referenceParts(ref)
		if catalogHref(edition, resource, slug, classSlug) != ref {
			http.NotFound(w, r)
			return
		}
		reader := readers[edition]
		if reader == nil {
			http.Error(w, "catalog detail unavailable", http.StatusServiceUnavailable)
			return
		}
		detail, err := reader.GetDetail(r.Context(), resource, slug, classSlug)
		if err != nil {
			catalogDetailError(w, err)
			return
		}
		var article strings.Builder
		page := catalogPage{edition: edition, spellHrefs: func() map[string]string { return known.spellHrefs }}
		if err := siteTemplates.CatalogArticle(page.detailPageData(detail)).Render(r.Context(), &article); err != nil {
			http.Error(w, "catalog entry render failed", http.StatusInternalServerError)
			return
		}
		body := article.String()
		if encoded := r.URL.Query().Get("at"); encoded != "" {
			_, sections, err := passages.Sections(r.Context(), edition)
			if err != nil {
				http.Error(w, "catalog passages unavailable", http.StatusServiceUnavailable)
				return
			}
			locator, section, match := resolvePassage(sections, ref, encoded)
			if section == nil {
				writePreview(w, http.StatusGone, DashboardPreview{Available: false})
				return
			}
			body = highlightPassage(body, *section, locator, match)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(body))
	})
}

func referenceParts(ref string) (kind, slug, classSlug string) {
	parsed, err := url.Parse(ref)
	if err != nil {
		return "", "", ""
	}
	parts := strings.Split(parsed.Path, "/")
	if len(parts) != 5 {
		return "", "", ""
	}
	return parts[2], parts[4], parsed.Query().Get("class_slug")
}
