package web

import (
	"fmt"
	"maps"
	"sort"
	"strconv"
	"strings"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"
)

// Work on copies so the exports retain the original nested fields.
func (d catalogPage) spellCasting(data *models.CatalogDetailData, fields map[string]any) map[string]any {
	remaining := maps.Clone(fields)
	targeting := copyGroup(remaining, "targeting")
	delete(targeting, "areaOfEffect") // Only expose the verified measurement in SpellArea.
	casting := copyGroup(remaining, "casting")
	duration := copyGroup(remaining, "duration")
	data.SpellBasics = d.take(remaining, "level", "school")
	data.SpellBasics = append(data.SpellBasics, d.take(duration, "concentration")...)
	data.SpellBasics = append(data.SpellBasics, d.take(casting, "ritual")...)
	data.SpellQuick = append(d.take(targeting, "range"), d.take(casting, "time")...)
	data.SpellHigher = d.take(remaining, "higherLevel")

	components := copyGroup(casting, "components")
	codes, _ := components["codes"].([]any)
	var parts []string
	for _, code := range codes {
		parts = append(parts, fmt.Sprint(code))
	}
	line := strings.Join(parts, ", ")
	if material, _ := components["material"].(string); material != "" {
		if line != "" {
			line += " (" + material + ")"
		} else {
			line = material
		}
	}
	var facts []models.CatalogDetailField
	if line != "" {
		facts = append(facts, models.CatalogDetailField{Label: "Componenti", Value: line})
		delete(components, "codes")
		delete(components, "material")
	}
	if text := d.take(duration, "text"); len(text) > 0 {
		text[0].Label = "Durata"
		facts = append(facts, text...)
	}
	data.SpellCasting = append(facts, d.take(remaining, "classes", "subclasses", "casting", "duration")...)
	return remaining
}

func catalogSpellArea(fields map[string]any) string {
	targeting, _ := fields["targeting"].(map[string]any)
	area, _ := targeting["areaOfEffect"].(map[string]any)
	measurement, _ := area["measurement"].(map[string]any)
	kind, _ := measurement["kind"].(string)
	unit, _ := measurement["unit"].(string)
	value := measurement["value"]
	if kind == "" || unit == "" || value == nil || strings.TrimSpace(fmt.Sprint(value)) == "" {
		return ""
	}
	labels := map[string]string{"radius": "Raggio", "diameter": "Diametro", "cone": "Cono", "cube": "Cubo", "line": "Linea", "sphere": "Sfera"}
	label := labels[kind]
	if label == "" {
		return ""
	}
	return label + " " + fmt.Sprint(value) + " " + unit
}

func catalogSpellResolution(fields map[string]any) *models.CatalogSpellResolution {
	effects, ok := fields["effects"].(map[string]any)
	if !ok {
		return nil
	}
	savingThrow, ok := effects["savingThrow"].(map[string]any)
	if !ok {
		return nil
	}
	dcType, _ := savingThrow["dcType"].(map[string]any)
	ability, _ := dcType["name"].(string)
	success, _ := savingThrow["dcSuccess"].(string)
	if success == "half" {
		success = "Metà dei danni"
	} else if success == "none" {
		success = "Nessun danno"
	} else {
		// A special save can govern another effect while damage always applies.
		return nil
	}
	level := fmt.Sprint(fields["level"])
	baseLevel, _ := strconv.Atoi(level)
	var baseDamages []string
	damageByLevel := map[int][]string{}
	if damages, ok := effects["damage"].([]any); ok {
		for _, raw := range damages {
			damage, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			typeMap, _ := damage["damageType"].(map[string]any)
			damageType, _ := typeMap["name"].(string)
			byLevel, _ := damage["damageAtSlotLevel"].(map[string]any)
			for levelText, value := range byLevel {
				dice, ok := value.(string)
				if !ok || dice == "" {
					continue
				}
				slotLevel, err := strconv.Atoi(levelText)
				if err != nil {
					continue
				}
				formatted := dice
				if damageType != "" {
					formatted += " " + damageType
				}
				if slotLevel == baseLevel {
					baseDamages = append(baseDamages, formatted)
				} else if slotLevel > baseLevel {
					damageByLevel[slotLevel] = append(damageByLevel[slotLevel], formatted)
				}
			}
		}
	}
	levels := make([]int, 0, len(damageByLevel))
	for level := range damageByLevel {
		levels = append(levels, level)
	}
	sort.Ints(levels)
	var progression []models.CatalogSpellDamageLevel
	for _, slotLevel := range levels {
		progression = append(progression, models.CatalogSpellDamageLevel{Level: strconv.Itoa(slotLevel), Damage: strings.Join(damageByLevel[slotLevel], "; ")})
	}
	failure := strings.Join(baseDamages, "; ")
	if ability == "" || failure == "" {
		return nil
	}
	slug, _ := dcType["slug"].(string)
	if fullName := catalogAbilityNames[slug]; fullName != "" {
		ability = fullName
	} else if ability == "DES" {
		ability = "Destrezza"
	}
	details, _ := savingThrow["description"].(string)
	return &models.CatalogSpellResolution{Ability: ability, Failure: failure, Success: success, SuccessDetails: details, DamageByLevel: progression}
}
