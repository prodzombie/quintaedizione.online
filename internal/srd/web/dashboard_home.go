package web

import (
	"context"
	"net/http"
	"strings"

	siteTemplates "github.com/emiliopalmerini/quintaedizione.online/web/templates"
)

func dashboardHome(names *DashboardNameIndex, passages *DashboardPassageIndex, defaultEdition string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data := siteTemplates.NativeSearch{Edition: r.URL.Query().Get("edition"), Query: strings.TrimSpace(r.URL.Query().Get("q"))}
		if data.Edition != "5e" && data.Edition != "5.5e" {
			data.Edition = defaultEdition
		}
		if data.Query != "" {
			var err error
			data.Results, err = nativeResults(r.Context(), names, passages, data.Edition, data.Query)
			if err != nil {
				data.Message = "Ricerca temporaneamente non disponibile. Riprova."
			} else if len(data.Results) == 0 {
				data.Message = "Nessun risultato."
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := siteTemplates.LandingPage(data).Render(r.Context(), w); err != nil {
			http.Error(w, "dashboard render failed", http.StatusInternalServerError)
		}
	})
}

// A submitted search also works without scripts. Use the same edition snapshot,
// giving names priority over references in the text, once per destination.
func nativeResults(ctx context.Context, names *DashboardNameIndex, passages *DashboardPassageIndex, edition, query string) ([]siteTemplates.NativeResult, error) {
	needle := foldPassageText(query).text
	if needle == "" {
		return nil, nil
	}
	list, err := names.Read(ctx, edition)
	if err != nil {
		return nil, err
	}
	_, sections, err := passages.Sections(ctx, edition)
	if err != nil {
		return nil, err
	}
	matching := make(map[string]bool)
	for _, section := range sections {
		if strings.Contains(section.folded, needle) || strings.Contains(foldPassageText(section.heading).text, needle) {
			matching[section.href] = true
		}
	}
	var titles, references []siteTemplates.NativeResult
	for _, item := range list.Items {
		result := siteTemplates.NativeResult{Href: item.Href, Name: item.Name, Kind: item.Kind, Facts: item.Facts}
		if strings.Contains(foldPassageText(item.Name).text, needle) ||
			strings.Contains(foldPassageText(item.Alias).text, needle) ||
			strings.Contains(foldPassageText(item.LegacyTitle).text, needle) {
			titles = append(titles, result)
		} else if matching[item.Href] {
			references = append(references, result)
		}
	}
	return append(titles, references...), nil
}
