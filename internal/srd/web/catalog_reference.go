package web

import "github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"

func (d catalogPage) equipmentIndex(data *models.CatalogDetailData, remaining map[string]any) {
	members, ok := remaining["equipment"].([]any)
	if !ok {
		return
	}
	delete(remaining, "equipment")
	var ordinary, magical []models.CatalogDetailField
	for _, raw := range members {
		member, _ := raw.(map[string]any)
		if member["kind"] == "magic-items" {
			magical = append(magical, d.value("magic-items", raw))
		} else {
			ordinary = append(ordinary, d.value("equipment", raw))
		}
	}
	for _, group := range []struct {
		id, label string
		items     []models.CatalogDetailField
	}{
		{"equipment", "Equipaggiamento", ordinary},
		{"magic-items", "Oggetti magici", magical},
	} {
		if len(group.items) == 0 {
			continue
		}
		panel := models.CatalogPanel{ID: group.id, Label: group.label,
			Fields: []models.CatalogDetailField{{Label: group.label, Items: group.items}}}
		if len(data.Panels) == 0 {
			panel.DescriptionHTML = data.DescriptionHTML
		}
		data.AddPanel(panel)
	}
}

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
