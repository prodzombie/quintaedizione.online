package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"sort"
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
			catalogDetailError(w, err)
			return
		}
		data := catalogDetailPageData(detail, edition)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := siteTemplates.CatalogDetailPage(data).Render(r.Context(), w); err != nil {
			http.Error(w, "catalog detail render failed", http.StatusInternalServerError)
		}
	})
}

func catalogDetailError(w http.ResponseWriter, err error) {
	if status.Code(err) == codes.NotFound {
		http.Error(w, "catalog entry not found", http.StatusNotFound)
		return
	}
	http.Error(w, "catalog detail unavailable", http.StatusServiceUnavailable)
}

func catalogDetailPageData(detail catalog.Detail, edition string) models.CatalogDetailData {
	name := detail.Name
	if name == "" {
		name = detail.Slug
	}
	data := models.CatalogDetailData{
		PageData:      models.PageData{Title: name, Description: name + " — " + catalogResourceLabel(detail.ResourceType, detail.Slug)},
		ResourceType:  detail.ResourceType,
		ResourceLabel: catalogResourceLabel(detail.ResourceType, detail.Slug),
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
	page := catalogPage{edition: edition, kind: detail.ResourceType, slug: detail.Slug}
	displayFields := detail.Fields
	if detail.ResourceType == "equipment" || detail.ResourceType == "poisons" {
		data.ItemSummary = catalogItemSummary(detail.Fields, detail.ResourceType)
		if data.ItemSummary != nil {
			displayFields = withoutFields(detail.Fields, "cost")
			if detail.ResourceType == "poisons" {
				delete(displayFields, "costUnit")
			}
		}
	}
	if detail.ResourceType == "monsters" {
		displayFields = maps.Clone(detail.Fields)
		data.Monster = page.monster(displayFields)
	}
	if detail.ResourceType == "classes" {
		data.ClassProgression = catalogClassProgression(detail.Fields, edition, detail.Slug)
		if data.ClassProgression != nil {
			if hitDie := detail.Fields["hitDie"]; hitDie != nil {
				data.ClassHitDie = "d" + fmt.Sprint(hitDie)
			}
			displayFields = withoutFields(detail.Fields, "hitDie")
			progression, _ := detail.Fields["progression"].(map[string]any)
			displayFields["progression"] = withoutFields(progression, "events", "features")
		}
	}
	if detail.ResourceType == "races" || detail.ResourceType == "species" {
		data.AncestrySummary, displayFields = catalogAncestrySummary(detail.ResourceType, displayFields, edition)
	}
	if detail.ResourceType == "subclasses" {
		data.SubclassProgression = catalogSubclassProgression(detail.Fields, edition)
		if data.SubclassProgression != nil {
			displayFields = withoutFields(detail.Fields, "class", "features", "progression")
		}
	}
	if detail.ResourceType == "spells" {
		data.SpellResolution = catalogSpellResolution(detail.Fields)
		data.SpellArea = catalogSpellArea(detail.Fields)
		displayFields = page.spellCasting(&data, displayFields)
		page.spellEffects(&data, displayFields)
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
	remaining := withoutFields(fields, "speed", "traits")
	var size, sizeDescription any
	if kind == "races" {
		characteristics, _ := fields["characteristics"].(map[string]any)
		size = characteristics["size"]
		sizeDescription = characteristics["sizeDescription"]
		if characteristics != nil {
			remaining["characteristics"] = withoutFields(characteristics, "size", "sizeDescription")
		}
	} else {
		size = remaining["size"]
		delete(remaining, "size")
	}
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
	if speed := fields["speed"]; speed != nil {
		field := page.value("", speed)
		field.Label = "Velocità"
		summary = append(summary, field)
	}
	if traits := fields["traits"]; traits != nil {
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

func withoutFields(fields map[string]any, keys ...string) map[string]any {
	remaining := maps.Clone(fields)
	for _, key := range keys {
		delete(remaining, key)
	}
	return remaining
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
		} else if path, ok := strings.CutPrefix(destination, "/api/"); ok {
			// References in SRD prose use the same path as the source JSON.
			year, rest, _ := strings.Cut(path, "/")
			kind, slug, _ := strings.Cut(rest, "/")
			edition := map[string]string{"2014": "5e", "2024": "5.5e"}[year]
			if edition != "" && !strings.ContainsAny(slug, "/?#") {
				link.Destination = []byte(catalogHref(edition, kind, slug, ""))
			} else {
				link.Destination = nil
			}
		}
		return ast.GoToNext
	})
	renderer := mdhtml.NewRenderer(mdhtml.RendererOptions{Flags: mdhtml.SkipHTML, RenderNodeHook: accessibleTable})
	return string(markdown.Render(root, renderer))
}

func accessibleTable(w io.Writer, node ast.Node, entering bool) (ast.WalkStatus, bool) {
	if _, ok := node.(*ast.Table); ok {
		if entering {
			_, _ = io.WriteString(w, `<div class="catalog-table-scroll" tabindex="0" role="region" aria-label="Tabella"><table>`)
		} else {
			_, _ = io.WriteString(w, "</table></div>\n")
		}
		return ast.GoToNext, true
	}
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
