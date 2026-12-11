package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"
	siteTemplates "github.com/emiliopalmerini/quintaedizione.online/web/templates"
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
	if detail.Monster != nil {
		var resourceFields map[string]any
		if err := json.Unmarshal(detail.Monster.RawJSON, &resourceFields); err == nil {
			detail.Fields = resourceFields
		}
	}
	name := detail.Name
	if name == "" {
		name = detail.Slug
	}
	data := models.CatalogDetailData{
		PageData:     models.PageData{Title: name, Description: name + " — catalog detail"},
		ResourceType: detail.ResourceType,
		Edition:      edition,
		Slug:         detail.Slug,
		Name:         name,
		Complete:     detail.Complete,
	}
	if description, ok := detail.Fields["description"]; ok {
		data.DescriptionParagraphs = readableDescriptionParagraphs(description)
	} else if description, ok := detail.Fields["descriptionParagraphs"]; ok {
		data.DescriptionParagraphs = readableDescriptionParagraphs(description)
	}
	data.Description = strings.Join(data.DescriptionParagraphs, "\n\n")
	keys := make([]string, 0, len(detail.Fields))
	for key := range detail.Fields {
		if key == "slug" || key == "name" || key == "description" || key == "descriptionParagraphs" {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value := detail.Fields[key]
		var formatted string
		if _, ok := value.(string); ok {
			formatted = fmt.Sprint(value)
		} else if encoded, err := json.MarshalIndent(value, "", "  "); err == nil {
			formatted = string(encoded)
		} else {
			formatted = fmt.Sprint(value)
		}
		data.Fields = append(data.Fields, models.CatalogDetailField{Label: detailFieldLabel(key), Value: formatted})
	}
	if detail.Complete {
		data.Markdown = catalogDetailMarkdown(data.Name, data.Description, detail.Fields)
		if detail.Monster != nil && len(detail.Monster.RawJSON) > 0 {
			var encodedResource any
			if err := json.Unmarshal(detail.Monster.RawJSON, &encodedResource); err == nil {
				if encoded, err := json.MarshalIndent(encodedResource, "", "  "); err == nil {
					data.JSON = string(encoded)
				}
			}
		} else if encoded, err := json.MarshalIndent(detail.Fields, "", "  "); err == nil {
			data.JSON = string(encoded)
		}
	}
	return data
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
