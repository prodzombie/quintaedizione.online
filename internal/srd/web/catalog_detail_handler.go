package web

import (
	"context"
	"encoding/json"
	"fmt"
	stdhtml "html"
	"io"
	"maps"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"
	siteTemplates "github.com/emiliopalmerini/quintaedizione.online/web/templates"
	"github.com/gomarkdown/markdown"
	"github.com/gomarkdown/markdown/ast"
	mdhtml "github.com/gomarkdown/markdown/html"
	"github.com/gomarkdown/markdown/parser"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type CatalogDetailReader interface {
	GetDetail(ctx context.Context, resourceType, slug, classSlug string) (catalog.Detail, error)
}

func CatalogDetailByEditionHandler(readers map[string]CatalogDetailReader, defaultEdition string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resourceType := r.PathValue("resource")
		edition := r.PathValue("edition")
		if edition == "" {
			edition = defaultEdition
		}
		reader := readers[edition]
		if reader == nil {
			http.Error(w, "catalog edition unavailable", http.StatusServiceUnavailable)
			return
		}
		detail, err := reader.GetDetail(r.Context(), resourceType, r.PathValue("slug"), r.URL.Query().Get("class_slug"))
		if err != nil {
			if status.Code(err) == codes.NotFound {
				http.Error(w, "catalog entry not found", http.StatusNotFound)
				return
			}
			http.Error(w, "catalog detail unavailable", http.StatusServiceUnavailable)
			return
		}
		data := catalogDetailPageData(detail, edition)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := siteTemplates.CatalogDetailPage(data).Render(r.Context(), w); err != nil {
			http.Error(w, "catalog detail render failed", http.StatusInternalServerError)
		}
	})
}

func catalogDetailPageData(detail catalog.Detail, edition string) models.CatalogDetailData {
	name := detail.Name
	if name == "" {
		name = detail.Slug
	}
	data := models.CatalogDetailData{
		PageData:      models.PageData{Title: name, Description: name + " — " + catalogResourceLabels[detail.ResourceType]},
		ResourceType:  detail.ResourceType,
		ResourceLabel: catalogResourceLabels[detail.ResourceType],
		Edition:       edition,
		Slug:          detail.Slug,
		Name:          name,
		Complete:      detail.Complete,
	}
	if description, ok := detail.Fields["description"]; ok {
		data.DescriptionParagraphs = readableDescriptionParagraphs(description)
	} else if description, ok := detail.Fields["descriptionParagraphs"]; ok {
		data.DescriptionParagraphs = readableDescriptionParagraphs(description)
	}
	data.Description = strings.Join(data.DescriptionParagraphs, "\n\n")
	data.DescriptionHTML = renderCatalogProse(data.Description)
	displayFields := detail.Fields
	if detail.ResourceType == "equipment" || detail.ResourceType == "poisons" {
		data.ItemSummary = catalogItemSummary(detail.Fields, detail.ResourceType)
		if data.ItemSummary != nil {
			displayFields = withoutField(detail.Fields, "cost")
			if detail.ResourceType == "poisons" && detail.Fields["costUnit"] != nil {
				displayFields = withoutField(displayFields, "costUnit")
			}
		}
	}
	if detail.ResourceType == "monsters" {
		data.MonsterCombat = catalogMonsterCombat(detail.Fields, edition)
		data.MonsterTurn = catalogMonsterTurn(detail.Fields, edition, detail.Slug)
		if data.MonsterCombat != nil {
			displayFields = withoutMonsterCombatFields(detail.Fields)
		}
		displayFields = withoutMonsterTurnFields(displayFields)
	}
	if detail.ResourceType == "classes" {
		data.ClassProgression = catalogClassProgression(detail.Fields, edition, detail.Slug)
		if data.ClassProgression != nil {
			if hitDie := detail.Fields["hitDie"]; hitDie != nil {
				data.ClassHitDie = "d" + fmt.Sprint(hitDie)
			}
			displayFields = withoutClassProgressionFields(detail.Fields)
		}
	}
	if detail.ResourceType == "races" || detail.ResourceType == "species" {
		data.AncestrySummary, displayFields = catalogAncestrySummary(detail.ResourceType, displayFields, edition)
	}
	if detail.ResourceType == "subclasses" {
		data.SubclassProgression = catalogSubclassProgression(detail.Fields, edition)
		if data.SubclassProgression != nil {
			displayFields = withoutSubclassProgressionFields(detail.Fields)
		}
	}
	page := catalogPage{edition: edition, kind: detail.ResourceType, slug: detail.Slug}
	if detail.ResourceType == "spells" {
		data.SpellResolution = catalogSpellResolution(detail.Fields)
		data.SpellArea = catalogSpellArea(detail.Fields)
		displayFields = withoutRawSpellArea(displayFields)
		data.SpellCasting, displayFields = page.spellCasting(displayFields)
		if data.SpellResolution != nil {
			displayFields = withoutSpellResolutionFields(displayFields)
		}
	}
	data.Fields = page.fields(displayFields, true)
	if detail.Complete {
		data.Markdown = catalogDetailMarkdown(data.Name, data.Description, detail.Fields)
		if encoded, err := json.MarshalIndent(detail.Fields, "", "  "); err == nil {
			data.JSON = string(encoded)
		}
	}
	return data
}

