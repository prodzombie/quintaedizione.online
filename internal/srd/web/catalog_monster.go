package web

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"
)

// Work on the display copy. Conditional armor, movement modes and dice belong
// next to the four numbers, without changing the source used by the exports.
func (page catalogPage) monster(fields map[string]any) *models.CatalogMonster {
	var combat models.CatalogMonster
	page.combatStats(fields, &combat)

	if raw, ok := fields["abilityScores"].(map[string]any); ok {
		scores := withoutFields(raw)
		for _, key := range []string{"strength", "dexterity", "constitution", "intelligence", "wisdom", "charisma"} {
			score, err := strconv.Atoi(fmt.Sprint(raw[key]))
			if err != nil || score < 1 || score > 30 {
				continue
			}
			// Halve before subtracting five so odd low scores round down.
			combat.Scores = append(combat.Scores, models.CatalogAbility{
				Name: catalogFieldLabels[key], Score: score, Modifier: fmt.Sprintf("%+d", score/2-5),
			})
			delete(scores, key)
		}
		fields["abilityScores"] = scores
	}
	for key, dst := range map[string]*[]models.CatalogMonsterTurnAction{
		"actions": &combat.Actions, "bonusActions": &combat.BonusActions, "reactions": &combat.Reactions,
		"legendaryActions": &combat.Legendary, "specialAbilities": &combat.Traits,
	} {
		if actions := monsterActions(fields[key], page); len(actions) > 0 {
			*dst = actions
			delete(fields, key)
		}
	}
	if proficiencies, ok := fields["proficiencies"].([]any); ok {
		var remaining []any
		for _, raw := range proficiencies {
			item, _ := raw.(map[string]any)
			proficiency, _ := item["proficiency"].(map[string]any)
			name, _ := proficiency["name"].(string)
			if name == "" {
				remaining = append(remaining, raw)
				continue
			}
			if value := item["value"]; value != nil {
				name += " " + signedBonus(value)
			}
			if save, ok := strings.CutPrefix(name, "Tiro salvezza: "); ok {
				combat.Saves = append(combat.Saves, save)
			} else {
				combat.Skills = append(combat.Skills, strings.TrimPrefix(name, "Abilità: "))
			}
		}
		fields["proficiencies"] = remaining
	}
	return &combat
}

func (page catalogPage) combatStats(fields map[string]any, combat *models.CatalogMonster) {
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
}

func signedBonus(value any) string {
	text := fmt.Sprint(value)
	if strings.HasPrefix(text, "-") || text == "0" {
		return text
	}
	return "+" + text
}

func monsterUsage(raw any) string {
	usage, _ := raw.(map[string]any)
	switch usage["type"] {
	case "at will":
		return "A volontà"
	case "per day":
		if usage["times"] != nil {
			label := fmt.Sprint(usage["times"]) + "/giorno"
			if lair := usage["timesInLair"]; lair != nil {
				label += fmt.Sprintf(" (%v nella tana)", lair)
			}
			return label
		}
	case "recharge on roll":
		die, _ := usage["dice"].(string)
		maximum, err := strconv.Atoi(strings.TrimPrefix(die, "1d"))
		minimum, _ := strconv.Atoi(fmt.Sprint(usage["minValue"]))
		if err != nil || !strings.HasPrefix(die, "1d") || minimum < 1 || minimum > maximum {
			return ""
		}
		roll := strconv.Itoa(minimum)
		if minimum < maximum {
			roll += "–" + strconv.Itoa(maximum)
		}
		return "Ricarica " + roll + " su " + die
	case "recharge after rest":
		types, _ := usage["restTypes"].([]any)
		var rests []string
		for _, kind := range types {
			switch kind {
			case "short":
				rests = append(rests, "breve")
			case "long":
				rests = append(rests, "lungo")
			default:
				return ""
			}
		}
		if len(rests) > 0 {
			return "Ricarica dopo un riposo " + strings.Join(rests, " o ")
		}
	}
	return ""
}

func monsterActions(value any, page catalogPage) []models.CatalogMonsterTurnAction {
	items, _ := value.([]any)
	var actions []models.CatalogMonsterTurnAction
	for _, raw := range items {
		if action, ok := raw.(map[string]any); ok {
			name, _ := action["name"].(string)
			description := readableDescriptionParagraphs(action["description"])
			detail := withoutFields(action, "name", "description")
			usage := monsterUsage(detail["usage"])
			if usage != "" {
				delete(detail, "usage")
				if strings.Contains(name, usage) {
					usage = ""
				}
			}
			var rolls []models.CatalogDetailField
			if bonus := detail["attackBonus"]; bonus != nil {
				rolls = append(rolls, models.CatalogDetailField{Label: "Per colpire", Value: signedBonus(bonus)})
				delete(detail, "attackBonus")
			}
			if damage, ok := detail["damage"].([]any); ok && len(damage) > 0 {
				var dice []models.CatalogDetailField
				for _, raw := range damage {
					if field, ok := page.damageRoll(raw); ok {
						dice = append(dice, field)
					}
				}
				// Conditional damage or choices must retain the whole structure.
				if len(dice) == len(damage) {
					rolls = append(rolls, models.CatalogDetailField{Label: "Danni", Items: dice})
					delete(detail, "damage")
				}
			}
			projectedFields := page.fields(detail, false)
			if name != "" || usage != "" || len(description) > 0 || len(projectedFields)+len(rolls) > 0 {
				source := strings.Join(description, "\n\n")
				actions = append(actions, models.CatalogMonsterTurnAction{
					Name: name, Usage: usage, DescriptionHTML: renderCatalogProse(source), Rolls: rolls, Fields: projectedFields,
				})
			}
		}
	}
	return actions
}
