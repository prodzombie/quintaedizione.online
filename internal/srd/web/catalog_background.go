package web

import (
	"fmt"
	"maps"
	"strings"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"
)

func (d catalogPage) feat(data *models.CatalogDetailData, remaining map[string]any) {
	data.Facts = d.take(remaining, "type")
	requirements := copyGroup(remaining, "prerequisites")
	if requirements != nil {
		field := models.CatalogDetailField{Label: "Prerequisiti"}
		required, recognized := requirements["required"].([]any)
		for _, raw := range required {
			rule, ok := raw.(map[string]any)
			if !ok {
				field.Items = append(field.Items, d.value("", raw))
				continue
			}
			rest := maps.Clone(rule)
			field.Fields = append(field.Fields, d.take(rest, "minimumLevel")...)
			field.Fields = append(field.Fields, d.fields(rest, false)...)
		}
		if recognized {
			delete(requirements, "required")
		}
		field.Fields = append(field.Fields, d.fields(requirements, false)...)
		delete(remaining, "prerequisites")
		if len(field.Items)+len(field.Fields) > 0 {
			data.Facts = append(data.Facts, field)
		}
	}
	data.Facts = append(data.Facts, d.take(remaining, "repeatable")...)
}

func (d catalogPage) background(data *models.CatalogDetailData, remaining map[string]any) {
	benefits := copyGroup(remaining, "benefits")
	granted := models.CatalogPanel{ID: "benefits", Label: "Benefici", DescriptionHTML: data.DescriptionHTML}
	if feature, ok := benefits["feature"].(map[string]any); ok && len(feature) == 2 && feature["description"] != nil {
		granted.Heading, _ = feature["name"].(string)
		granted.DescriptionHTML += renderCatalogProse(strings.Join(readableDescriptionParagraphs(feature["description"]), "\n\n"))
		delete(benefits, "feature")
	}
	granted.Fields = d.take(benefits, "feat", "abilityScores", "proficiencies", "startingProficiencies", "languageOptions", "proficiencyChoices")
	granted.Fields = append(granted.Fields, d.take(remaining, "benefits")...)
	data.AddPanel(granted)

	kit := copyGroup(remaining, "startingEquipment")
	equipment := models.CatalogPanel{ID: "equipment", Label: "Equipaggiamento", Heading: "Equipaggiamento iniziale"}
	equipment.Fields = d.take(kit, "items")
	if money, ok := kit["money"].(map[string]any); ok && len(money) == 2 && money["quantity"] != nil && money["unit"] != nil {
		kit["money"] = fmt.Sprint(money["quantity"]) + " " + translateCatalogEnum(d.kind, "unit", fmt.Sprint(money["unit"]))
	}
	equipment.Fields = append(equipment.Fields, d.take(kit, "money", "startingOptions")...)
	if options, ok := kit["options"].([]any); ok {
		for _, raw := range options {
			option := d.value("", raw)
			option.Label = "Scelta"
			option.Alternatives = len(option.Items) > 1
			equipment.Fields = append(equipment.Fields, option)
		}
		delete(kit, "options")
	}
	equipment.Fields = append(equipment.Fields, d.take(remaining, "startingEquipment")...)
	data.AddPanel(equipment)

	personality := copyGroup(remaining, "characteristics")
	fields := d.take(personality, "personalityTraits", "ideals", "bonds", "flaws")
	fields = append(fields, d.take(remaining, "characteristics")...)
	data.AddPanel(models.CatalogPanel{ID: "personality", Label: "Carattere", Fields: fields})
}