func catalogAncestrySummary(kind string, fields map[string]any, edition string) ([]models.CatalogDetailField, map[string]any) {
	remaining := make(map[string]any, len(fields))
	for key, value := range fields {
		remaining[key] = value
	}
	characteristics, _ := remaining["characteristics"].(map[string]any)
	var size, sizeDescription any
	if kind == "races" {
		size = characteristics["size"]
		sizeDescription = characteristics["sizeDescription"]
		if characteristics != nil {
			copy := make(map[string]any, len(characteristics))
			for key, value := range characteristics {
				if key != "size" && key != "sizeDescription" {
					copy[key] = value
				}
			}
			if len(copy) == 0 {
				delete(remaining, "characteristics")
			} else {
				remaining["characteristics"] = copy
			}
		}
	} else {
		size = remaining["size"]
		delete(remaining, "size")
	}
	speed, traits := remaining["speed"], remaining["traits"]
	delete(remaining, "speed")
	delete(remaining, "traits")
	page := catalogPage{edition: edition, kind: kind}
	var summary []models.CatalogDetailField
	if size != nil {
		field := page.value("", size)
		if text, ok := size.(string); ok && (text == "Medium" || text == "Small" || text == "Large") {
			field.Value = map[string]string{"Medium": "Media", "Small": "Piccola", "Large": "Grande"}[text]
		}
		if description, ok := sizeDescription.(string); ok && description != "" {
			if field.Value != "" {
				field.Value += ". "
			}
			field.Value += description
		}
		field.Label = "Taglia"
		summary = append(summary, field)
	}
	if speed != nil {
		field := page.value("", speed)
		field.Label = "Velocità"
		summary = append(summary, field)
	}
	if traits != nil {
		field := page.value("", traits)
		field.Label = "Tratti"
		summary = append(summary, field)
	}
	return summary, remaining
}

func catalogItemSummary(fields map[string]any, resourceType string) *models.CatalogItemSummary {
	description := fields["description"]
	if description == nil {
		description = fields["desc"]
	}
	paragraphs := readableDescriptionParagraphs(description)
	cost := fields["cost"]
	costText := ""
	if values, ok := cost.(map[string]any); ok {
		amount := values["quantity"]
		if amount == nil {
			amount = values["amount"]
		}
		unit := values["unit"]
		if amount != nil && unit != nil {
			costText = fmt.Sprint(amount) + " " + fmt.Sprint(unit)
		}
	} else if cost != nil {
		costText = fmt.Sprint(cost)
		if resourceType == "poisons" {
			if unit, ok := fields["costUnit"].(string); ok && unit != "" {
				costText += " " + unit
			}
		}
	}
	if len(paragraphs) == 0 || costText == "" {
		return nil
	}
	return &models.CatalogItemSummary{DescriptionHTML: renderCatalogProse(strings.Join(paragraphs, "\n\n")), Cost: costText}
}

func withoutField(fields map[string]any, excluded string) map[string]any {
	copy := make(map[string]any, len(fields))
	for key, value := range fields {
		if key != excluded {
			copy[key] = value
		}
	}
	return copy
}

