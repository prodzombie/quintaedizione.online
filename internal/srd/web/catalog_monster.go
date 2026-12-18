package web

import (
	"fmt"
	"strings"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"
)

// Work on the display copy. Conditional armor, movement modes and dice belong
// next to the four numbers, without changing the source used by the exports.
func catalogMonsterCombat(fields map[string]any, edition string) *models.CatalogMonsterCombat {
	page := catalogPage{edition: edition, kind: "monsters"}
	var combat models.CatalogMonsterCombat
	var identity []string
	for _, key := range []string{"type", "subtype", "size", "alignment"} {
		if value, ok := fields[key].(string); ok && value != "" {
			identity = append(identity, translateCatalogEnum(page.kind, key, value))
			delete(fields, key)
		}
	}
	combat.Identity = strings.Join(identity, " · ")
	stat := func(label string, value any) {
		combat.Stats = append(combat.Stats, models.CatalogDetailField{Label: label, Value: fmt.Sprint(value)})
	}
	note := func(label string, value any) {
		combat.Notes = append(combat.Notes, models.CatalogDetailField{Label: label, Value: fmt.Sprint(value)})
	}
	if entries, ok := fields["armorClass"].([]any); ok {
		for i, raw := range entries {
			armor, _ := raw.(map[string]any)
			if armor["value"] == nil {
				continue
			}
			label := "Difesa"
			if i == 0 {
				stat("CA", armor["value"])
			} else {
				label = "CA " + fmt.Sprint(armor["value"])
			}
			var details []models.CatalogDetailField
			for _, key := range []string{"armor", "condition", "spell", "description"} {
				if value := armor[key]; value != nil {
					item := page.value(referenceTypes[key], value)
					if len(item.Items) != 0 {
						details = append(details, item.Items...)
					} else if item.Value != "" {
						details = append(details, item)
					}
				}
			}
			if len(details) > 0 {
				combat.Notes = append(combat.Notes, models.CatalogDetailField{Label: label, Items: details})
			} else if i > 0 {
				note("CA alternativa", armor["value"])
			}
		}
		delete(fields, "armorClass")
	} else if armor := fields["armorClass"]; armor != nil {
		stat("CA", armor)
		delete(fields, "armorClass")
	}
	if hp := fields["hitPoints"]; hp != nil {
		value, dice := hp, fields["hitDice"]
		if data, ok := hp.(map[string]any); ok {
			value, dice = data["value"], data["roll"]
			if dice == nil || dice == "" {
				dice = data["dice"]
			}
		}
		if value != nil {
			stat("PF", value)
			if dice != nil && dice != "" {
				note("Dadi vita", dice)
			}
			delete(fields, "hitPoints")
			delete(fields, "hitDice")
		}
	}
	if speed, ok := fields["speed"].(map[string]any); ok {
		if walk := speed["walk"]; walk != nil && walk != "" {
			stat("Velocità", walk)
		}
		for _, mode := range []string{"burrow", "climb", "fly", "swim"} {
			if value := speed[mode]; value != nil && value != "" {
				note(catalogFieldLabels[mode], value)
			}
		}
		if hover, ok := speed["hover"].(bool); ok {
			if hover {
				note("Volo", "Fluttuare")
			} else {
				note("Volo", "Non fluttua")
			}
		}
		fields["speed"] = withoutFields(speed, "walk", "burrow", "climb", "fly", "swim", "hover")
	}
	if rating := fields["challengeRating"]; rating != nil {
		if value, ok := rating.(float64); ok {
			rating = challengeRating(value)
		}
		stat("GS", rating)
		delete(fields, "challengeRating")
	}
	return &combat
}
