package web

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"
)

var spellHeading = regexp.MustCompile(`(?i)(?:\d+/giorno(?: ciascuno)?|a volontà|trucchetti \(a volontà\)|\d+[°º] livello \(\d+ slot\)):`)

func spellGroupLabel(spell, slots map[string]any) string {
	if label := monsterUsage(spell["usage"]); label != "" {
		return label
	}
	if len(slots) == 0 {
		return "Incantesimi"
	}
	level := fmt.Sprint(spell["level"])
	if spell["level"] == nil || level == "0" {
		return "Trucchetti (a volontà)"
	}
	label := level + "° livello"
	if count := slots[level]; count != nil {
		label += fmt.Sprintf(" (%v slot)", count)
	}
	return label
}

func (page catalogPage) monsterSpells(entry *models.CatalogMonsterTurnAction, source string, casting map[string]any, terms monsterTerms) string {
	ability := terms.ability(page, casting["ability"])
	if source == "" && ability.Value != "" {
		ability.Label = "Caratteristica"
		entry.Rolls = append(entry.Rolls, ability)
	}
	if dc := casting["dc"]; dc != nil {
		terms.rolls[fmt.Sprint("CD", dc)] = false
		if source == "" {
			entry.Rolls = append(entry.Rolls, models.CatalogDetailField{Label: "Tiro salvezza", Value: fmt.Sprint("CD ", dc)})
		}
	}
	if modifier := casting["modifier"]; modifier != nil {
		terms.rolls[signedBonus(modifier)] = false
		if source == "" {
			entry.Rolls = append(entry.Rolls, models.CatalogDetailField{Label: "Per colpire", Value: signedBonus(modifier)})
		}
	}
	if codes, _ := casting["componentsRequired"].([]any); len(codes) > 0 {
		var components []string
		for _, code := range codes {
			components = append(components, fmt.Sprint(code))
		}
		if entry.Usage != "" {
			entry.Usage += " · "
		}
		entry.Usage += "Componenti " + strings.Join(components, ", ")
	}

	spells, _ := casting["spells"].([]any)
	if len(spells) == 0 {
		return source
	}
	slots, _ := casting["slots"].(map[string]any)
	intro, groups := monsterSpellLists(source, spells, slots, page, terms)
	entry.SpellGroups = groups
	return intro
}

// Keep the order, restrictions and casting levels in the original rule.
// Fall back to the prepared list for a missing group or repeated cantrips.
func monsterSpellLists(source string, spells []any, slots map[string]any, page catalogPage, terms monsterTerms) (string, []models.CatalogMonsterSpellGroup) {
	headings := spellHeading.FindAllStringIndex(source, -1)
	var groups []models.CatalogMonsterSpellGroup
	var bodies []string
	for i, span := range headings {
		end := len(source)
		if i+1 < len(headings) {
			end = headings[i+1][0]
		}
		groups = append(groups, models.CatalogMonsterSpellGroup{Label: source[span[0] : span[1]-1]})
		bodies = append(bodies, strings.TrimSpace(source[span[1]:end]))
	}
	intro := source
	if len(headings) > 0 {
		intro = strings.TrimSpace(source[:headings[0][0]])
	}
	for _, raw := range spells {
		spell, _ := raw.(map[string]any)
		name, _ := spell["name"].(string)
		if name == "" {
			continue
		}
		slug, _ := spell["slug"].(string)
		href := page.referenceURL("spells", slug)
		if slug == "" && page.spellHrefs != nil {
			href = page.spellHrefs()[strings.ToLower(name)]
		}
		terms.names[name] = href
		label := spellGroupLabel(spell, slots)
		index := slices.IndexFunc(groups, func(group models.CatalogMonsterSpellGroup) bool {
			key := strings.ReplaceAll(strings.TrimSuffix(group.Label, " ciascuno"), "º", "°")
			return strings.EqualFold(key, label)
		})
		if index < 0 {
			// A frequency may be supplied only by the prose. The existing
			// mention gets its link without creating a second list.
			if strings.Contains(strings.ToLower(source), strings.ToLower(name)) {
				continue
			}
			index = len(groups)
			groups = append(groups, models.CatalogMonsterSpellGroup{Label: label})
			bodies = append(bodies, "")
		}
		note, _ := spell["notes"].(string)
		groups[index].Spells = append(groups[index].Spells, models.CatalogMonsterSpell{Name: name, Href: href, Note: note})
	}
	for i, body := range bodies {
		lower := strings.ToLower(body)
		if body != "" && !slices.ContainsFunc(groups[i].Spells, func(spell models.CatalogMonsterSpell) bool {
			return !strings.Contains(lower, strings.ToLower(spell.Name))
		}) {
			groups[i].DescriptionHTML = renderCatalogProseWith(body, terms.decorate)
			groups[i].Spells = nil
		}
	}
	return intro, groups
}