func withoutSubclassProgressionFields(fields map[string]any) map[string]any {
	copy := make(map[string]any, len(fields))
	for key, value := range fields {
		if key != "class" && key != "features" && key != "progression" {
			copy[key] = value
		}
	}
	return copy
}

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
	var details []models.CatalogSubclassFeature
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
			levels[level] = append(levels[level], models.CatalogClassFeature{Slug: anchor, Name: name})
			details = append(details, models.CatalogSubclassFeature{Slug: anchor, Name: name, DescriptionHTML: renderCatalogProse(strings.Join(description, "\n\n"))})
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
		levels[level] = append(levels[level], models.CatalogClassFeature{Slug: anchor, Name: name})
		details = append(details, models.CatalogSubclassFeature{Slug: anchor, Name: name, DescriptionHTML: renderCatalogProse(strings.Join(description, "\n\n"))})
	}
	orderedLevels := make([]int, 0, len(levels))
	for level := range levels {
		orderedLevels = append(orderedLevels, level)
	}
	sort.Ints(orderedLevels)
	result := &models.CatalogSubclassProgression{ParentName: className, ParentHref: parentHref, Features: details}
	for _, level := range orderedLevels {
		result.Rows = append(result.Rows, models.CatalogClassProgressionRow{Level: level, Features: levels[level]})
	}
	return result
}

