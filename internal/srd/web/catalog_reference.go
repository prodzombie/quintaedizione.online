package web

import "github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"

func (d catalogPage) rule(data *models.CatalogDetailData, remaining map[string]any) {
	navigation := copyGroup(remaining, "navigation")
	children := d.take(navigation, "children")
	parents := d.take(navigation, "parent")
	if len(children) == 0 {
		// A single link back belongs immediately after the ruling.
		data.AddPanel(models.CatalogPanel{ID: "rule", Label: "Regola", DescriptionHTML: data.DescriptionHTML, Fields: parents})
		return
	}
	data.AddPanel(models.CatalogPanel{ID: "rule", Label: "Regola", DescriptionHTML: data.DescriptionHTML})
	data.AddPanel(models.CatalogPanel{ID: "sections", Label: "Sottosezioni", Fields: append(children, parents...)})
}
