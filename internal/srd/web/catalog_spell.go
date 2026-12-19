package web

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"
)

// Work on copies so the exports retain the original nested fields.
func (d catalogPage) spellCasting(data *models.CatalogDetailData, remaining map[string]any) {
	targeting := copyGroup(remaining, "targeting")
	delete(targeting, "areaOfEffect") // Only expose the verified measurement in SpellArea.
	casting := copyGroup(remaining, "casting")
	duration := copyGroup(remaining, "duration")
	if d.edition == "5e" {
		separateSpellDuration(duration, remaining, data)
	}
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
}

// Some 2014 records append the whole effect to the duration. Compare the
// complete prose (with or without the separate Markdown tables) before
// removing anything. Some records supply the higher-level rule only here.
func separateSpellDuration(duration, fields map[string]any, data *models.CatalogDetailData) {
	paragraphs := data.DescriptionParagraphs
	raw, _ := duration["text"].(string)
	if raw == "" || len(paragraphs) == 0 {
		return
	}
	plain := func(text string) string {
		text = strings.NewReplacer("•", " ", "|", " ", "#####", "", "---", "").Replace(text)
		return strings.Join(strings.Fields(text), " ")
	}
	body, higher, _ := strings.Cut(raw, " Ai livelli superiori. ")
	var prose []string
	for _, line := range paragraphs {
		if !strings.HasPrefix(line, "|") && !strings.HasPrefix(line, "#####") {
			prose = append(prose, line)
		}
	}
	for _, lines := range [][]string{paragraphs, prose} {
		effect := plain(strings.Join(lines, " "))
		value, matched := strings.CutSuffix(plain(body), " "+effect)
		if !matched || value == "" || effect == "" {
			continue
		}
		if higher != "" {
			original := readableDescriptionParagraphs(fields["higherLevel"])
			if len(original) == 0 {
				fields["higherLevel"] = []any{higher}
			} else if plain(strings.Join(original, " ")) != plain(higher) {
				return
			}
		}
		duration["text"] = value
		return
	}
	// A 2014 table can interrupt a sentence (e.g. Reincarnazione). Restore
	// the intervening clause only if both the introduction and every row
	// through to the end of the spell match the second copy.
	if higher != "" {
		return
	}
	for i, line := range paragraphs {
		if i == 0 || !strings.HasPrefix(line, "|") || i+1 >= len(paragraphs) || !strings.HasPrefix(paragraphs[i+1], "|---") {
			continue
		}
		before := plain(strings.Join(paragraphs[:i], " "))
		after := plain(strings.Join(paragraphs[i:], " "))
		prefix, matched := strings.CutSuffix(plain(body), " "+after)
		value, missing, found := strings.Cut(prefix, " "+before+" ")
		if !matched || !found || value == "" || missing == "" {
			continue
		}
		duration["text"] = value
		display := strings.Join(paragraphs[:i], "\n\n") + " " + missing + "\n\n" + strings.Join(paragraphs[i:], "\n\n")
		data.DescriptionHTML = renderCatalogProse(display)
		return
	}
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
	damages, _ := effects["damage"].([]any)
	rows := spellLevels(damages, "damageAtSlotLevel")
	if ability == "" || len(rows) == 0 || rows[0].Level != fmt.Sprint(fields["level"]) {
		return nil
	}
	slug, _ := dcType["slug"].(string)
	if fullName := catalogAbilityNames[slug]; fullName != "" {
		ability = fullName
	} else if ability == "DES" {
		ability = "Destrezza"
	}
	details, _ := savingThrow["description"].(string)
	return &models.CatalogSpellResolution{Ability: ability, Failure: rows[0].Value, Success: success, SuccessDetails: details, DamageByLevel: rows[1:]}
}

// A level can carry multiple damage types. Project only complete tables and
// leave unrecognized shapes in the article instead of losing their details.
func spellLevels(series []any, key string) []models.CatalogSpellLevel {
	values := map[int][]string{}
	for _, raw := range series {
		item, _ := raw.(map[string]any)
		byLevel, _ := item[key].(map[string]any)
		if len(byLevel) == 0 || len(withoutFields(item, key, "damageType")) != 0 {
			return nil
		}
		damageType, _ := item["damageType"].(map[string]any)
		name, _ := damageType["name"].(string)
		for text, value := range byLevel {
			level, err := strconv.Atoi(text)
			dice, _ := value.(string)
			if err != nil || dice == "" {
				return nil
			}
			if name != "" {
				dice += " " + name
			}
			values[level] = append(values[level], dice)
		}
	}
	var levels []int
	for n := range values {
		levels = append(levels, n)
	}
	sort.Ints(levels)
	var rows []models.CatalogSpellLevel
	for _, level := range levels {
		rows = append(rows, models.CatalogSpellLevel{Level: strconv.Itoa(level), Value: strings.Join(values[level], "; ")})
	}
	return rows
}

func (d catalogPage) spellEffects(data *models.CatalogDetailData, fields map[string]any) {
	effects := copyGroup(fields, "effects")
	if effects == nil {
		return
	}
	const slotTitle = "Progressione per livello dello slot"
	addTable := func(title, label string, rows []models.CatalogSpellLevel) {
		if len(rows) > 0 {
			data.SpellTables = append(data.SpellTables, models.CatalogSpellTable{Title: title, Label: label, Rows: rows})
		}
	}
	data.SpellQuick = append(data.SpellQuick, d.take(effects, "attackType")...)
	if save := data.SpellResolution; save != nil {
		addTable(slotTitle, "Danni", save.DamageByLevel)
		delete(effects, "damage")
		delete(effects, "savingThrow")
	} else {
		throw, _ := effects["savingThrow"].(map[string]any)
		if ability, ok := throw["dcType"].(map[string]any); ok && throw["dcSuccess"] != "other" {
			field := d.value("ability-scores", ability)
			field.Label = "Tiro salvezza"
			if slug, _ := ability["slug"].(string); catalogAbilityNames[slug] != "" {
				field.Value = catalogAbilityNames[slug]
			}
			data.SpellQuick = append(data.SpellQuick, field)
			extra := withoutFields(throw, "dcType")
			data.SpellQuick = append(data.SpellQuick, d.take(extra, "dcSuccess")...)
			effects["savingThrow"] = extra
		}
		damage, _ := effects["damage"].([]any)
		if rows := spellLevels(damage, "damageAtCharacterLevel"); len(rows) > 0 {
			addTable("Progressione per livello del personaggio", "Danni", rows)
			delete(effects, "damage")
		} else if rows := spellLevels(damage, "damageAtSlotLevel"); len(rows) > 1 {
			addTable(slotTitle, "Danni", rows)
			delete(effects, "damage")
		}
	}
	if heal := effects["healAtSlotLevel"]; heal != nil {
		if rows := spellLevels([]any{map[string]any{"healAtSlotLevel": heal}}, "healAtSlotLevel"); len(rows) > 0 {
			addTable("Guarigione per livello dello slot", "Guarigione", rows)
			delete(effects, "healAtSlotLevel")
		}
	}
}