func withoutClassProgressionFields(fields map[string]any) map[string]any {
	copy := make(map[string]any, len(fields))
	for key, value := range fields {
		if key != "progression" && key != "hitDie" {
			copy[key] = value
		}
	}
	if progression, ok := fields["progression"].(map[string]any); ok {
		remaining := make(map[string]any)
		for key, value := range progression {
			if key != "events" && key != "features" {
				remaining[key] = value
			}
		}
		if len(remaining) > 0 {
			copy["progression"] = remaining
		}
	}
	return copy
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
	classFeatureSlugs := map[string]bool{}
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
				classFeatureSlugs[slug] = true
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
	for _, level := range orderedLevels {
		row := levels[level]
		row.Level = level
		result.Rows = append(result.Rows, row)
	}
	features := make([]models.CatalogClassFeature, 0, len(featureBySlug))
	for slug, feature := range featureBySlug {
		if classFeatureSlugs[slug] {
			features = append(features, feature)
		}
	}
	sort.Slice(features, func(i, j int) bool { return features[i].Name < features[j].Name })
	result.Features = features
	if len(result.Rows) == 0 && len(result.Features) == 0 {
		return nil
	}
	return result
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

func withoutMonsterTurnFields(fields map[string]any) map[string]any {
	copy := make(map[string]any, len(fields))
	for key, value := range fields {
		if key != "actions" && key != "bonusActions" && key != "reactions" && key != "proficiencies" {
			copy[key] = value
		}
	}
	return copy
}

func catalogMonsterTurn(fields map[string]any, edition, slug string) *models.CatalogMonsterTurn {
	turn := &models.CatalogMonsterTurn{}
	page := catalogPage{edition: edition, kind: "monsters", slug: slug}
	turn.Actions = monsterActions(fields["actions"], page)
	turn.BonusActions = monsterActions(fields["bonusActions"], page)
	turn.Reactions = monsterActions(fields["reactions"], page)
	if proficiencies, ok := fields["proficiencies"].([]any); ok {
		for _, raw := range proficiencies {
			item, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			proficiency, _ := item["proficiency"].(map[string]any)
			name, _ := proficiency["name"].(string)
			if strings.HasPrefix(name, "Abilità: ") {
				name = strings.TrimPrefix(name, "Abilità: ")
			}
			if value := item["value"]; value != nil && name != "" {
				turn.Skills = append(turn.Skills, name+" "+signedMonsterBonus(value))
			}
		}
	}
	if len(turn.Actions)+len(turn.BonusActions)+len(turn.Reactions)+len(turn.Skills) == 0 {
		return nil
	}
	return turn
}

func signedMonsterBonus(value any) string {
	text := fmt.Sprint(value)
	if strings.HasPrefix(text, "-") || text == "0" {
		return text
	}
	return "+" + text
}

func monsterActions(value any, page catalogPage) []models.CatalogMonsterTurnAction {
	items, _ := value.([]any)
	var actions []models.CatalogMonsterTurnAction
	for _, raw := range items {
		if action, ok := raw.(map[string]any); ok {
			name, _ := action["name"].(string)
			description := readableDescriptionParagraphs(action["description"])
			detail := make(map[string]any, len(action))
			for key, value := range action {
				if key != "name" && key != "description" {
					detail[key] = value
				}
			}
			projectedFields := page.fields(detail, false)
			if name != "" || len(description) > 0 || len(projectedFields) > 0 {
				source := strings.Join(description, "\n\n")
				actions = append(actions, models.CatalogMonsterTurnAction{Name: name, DescriptionHTML: renderCatalogProse(source), Fields: projectedFields})
			}
		}
	}
	return actions
}

func withoutMonsterCombatFields(fields map[string]any) map[string]any {
	copy := make(map[string]any, len(fields))
	for key, value := range fields {
		if key != "armorClass" && key != "hitPoints" && key != "hitDice" && key != "speed" && key != "challengeRating" {
			copy[key] = value
		}
	}
	return copy
}

func catalogMonsterCombat(fields map[string]any, edition string) *models.CatalogMonsterCombat {
	var combat models.CatalogMonsterCombat
	if value, ok := fields["armorClass"]; ok && value != nil {
		switch armor := value.(type) {
		case []any:
			var entries []string
			var htmlEntries []string
			page := catalogPage{edition: edition, kind: "monsters"}
			for _, raw := range armor {
				entry, ok := raw.(map[string]any)
				if !ok || entry["value"] == nil {
					continue
				}
				formatted := fmt.Sprint(entry["value"])
				var details []string
				var htmlDetails []string
				if items, ok := entry["armor"].([]any); ok {
					for _, item := range items {
						if ref, ok := item.(map[string]any); ok && ref["name"] != nil {
							name := fmt.Sprint(ref["name"])
							details = append(details, name)
							htmlDetails = append(htmlDetails, monsterCombatReferenceHTML(page, "equipment", ref, name))
						}
					}
				}
				for _, reference := range []struct{ key, kind string }{{"condition", "conditions"}, {"spell", "spells"}} {
					if ref, ok := entry[reference.key].(map[string]any); ok && ref["name"] != nil {
						name := fmt.Sprint(ref["name"])
						details = append(details, name)
						htmlDetails = append(htmlDetails, monsterCombatReferenceHTML(page, reference.kind, ref, name))
					}
				}
				if notes, ok := entry["description"].([]any); ok {
					for _, note := range notes {
						noteText := fmt.Sprint(note)
						details = append(details, noteText)
						htmlDetails = append(htmlDetails, stdhtml.EscapeString(noteText))
					}
				}
				entryHTML := stdhtml.EscapeString(formatted)
				if len(details) > 0 {
					formatted += " (" + strings.Join(details, "; ") + ")"
					entryHTML += " (" + strings.Join(htmlDetails, "; ") + ")"
				}
				entries = append(entries, formatted)
				htmlEntries = append(htmlEntries, entryHTML)
			}
			combat.ArmorClass = strings.Join(entries, "; ")
			combat.ArmorClassHTML = strings.Join(htmlEntries, "; ")
		default:
			combat.ArmorClass = fmt.Sprint(value)
		}
	}
	if hitPoints, ok := fields["hitPoints"].(map[string]any); ok {
		value := fmt.Sprint(hitPoints["value"])
		if hitPoints["value"] != nil {
			combat.HitPoints = value
			dice := hitPoints["roll"]
			if dice == nil || dice == "" {
				dice = hitPoints["dice"]
			}
			if dice != nil && dice != "" {
				combat.HitPoints += " (" + fmt.Sprint(dice) + ")"
			}
		}
	} else if value := fields["hitPoints"]; value != nil {
		combat.HitPoints = fmt.Sprint(value)
		if dice := fields["hitDice"]; dice != nil {
			combat.HitPoints += " (" + fmt.Sprint(dice) + ")"
		}
	}
	if speed, ok := fields["speed"].(map[string]any); ok {
		var movement []string
		for _, mode := range []struct{ key, label string }{{"walk", "Camminare"}, {"burrow", "Scavare"}, {"climb", "Scalare"}, {"fly", "Volare"}, {"swim", "Nuotare"}} {
			if value := speed[mode.key]; value != nil && value != "" {
				movement = append(movement, mode.label+" "+fmt.Sprint(value))
			}
		}
		if hover, ok := speed["hover"].(bool); ok {
			if hover {
				movement = append(movement, "Fluttuare")
			} else {
				movement = append(movement, "Non fluttua")
			}
		}
		combat.Speed = strings.Join(movement, "; ")
	}
	if value := fields["challengeRating"]; value != nil {
		combat.ChallengeRating = formatChallengeRating(value)
	}
	if combat.ArmorClass == "" && combat.HitPoints == "" && combat.Speed == "" && combat.ChallengeRating == "" {
		return nil
	}
	return &combat
}

func monsterCombatReferenceHTML(page catalogPage, kind string, reference map[string]any, name string) string {
	slug, _ := reference["slug"].(string)
	href := page.referenceURL(kind, slug)
	if href == "" {
		return stdhtml.EscapeString(name)
	}
	return `<a href="` + stdhtml.EscapeString(href) + `">` + stdhtml.EscapeString(name) + `</a>`
}

func formatChallengeRating(value any) string {
	if number, ok := value.(float64); ok {
		switch number {
		case 0.125:
			return "1/8"
		case 0.25:
			return "1/4"
		case 0.5:
			return "1/2"
		default:
			return strconv.FormatFloat(number, 'f', -1, 64)
		}
	}
	return fmt.Sprint(value)
}

func withoutSpellResolutionFields(fields map[string]any) map[string]any {
	copy := make(map[string]any, len(fields))
	for key, value := range fields {
		copy[key] = value
	}
	effects, ok := copy["effects"].(map[string]any)
	if !ok {
		return copy
	}
	effectsCopy := make(map[string]any, len(effects))
	for key, value := range effects {
		if key != "savingThrow" && key != "damage" {
			effectsCopy[key] = value
		}
	}
	if len(effectsCopy) == 0 {
		delete(copy, "effects")
	} else {
		copy["effects"] = effectsCopy
	}
	return copy
}

func withoutRawSpellArea(fields map[string]any) map[string]any {
	copy := make(map[string]any, len(fields))
	for key, value := range fields {
		copy[key] = value
	}
	targeting, ok := copy["targeting"].(map[string]any)
	if !ok {
		return copy
	}
	targetingCopy := make(map[string]any, len(targeting))
	for key, value := range targeting {
		if key != "areaOfEffect" {
			targetingCopy[key] = value
		}
	}
	copy["targeting"] = targetingCopy
	return copy
}

// Move the displayed casting facts out of the generic groups. Work on
// copies to keep the original nested fields intact for both exports.
func (d catalogPage) spellCasting(fields map[string]any) ([]models.CatalogDetailField, map[string]any) {
	remaining := maps.Clone(fields)
	group := func(parent map[string]any, key string) map[string]any {
		child, ok := parent[key].(map[string]any)
		if !ok {
			return nil
		}
		child = maps.Clone(child)
		parent[key] = child
		return child
	}
	var facts []models.CatalogDetailField
	take := func(from map[string]any, key, label string) {
		if from[key] == nil {
			return
		}
		field := d.value(referenceTypes[key], from[key])
		field.Label = catalogFieldLabels[label]
		if field.Value != "" || len(field.Items) > 0 || len(field.Fields) > 0 {
			facts = append(facts, field)
		}
		delete(from, key)
	}
	take(remaining, "level", "level")
	take(remaining, "school", "school")
	take(group(remaining, "targeting"), "range", "range")
	casting := group(remaining, "casting")
	take(casting, "time", "time")
	components := group(casting, "components")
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
	if line != "" {
		facts = append(facts, models.CatalogDetailField{Label: "Componenti", Value: line})
		delete(components, "codes")
		delete(components, "material")
	}
	duration := group(remaining, "duration")
	take(duration, "text", "duration")
	take(duration, "concentration", "concentration")
	take(casting, "ritual", "ritual")
	take(remaining, "classes", "classes")
	return facts, remaining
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

func renderCatalogProse(source string) string {
	if strings.TrimSpace(source) == "" {
		return ""
	}
	root := parser.New().Parse([]byte(source))
	ast.WalkFunc(root, func(node ast.Node, entering bool) ast.WalkStatus {
		link, ok := node.(*ast.Link)
		if !entering || !ok {
			return ast.GoToNext
		}
		destination := string(link.Destination)
		parsed, err := url.Parse(destination)
		if err != nil || parsed.Scheme != "" && parsed.Scheme != "http" && parsed.Scheme != "https" {
			link.Destination = nil
		}
		return ast.GoToNext
	})
	renderer := mdhtml.NewRenderer(mdhtml.RendererOptions{Flags: mdhtml.SkipHTML, RenderNodeHook: accessibleTableCell})
	rendered := string(markdown.Render(root, renderer))
	return rendered
}

func accessibleTableCell(w io.Writer, node ast.Node, entering bool) (ast.WalkStatus, bool) {
	cell, ok := node.(*ast.TableCell)
	if !ok {
		return ast.GoToNext, false
	}
	tag, scope := "td", ""
	if cell.IsHeader {
		tag, scope = "th", ` scope="col"`
	} else if row, ok := cell.GetParent().(*ast.TableRow); ok && len(row.GetChildren()) > 0 && row.GetChildren()[0] == cell {
		tag, scope = "th", ` scope="row"`
	}
	if entering {
		_, _ = io.WriteString(w, "<"+tag+scope)
		if alignment := cell.Align.String(); alignment != "" {
			_, _ = io.WriteString(w, ` align="`+alignment+`"`)
		}
		_, _ = io.WriteString(w, ">")
	} else {
		_, _ = io.WriteString(w, "</"+tag+">\n")
	}
	return ast.GoToNext, true
}

func readableDescriptionParagraphs(value any) []string {
	switch value := value.(type) {
	case string:
		parts := strings.Split(value, "\n\n")
		paragraphs := make([]string, 0, len(parts))
		for _, part := range parts {
			if paragraph := strings.TrimSpace(part); paragraph != "" {
				paragraphs = append(paragraphs, paragraph)
			}
		}
		return paragraphs
	case []any:
		var paragraphs []string
		for _, item := range value {
			paragraphs = append(paragraphs, readableDescriptionParagraphs(item)...)
		}
		return paragraphs
	case map[string]any:
		for _, key := range []string{"text", "description", "desc"} {
			if item, ok := value[key]; ok {
				return readableDescriptionParagraphs(item)
			}
		}
		if encoded, err := json.MarshalIndent(value, "", "  "); err == nil {
			return []string{string(encoded)}
		}
	}
	if value == nil {
		return nil
	}
	return []string{fmt.Sprint(value)}
}

func catalogDetailMarkdown(name, description string, fields map[string]any) string {
	var markdown strings.Builder
	markdown.WriteString("# ")
	markdown.WriteString(name)

	keys := make([]string, 0, len(fields))
	for key := range fields {
		if key == "slug" || key == "name" || key == "description" || key == "descriptionParagraphs" {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value := fields[key]
		formatted, structured := value.(string)
		if !structured {
			if encoded, err := json.MarshalIndent(value, "", "  "); err == nil {
				formatted = string(encoded)
			} else {
				formatted = fmt.Sprint(value)
			}
		}
		markdown.WriteString("\n\n## ")
		markdown.WriteString(detailFieldLabel(key))
		markdown.WriteString("\n\n")
		if structured {
			markdown.WriteString(formatted)
		} else {
			markdown.WriteString("```json\n")
			markdown.WriteString(formatted)
			markdown.WriteString("\n```")
		}
	}
	if description != "" {
		markdown.WriteString("\n\n## Description\n\n")
		markdown.WriteString(description)
	}
	return markdown.String()
}

func detailFieldLabel(field string) string {
	var label strings.Builder
	for index, char := range field {
		if char == '_' || char == '-' {
			label.WriteByte(' ')
			continue
		}
		if index > 0 && char >= 'A' && char <= 'Z' {
			label.WriteByte(' ')
		}
		label.WriteRune(char)
	}
	result := strings.TrimSpace(label.String())
	if result != "" {
		return strings.ToUpper(result[:1]) + result[1:]
	}
	return result
}
