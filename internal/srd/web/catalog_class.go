package web

import (
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"
)

func catalogSubclassProgression(fields map[string]any, edition string) *models.CatalogSubclassProgression {
	parent, ok := fields["class"].(map[string]any)
	if !ok {
		return nil
	}
	classSlug, _ := parent["slug"].(string)
	className, _ := parent["name"].(string)
	parentHref := (catalogPage{edition: edition}).referenceURL("classes", classSlug)
	if className == "" || parentHref == "" {
		return nil
	}
	features, _ := fields["features"].([]any)
	levels := map[int][]models.CatalogClassFeature{}
	var details []models.CatalogClassFeature
	seen := map[string]bool{}
	progression, _ := fields["progression"].(map[string]any)
	progressionLevels, _ := progression["levels"].([]any)
	for _, rawLevel := range progressionLevels {
		levelFields, ok := rawLevel.(map[string]any)
		if !ok {
			continue
		}
		level, err := strconv.Atoi(fmt.Sprint(levelFields["level"]))
		if err != nil {
			continue
		}
		levelFeatures, _ := levelFields["features"].([]any)
		for featureIndex, rawFeature := range levelFeatures {
			feature, ok := rawFeature.(map[string]any)
			if !ok {
				continue
			}
			name, _ := feature["name"].(string)
			if name == "" {
				continue
			}
			slug, _ := feature["slug"].(string)
			anchor := "subclass-feature-" + slug
			if slug == "" {
				anchor = fmt.Sprintf("subclass-feature-%d-%d", level, featureIndex)
			}
			description := readableDescriptionParagraphs(feature["description"])
			levels[level] = append(levels[level], models.CatalogClassFeature{Level: level, Slug: anchor, Name: name})
			details = append(details, models.CatalogClassFeature{Level: level, Slug: anchor, Name: name, DescriptionHTML: renderCatalogProse(strings.Join(description, "\n\n"))})
			seen[fmt.Sprintf("%d\x00%s", level, name)] = true
		}
	}
	for featureIndex, raw := range features {
		feature, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		level, err := strconv.Atoi(fmt.Sprint(feature["level"]))
		name, _ := feature["name"].(string)
		if err != nil || name == "" || seen[fmt.Sprintf("%d\x00%s", level, name)] {
			continue
		}
		anchor := fmt.Sprintf("subclass-feature-%d-%d", level, featureIndex)
		description := readableDescriptionParagraphs(feature["description"])
		levels[level] = append(levels[level], models.CatalogClassFeature{Level: level, Slug: anchor, Name: name})
		details = append(details, models.CatalogClassFeature{Level: level, Slug: anchor, Name: name, DescriptionHTML: renderCatalogProse(strings.Join(description, "\n\n"))})
	}
	orderedLevels := make([]int, 0, len(levels))
	for level := range levels {
		orderedLevels = append(orderedLevels, level)
	}
	sort.Ints(orderedLevels)
	sort.SliceStable(details, func(i, j int) bool { return details[i].Level < details[j].Level })
	result := &models.CatalogSubclassProgression{ParentName: className, ParentHref: parentHref, Features: details}
	for _, level := range orderedLevels {
		result.Rows = append(result.Rows, models.CatalogClassProgressionRow{Level: level, Features: levels[level]})
	}
	return result
}

