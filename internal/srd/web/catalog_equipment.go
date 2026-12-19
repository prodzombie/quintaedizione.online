package web

import (
	"fmt"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"
)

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
