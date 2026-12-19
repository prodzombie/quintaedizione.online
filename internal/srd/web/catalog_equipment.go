package web

import (
	"fmt"
	"strings"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"
)

func (d catalogPage) magicItem(data *models.CatalogDetailData, remaining map[string]any) {
	effect := models.CatalogPanel{ID: "effect", Label: "Effetto", DescriptionHTML: data.DescriptionHTML}
	// Most records open with the kind of item, including any restrictions in 2014.
	if lines := data.DescriptionParagraphs; len(lines) > 1 && !strings.ContainsAny(lines[0], ".!?*|[]\n#") {
		data.Subtitle = lines[0]
		effect.DescriptionHTML = renderCatalogProse(strings.Join(lines[1:], "\n\n"))
	}
	effect.Facts = d.take(remaining, "attunement", "rarity", "equipmentCategory")
	variants := copyGroup(remaining, "variants")
	effect.Fields = d.take(variants, "isVariant")
	data.AddPanel(effect)
	if entries, ok := variants["entries"].([]any); ok && len(entries) > 0 {
		field := d.value("magic-items", entries)
		field.Label = "Varianti"
		data.AddPanel(models.CatalogPanel{ID: "variants", Label: "Varianti", Fields: []models.CatalogDetailField{field}})
		delete(variants, "entries")
	}
}

func (d catalogPage) equipment(data *models.CatalogDetailData, remaining map[string]any) {
	panel := models.CatalogPanel{ID: "use", Label: "Utilizzo", DescriptionHTML: data.DescriptionHTML}
	if remaining["description"] == nil && remaining["descriptionParagraphs"] == nil {
		delete(remaining, "desc")
	}
	if weapon := copyGroup(remaining, "weapon"); weapon != nil {
		for _, key := range []string{"damage", "twoHandedDamage"} {
			if roll, ok := d.damageRoll(weapon[key]); ok {
				roll.Label = catalogFieldLabels[key]
				panel.Facts = append(panel.Facts, roll)
				delete(weapon, key)
			}
		}
		panel.Fields = d.take(weapon, "properties", "mastery", "range", "throwRange", "ammunition", "categoryRange", "weaponCategory", "weaponRange")
	}
	if armor := copyGroup(remaining, "armor"); armor != nil {
		if ac, ok := armor["armorClass"].(map[string]any); ok && ac["base"] != nil {
			base := copyGroup(armor, "armorClass")
			panel.Facts = append(panel.Facts, models.CatalogDetailField{Label: "Classe armatura", Value: fmt.Sprint(base["base"])})
			delete(base, "base")
			if dex, ok := base["dexBonus"].(bool); ok {
				value := "No"
				if dex {
					value = "Sì"
				}
				if maxBonus := base["maxBonus"]; maxBonus != nil {
					value += fmt.Sprintf(" (massimo %v)", maxBonus)
					delete(base, "maxBonus")
				}
				panel.Facts = append(panel.Facts, models.CatalogDetailField{Label: "Bonus di Destrezza", Value: value})
				delete(base, "dexBonus")
			}
		}
		panel.Facts = append(panel.Facts, d.take(armor, "strMinimum", "stealthDisadvantage")...)
		panel.Fields = append(panel.Fields, d.take(armor, "armorCategory", "donTime", "doffTime")...)
	}
	if tool := copyGroup(remaining, "tool"); tool != nil {
		d.toolDetails(&panel, tool)
	}
	if vehicle := copyGroup(remaining, "vehicle"); vehicle != nil {
		if speed, ok := vehicle["speed"].(map[string]any); ok && len(speed) == 2 && speed["quantity"] != nil && speed["unit"] != nil {
			vehicle["speed"] = fmt.Sprint(speed["quantity"]) + " " + translateCatalogEnum(d.kind, "unit", fmt.Sprint(speed["unit"]))
		}
		panel.Facts = append(panel.Facts, d.take(vehicle, "speed", "capacity")...)
		panel.Fields = append(panel.Fields, d.take(vehicle, "vehicleCategory")...)
	}
	if container := copyGroup(remaining, "container"); container != nil {
		panel.Fields = append(panel.Fields, d.take(container, "contents", "storage")...)
	}
	if cost, ok := remaining["cost"].(map[string]any); ok {
		amount := cost["quantity"]
		if amount == nil {
			amount = cost["amount"]
		}
		if len(cost) == 2 && amount != nil && cost["unit"] != nil {
			remaining["cost"] = fmt.Sprint(amount) + " " + fmt.Sprint(cost["unit"])
		} else if len(cost) == 1 && cost["unit"] != nil {
			// A denomination on its own does not imply the item is free.
			remaining["cost"] = "Prezzo non indicato (" + fmt.Sprint(cost["unit"]) + ")"
		}
	} else if remaining["cost"] != nil && d.kind == "poisons" {
		if unit, _ := remaining["costUnit"].(string); unit != "" {
			remaining["cost"] = fmt.Sprint(remaining["cost"]) + " " + unit
			delete(remaining, "costUnit")
		}
	}
	panel.Facts = append(panel.Facts, d.take(remaining, "cost", "weight", "quantity", "type")...)
	panel.Fields = append(panel.Fields, d.take(remaining, "special", "notes", "gearCategory")...)
	removeDuplicateCategory(remaining)
	panel.Fields = append(panel.Fields, d.take(remaining, "equipmentCategory", "equipmentCategories")...)
	data.AddPanel(panel)
}

func (d catalogPage) toolDetails(panel *models.CatalogPanel, tool map[string]any) {
	ability, _ := tool["ability"].(map[string]any)
	panel.Facts = append(panel.Facts, d.take(tool, "ability")...)
	if checks, ok := tool["utilize"].([]any); ok {
		field := models.CatalogDetailField{Label: "Utilizzo"}
		for _, raw := range checks {
			check, _ := raw.(map[string]any)
			name, _ := check["name"].(string)
			dc, _ := check["dc"].(map[string]any)
			score, _ := dc["dcType"].(map[string]any)
			// A tool check has a difficulty, even when the API supplies
			// its default save outcome. The ability is shown in the header.
			if len(check) == 2 && name != "" && len(dc) == 3 && dc["successType"] == "none" && dc["dcValue"] != nil && score["slug"] != nil && score["slug"] == ability["slug"] {
				field.Items = append(field.Items, models.CatalogDetailField{Value: fmt.Sprintf("%s (CD %v)", name, dc["dcValue"])})
			} else {
				field.Items = append(field.Items, d.value("", raw))
			}
		}
		if len(field.Items) > 0 {
			panel.Fields = append(panel.Fields, field)
		}
		delete(tool, "utilize")
	}
	panel.Fields = append(panel.Fields, d.take(tool, "craft", "toolCategory")...)
}

func removeDuplicateCategory(remaining map[string]any) {
	main, _ := remaining["equipmentCategory"].(map[string]any)
	slug, _ := main["slug"].(string)
	categories, _ := remaining["equipmentCategories"].([]any)
	for _, raw := range categories {
		category, _ := raw.(map[string]any)
		if slug != "" && category["slug"] == slug && category["name"] == main["name"] {
			delete(remaining, "equipmentCategory")
			return
		}
	}
}