func catalogClassProgression(fields map[string]any, edition, classSlug string) *models.CatalogClassProgression {
	progression, ok := fields["progression"].(map[string]any)
	if !ok {
		return nil
	}
	subclassNames := map[string]string{}
	if subclasses, ok := progression["subclasses"].([]any); ok {
		for _, raw := range subclasses {
			if subclass, ok := raw.(map[string]any); ok {
				slug, _ := subclass["slug"].(string)
				name, _ := subclass["name"].(string)
				if slug != "" && name != "" {
					subclassNames[slug] = name
				}
			}
		}
	}
	featureBySlug := map[string]models.CatalogClassFeature{}
	if sourceFeatures, ok := progression["features"].([]any); ok {
		for _, raw := range sourceFeatures {
			feature, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			slug, _ := feature["slug"].(string)
			name, _ := feature["name"].(string)
			if slug == "" || name == "" {
				continue
			}
			description := readableDescriptionParagraphs(feature["description"])
			featureBySlug[slug] = models.CatalogClassFeature{Slug: slug, Name: name, DescriptionHTML: renderCatalogProse(strings.Join(description, "\n\n"))}
		}
	}
	levels := map[int]models.CatalogClassProgressionRow{}
	spellcasting := map[int]map[string]any{}
	page := catalogPage{edition: edition, kind: "classes", slug: classSlug}
	if events, ok := progression["events"].([]any); ok {
		for _, raw := range events {
			event, ok := raw.(map[string]any)
			if !ok || event["level"] == nil {
				continue
			}
			level, err := strconv.Atoi(fmt.Sprint(event["level"]))
			if err != nil {
				continue
			}
			ids := classEventFeatureIDs(event["grants"])
			choices := classEventChoices(event["choices"])
			subclassSlug, _ := event["subclassSlug"].(string)
			row := levels[level]
			row.Level = level
			if subclassSlug == "" {
				if bonus := event["proficiencyBonus"]; bonus != nil {
					row.ProficiencyBonus = "+" + fmt.Sprint(bonus)
				}
				if casting, ok := event["spellcasting"].(map[string]any); ok {
					spellcasting[level] = casting
				}
			}
			row.Choices = append(row.Choices, choices...)
			for _, rawID := range ids {
				slug, ok := rawID.(string)
				if !ok || slug == "" {
					continue
				}
				feature, ok := featureBySlug[slug]
				if !ok {
					feature = models.CatalogClassFeature{Name: "Privilegio"}
				}
				if subclassSlug != "" {
					name := subclassNames[subclassSlug]
					if name == "" {
						name = "Sottoclasse"
					}
					href := page.referenceURL("subclasses", subclassSlug)
					if href != "" && feature.Slug != "" {
						href += "#subclass-feature-" + url.PathEscape(feature.Slug)
					}
					row.Subclasses = append(row.Subclasses, models.CatalogClassSubclassGrant{Href: href, Name: name, Feature: feature})
					continue
				}
				row.Features = append(row.Features, feature)
			}
			levels[level] = row
		}
	}
	orderedLevels := make([]int, 0, len(levels))
	for level := range levels {
		orderedLevels = append(orderedLevels, level)
	}
	sort.Ints(orderedLevels)
	result := &models.CatalogClassProgression{}
	seen := map[string]bool{}
	for _, level := range orderedLevels {
		row := levels[level]
		result.Rows = append(result.Rows, row)
		for _, feature := range row.Features {
			if feature.Slug != "" && !seen[feature.Slug] {
				feature.Level = level
				result.Features = append(result.Features, feature)
				seen[feature.Slug] = true
			}
		}
	}
	addClassSlots(result, spellcasting)
	if len(result.Rows) == 0 && len(result.Features) == 0 {
		return nil
	}
	return result
}

// Retain the supplied columns. Known and prepared spells differ by edition,
// and some classes only have five slot levels.
func addClassSlots(progression *models.CatalogClassProgression, levels map[int]map[string]any) {
	if len(levels) == 0 {
		return
	}
	for _, column := range []struct{ key, label string }{
		{"cantripsKnown", "Trucchetti"}, {"spellsKnown", "Conosciuti"}, {"preparedSpells", "Preparati"},
	} {
		for _, stats := range levels {
			if stats[column.key] == nil {
				continue
			}
			progression.SlotHeaders = append(progression.SlotHeaders, column.label)
			for i := range progression.Rows {
				row := &progression.Rows[i]
				row.Slots = append(row.Slots, classSlotCount(levels[row.Level][column.key]))
			}
			break
		}
	}
	width := 0
	for _, stats := range levels {
		slots, _ := stats["slots"].([]any)
		width = max(width, len(slots))
	}
	for i := range width {
		progression.SlotHeaders = append(progression.SlotHeaders, fmt.Sprintf("Slot %d°", i+1))
	}
	for i := range progression.Rows {
		row := &progression.Rows[i]
		slots, _ := levels[row.Level]["slots"].([]any)
		for j := range width {
			count := "–"
			if j < len(slots) {
				count = classSlotCount(slots[j])
			}
			row.Slots = append(row.Slots, count)
		}
	}
}

func classSlotCount(count any) string {
	if count == nil || fmt.Sprint(count) == "0" {
		return "–"
	}
	return fmt.Sprint(count)
}

func classEventChoices(value any) []string {
	items, _ := value.([]any)
	var choices []string
	for _, raw := range items {
		choice, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		source, _ := choice["source"].(map[string]any)
		label, _ := source["desc"].(string)
		if label == "" {
			count := choice["count"]
			if count == nil {
				count = source["choose"]
			}
			if count != nil {
				label = "Scegli " + fmt.Sprint(count)
			} else {
				label = "Scegli tra le opzioni disponibili"
			}
			if pool, ok := choice["pool"].(string); ok {
				if human, exists := classChoicePoolLabels[pool]; exists {
					label += " " + human
				}
			}
		}
		choices = append(choices, label)
	}
	return choices
}

var classChoicePoolLabels = map[string]string{
	"skill_proficiencies": "competenze nelle abilità",
	"starting_equipment":  "equipaggiamento iniziale",
	"saving_throws":       "tiri salvezza",
}

func classEventFeatureIDs(value any) []any {
	if ids, ok := value.([]any); ok {
		return ids
	}
	if grants, ok := value.(map[string]any); ok {
		if ids, ok := grants["featureIds"].([]any); ok {
			return ids
		}
	}
	return nil
}
