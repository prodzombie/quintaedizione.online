package web

import (
	"net/http"
	"net/url"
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
		found := false
		for _, item := range known.Items {
			if item.Href == ref {
				found = true
				break
			}
		}
		if !found {
			http.NotFound(w, r)
			return
		}
		resource, routeEdition, slug, classSlug, ok := catalogReference(ref)
		if !ok || routeEdition != edition {
			http.NotFound(w, r)
			return
		}
		reader := readers[edition]
		if reader == nil {
			http.Error(w, "catalog detail unavailable", http.StatusServiceUnavailable)
			return
		}
		detail, err := reader.GetDetail(r.Context(), resource, slug, classSlug)
		if err != nil || detail.Slug != slug || detail.ResourceType != resource {
			http.NotFound(w, r)
			return
		}
		data := catalogDetailPageData(detail, edition)
		passageName := ""
		if encoded := r.URL.Query().Get("at"); encoded != "" {
			_, sections, err := passages.Sections(r.Context(), edition)
			var selected DashboardPreview
			if err != nil || !restorePassage(&selected, sections, ref, encoded) {
				writePreview(w, http.StatusGone, DashboardPreview{Available: false})
				return
			}
			passageName = selected.Match
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := siteTemplates.CatalogDetailFragment(data, passageName).Render(r.Context(), w); err != nil {
			http.Error(w, "catalog entry render failed", http.StatusInternalServerError)
		}
	})
}

func catalogReference(ref string) (resource, edition, slug, classSlug string, ok bool) {
	parsed, err := url.Parse(ref)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.Fragment != "" || parsed.RawQuery != "" && !strings.HasPrefix(parsed.RawQuery, "class_slug=") {
		return "", "", "", "", false
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) != 4 || parts[0] != "catalog" {
		return "", "", "", "", false
	}
	resource, edition, slug = parts[1], parts[2], parts[3]
	if catalogResourceLabels[resource] == "" || slug == "" || edition != "5e" && edition != "5.5e" {
		return "", "", "", "", false
	}
	if parsed.RawQuery != "" {
		classSlug = parsed.Query().Get("class_slug")
		if resource != "subclasses" || classSlug == "" || len(parsed.Query()) != 1 {
			return "", "", "", "", false
		}
	}
	return resource, edition, slug, classSlug, true
}
