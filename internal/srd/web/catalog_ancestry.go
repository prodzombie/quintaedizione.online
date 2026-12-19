package web

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"
)

func (d catalogPage) ancestry(data *models.CatalogDetailData, remaining map[string]any) {
	variants := "subspecies"
	if d.kind == "races" {
		variants = "subraces"
		body := copyGroup(remaining, "characteristics")
		if body["size"] != nil {
			remaining["size"] = body["size"]
			delete(body, "size")
		}
	}
	var sizeNote string
	if size, ok := remaining["size"].(map[string]any); ok && len(size) == 1 {
		if fixed := size["fixed"]; fixed != nil {
			remaining["size"] = fixed
		} else if options, ok := size["options"].(map[string]any); ok {
			remaining["size"] = options
			choice := d.value("", options)
			if fmt.Sprint(options["choose"]) == "1" && len(choice.Items) == 2 && choice.Items[0].Value != "" && choice.Items[1].Value != "" {
				remaining["size"] = choice.Items[0].Value + " o " + choice.Items[1].Value
				sizeNote, _ = options["description"].(string)
			}
		}
	}
	data.Facts = d.take(remaining, "size", "speed", "type")
	traits := d.take(remaining, "traits")
	if sizeNote != "" {
		traits = append(traits, models.CatalogDetailField{Label: "Scelta della taglia", Value: sizeNote})
	}
	if bonuses := copyGroup(remaining, "abilityBonuses"); bonuses != nil {
		if granted := bonuses["granted"]; granted != nil {
			traits = append(traits, d.abilityBonuses(granted))
			delete(bonuses, "granted")
		}
		if options := d.take(bonuses, "options"); len(options) > 0 {
			options[0].Label = "Bonus a scelta"
			traits = append(traits, options...)
		}
	}
	if languages := copyGroup(remaining, "languages"); languages != nil {
		if granted := languages["granted"]; granted != nil {
			field := d.value("languages", granted)
			field.Label = "Linguaggi"
			traits = append(traits, field)
			delete(languages, "granted")
		}
		if options := d.take(languages, "options"); len(options) > 0 {
			options[0].Label = "Linguaggi a scelta"
			traits = append(traits, options...)
		}
	}
	data.AddPanel(models.CatalogPanel{ID: "traits", Label: "Tratti", DescriptionHTML: data.DescriptionHTML, Fields: traits})
	items, ok := remaining[variants].([]any)
	if ok {
		delete(remaining, variants)
		title := catalogFieldLabels[variants]
		panel := models.CatalogPanel{ID: "lineage", Label: title, Heading: title}
		for _, raw := range items {
			item, _ := raw.(map[string]any)
			detail, _ := item["detail"].(map[string]any)
			name, _ := item["name"].(string)
			if name == "" {
				name, _ = detail["name"].(string)
			}
			fields := withoutFields(detail, "race", "species", "description")
			entry := models.CatalogPanelEntry{Name: name, DescriptionHTML: renderCatalogProse(strings.Join(readableDescriptionParagraphs(detail["description"]), "\n\n"))}
			if bonuses := fields["abilityBonuses"]; bonuses != nil {
				entry.Fields = append(entry.Fields, d.abilityBonuses(bonuses))
				delete(fields, "abilityBonuses")
			}
			entry.Fields = append(entry.Fields, d.take(fields, "damageType", "racialTraits")...)
			entry.Fields = append(entry.Fields, d.lineageTraits(fields)...)
			entry.Fields = append(entry.Fields, d.fields(fields, false)...)
			panel.Entries = append(panel.Entries, entry)
		}
		data.AddPanel(panel)
	}
	data.AddPanel(models.CatalogPanel{ID: "characteristics", Label: "Caratteristiche", Fields: d.take(remaining, "characteristics", "languages")})
}

func (d catalogPage) abilityBonuses(raw any) models.CatalogDetailField {
	field := models.CatalogDetailField{Label: catalogFieldLabels["abilityBonuses"]}
	bonuses, ok := raw.([]any)
	if !ok {
		field.Fields = d.fields(map[string]any{"granted": raw}, false)
		return field
	}
	for _, raw := range bonuses {
		bonus, _ := raw.(map[string]any)
		if len(bonus) == 2 && bonus["abilityScore"] != nil && bonus["bonus"] != nil {
			ability := d.value("ability-scores", bonus["abilityScore"])
			ability.Value += " " + signedBonus(bonus["bonus"])
			field.Items = append(field.Items, ability)
		} else {
			field.Items = append(field.Items, d.value("", raw))
		}
	}
	return field
}

func (d catalogPage) lineageTraits(fields map[string]any) []models.CatalogDetailField {
	traits, ok := fields["traits"].([]any)
	if !ok {
		return nil
	}
	byLevel := map[int][]models.CatalogDetailField{}
	var levels []int
	for _, raw := range traits {
		entry, _ := raw.(map[string]any)
		level, err := strconv.Atoi(fmt.Sprint(entry["level"]))
		if err != nil || len(entry) != 2 || entry["trait"] == nil {
			return nil // Let the generic renderer retain unrecognized shapes.
		}
		if _, exists := byLevel[level]; !exists {
			levels = append(levels, level)
		}
		byLevel[level] = append(byLevel[level], d.value("", entry["trait"]))
	}
	delete(fields, "traits")
	sort.Ints(levels)
	var result []models.CatalogDetailField
	for _, level := range levels {
		result = append(result, models.CatalogDetailField{Label: fmt.Sprintf("Livello %d", level), Items: byLevel[level]})
	}
	return result
}
