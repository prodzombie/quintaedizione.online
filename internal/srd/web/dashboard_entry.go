package web

import (
	"encoding/base64"
	"encoding/json"
	stdhtml "html"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"
	siteTemplates "github.com/emiliopalmerini/quintaedizione.online/web/templates"
	htmlparser "golang.org/x/net/html"
)

func DashboardEntryHandler(names *DashboardNameIndex, readers map[string]CatalogDetailReader, passages *DashboardPassageIndex, embeddedReaders ...*StoreEmbeddedPassages) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ref := r.URL.Query().Get("ref")
		edition, ok := referenceEdition(ref)
		if !ok || names == nil || passages == nil {
			http.NotFound(w, r)
			return
		}
		known, err := names.Read(r.Context(), edition)
		if err != nil {
			http.Error(w, "catalog names unavailable", http.StatusServiceUnavailable)
			return
		}
		found := false
		for _, item := range known.Items {
			if item.Href == ref {
				found = true
				break
			}
		}
		if !found {
			http.NotFound(w, r)
			return
		}
		resource, routeEdition, slug, classSlug, catalogRef := catalogReference(ref)
		if !catalogRef {
			if len(embeddedReaders) > 0 && embeddedReaders[0] != nil {
				serveEmbeddedDashboardEntry(w, r, ref, edition, names, passages, embeddedReaders[0])
				return
			}
			http.NotFound(w, r)
			return
		}
		if routeEdition != edition {
			http.NotFound(w, r)
			return
		}
		reader := readers[edition]
		if reader == nil {
			http.Error(w, "catalog detail unavailable", http.StatusServiceUnavailable)
			return
		}
		detail, err := reader.GetDetail(r.Context(), resource, slug, classSlug)
		if err != nil || detail.Slug != slug || detail.ResourceType != resource {
			http.NotFound(w, r)
			return
		}
		data := dashboardCatalogEntryData(detail, edition)
		passageName := ""
		if encoded := r.URL.Query().Get("at"); encoded != "" {
			_, sections, err := passages.Sections(r.Context(), edition)
			var selected DashboardPreview
			if err != nil || !restorePassage(&selected, sections, ref, encoded) {
				writePreview(w, http.StatusGone, DashboardPreview{Available: false})
				return
			}
			passageName = selected.Match
			var locator passageLocator
			decoded, decodeErr := base64.RawURLEncoding.DecodeString(encoded)
			if decodeErr != nil || json.Unmarshal(decoded, &locator) != nil {
				writePreview(w, http.StatusGone, DashboardPreview{Available: false})
				return
			}
			for _, section := range sections {
				if section.href == ref && section.id == locator.Section {
					markDashboardPassage(&data, passageName, section)
					break
				}
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := siteTemplates.CatalogDetailFragment(data, passageName).Render(r.Context(), w); err != nil {
			http.Error(w, "catalog entry render failed", http.StatusInternalServerError)
		}
	})
}

func dashboardCatalogEntryData(detail catalog.Detail, edition string) models.CatalogDetailData {
	name := detail.Name
	if name == "" {
		name = detail.Slug
	}
	data := models.CatalogDetailData{
		PageData:     models.PageData{Title: name, Description: name + " — " + catalogResourceLabels[detail.ResourceType]},
		ResourceType: detail.ResourceType, ResourceLabel: catalogResourceLabels[detail.ResourceType], Edition: edition,
		Slug: detail.Slug, Name: name, Complete: detail.Complete,
	}
	if description, ok := detail.Fields["description"]; ok {
		data.DescriptionParagraphs = readableDescriptionParagraphs(description)
	} else if description, ok := detail.Fields["descriptionParagraphs"]; ok {
		data.DescriptionParagraphs = readableDescriptionParagraphs(description)
	}
	for i, paragraph := range data.DescriptionParagraphs {
		data.DescriptionParagraphs[i] = dashboardProse(paragraph)
	}
	data.Description = strings.Join(data.DescriptionParagraphs, "\n\n")
	data.Fields = (catalogPage{edition: edition, kind: detail.ResourceType, slug: detail.Slug}).fields(detail.Fields, true)
	return data
}

func markDashboardPassage(data *models.CatalogDetailData, match string, section passageSection) bool {
	if match == "" {
		return false
	}
	group, _, _ := strings.Cut(section.id, "/")
	if group == "" || group == "definition" || group == "description" {
		for index, paragraph := range data.DescriptionParagraphs {
			if start := strings.Index(paragraph, match); start >= 0 {
				data.PassageParagraph = index
				data.PassageStart = start
				data.PassageEnd = start + len(match)
				data.PassageSelected = true
				return true
			}
		}
	}
	if label := passageSectionFieldLabel(group); label != "" {
		for index := range data.Fields {
			if data.Fields[index].Label == label {
				if markNamedDashboardField(&data.Fields[index], section.heading, match) {
					return true
				}
			}
		}
	}
	if markDashboardFieldPassage(data.Fields, match) {
		return true
	}
	return false
}

func passageSectionFieldLabel(group string) string {
	switch group {
	case "bonus-actions":
		return "Azioni bonus"
	case "actions":
		return "Azioni"
	case "reactions":
		return "Reazioni"
	case "legendary-actions":
		return "Azioni leggendarie"
	case "traits":
		return "Tratti"
	case "features":
		return "Privilegi"
	default:
		return ""
	}
}

func markNamedDashboardField(field *models.CatalogDetailField, heading, match string) bool {
	if field.Value == heading {
		if start := strings.Index(field.Value, match); start >= 0 {
			field.PassageStart = start
			field.PassageEnd = start + len(match)
			field.PassageSelected = true
			return true
		}
		return markDashboardFieldPassage(field.Fields, match) || markDashboardFieldPassage(field.Items, match)
	}
	for index := range field.Items {
		if markNamedDashboardField(&field.Items[index], heading, match) {
			return true
		}
	}
	for index := range field.Fields {
		if markNamedDashboardField(&field.Fields[index], heading, match) {
			return true
		}
	}
	return false
}

func markDashboardFieldPassage(fields []models.CatalogDetailField, match string) bool {
	for index := range fields {
		field := &fields[index]
		if start := strings.Index(field.Value, match); start >= 0 {
			field.PassageStart = start
			field.PassageEnd = start + len(match)
			field.PassageSelected = true
			fields[index] = *field
			return true
		}
		if markDashboardFieldPassage(field.Fields, match) || markDashboardFieldPassage(field.Items, match) {
			return true
		}
	}
	return false
}

func serveEmbeddedDashboardEntry(w http.ResponseWriter, r *http.Request, ref, edition string, names *DashboardNameIndex, passages *DashboardPassageIndex, reader *StoreEmbeddedPassages) {
	collection, slug, ok := embeddedReference(ref)
	if !ok || reader.store == nil {
		http.NotFound(w, r)
		return
	}
	items, _ := reader.store.Query(collection, nil, 0, 0)
	var body, title string
	for _, item := range items {
		source, _ := item["_source_short"].(string)
		itemSlug, _ := item["_id"].(string)
		if source != edition || itemSlug != slug {
			continue
		}
		title, _ = item["title"].(string)
		body, _ = item["content"].(string)
		if body == "" {
			body, _ = item["raw_content"].(string)
		}
		break
	}
	if body == "" {
		http.NotFound(w, r)
		return
	}
	known, err := names.Read(r.Context(), edition)
	if err != nil {
		http.Error(w, "catalog names unavailable", http.StatusServiceUnavailable)
		return
	}
	knownLinks := make(map[string]struct{}, len(known.Items))
	for _, item := range known.Items {
		knownLinks[item.Href] = struct{}{}
	}
	var locator passageLocator
	if encoded := r.URL.Query().Get("at"); encoded != "" {
		_, sections, err := passages.Sections(r.Context(), edition)
		var selected DashboardPreview
		if err != nil || !restorePassage(&selected, sections, ref, encoded) {
			writePreview(w, http.StatusGone, DashboardPreview{Available: false})
			return
		}
		decoded, decodeErr := base64.RawURLEncoding.DecodeString(encoded)
		if decodeErr != nil || json.Unmarshal(decoded, &locator) != nil {
			writePreview(w, http.StatusGone, DashboardPreview{Available: false})
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<article class="embedded-entry"><h2>` + stdhtml.EscapeString(title) + "</h2>"))
	_, _ = w.Write([]byte(sanitizeEmbeddedEntry(body, slug, locator, knownLinks)))
	_, _ = w.Write([]byte("</article>"))
}

func embeddedReference(ref string) (collection, slug string, ok bool) {
	parsed, err := url.Parse(ref)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", "", false
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) != 4 || parts[0] != "srd" {
		return "", "", false
	}
	collection, edition, slug := parts[1], parts[2], parts[3]
	if edition != "5e" && edition != "5.5e" || embeddedHref(collection, edition, slug) != ref {
		return "", "", false
	}
	return collection, slug, true
}

func sanitizeEmbeddedEntry(body, slug string, selection passageLocator, knownLinks map[string]struct{}) string {
	root, err := htmlparser.Parse(strings.NewReader(body))
	if err != nil {
		return ""
	}
	type span struct{ start, end int }
	var marks map[*htmlparser.Node]span
	if selection.Section != "" && !selection.Heading {
		marks = make(map[*htmlparser.Node]span)
		readEmbeddedSections(root, "", "", slug, func(node *htmlparser.Node, section string, offset int, value string) {
			if section != selection.Section {
				return
			}
			start, end := max(selection.Start-offset, 0), min(selection.End-offset, len(value))
			if start < end {
				leading := strings.Index(node.Data, value)
				marks[node] = span{leading + start, leading + end}
			}
		})
	}
	var out strings.Builder
	anchored := false
	var visit func(*htmlparser.Node)
	sectionNumber := 0
	visit = func(node *htmlparser.Node) {
		if node.Type == htmlparser.TextNode {
			mark, matched := marks[node]
			if !matched {
				out.WriteString(stdhtml.EscapeString(node.Data))
				return
			}
			out.WriteString(stdhtml.EscapeString(node.Data[:mark.start]))
			if anchored {
				out.WriteString("<mark>")
			} else {
				out.WriteString("<mark data-passage>")
				anchored = true
			}
			out.WriteString(stdhtml.EscapeString(node.Data[mark.start:mark.end]))
			out.WriteString("</mark>")
			out.WriteString(stdhtml.EscapeString(node.Data[mark.end:]))
			return
		}
		if node.Type != htmlparser.ElementNode {
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				visit(child)
			}
			return
		}
		if node.Data == "script" || node.Data == "style" || node.Data == "iframe" || node.Data == "object" {
			return
		}
		if !safeEmbeddedTag(node.Data) {
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				visit(child)
			}
			return
		}
		id := ""
		if isEmbeddedHeading(node.Data) {
			sectionNumber++
			id = slug + "-section-" + strconv.Itoa(sectionNumber)
			for _, attribute := range node.Attr {
				if attribute.Key == "id" && attribute.Val != "" {
					id = attribute.Val
					break
				}
			}
		}
		out.WriteByte('<')
		out.WriteString(node.Data)
		if selection.Heading && id != "" && id == selection.Section && !anchored {
			anchored = true
			out.WriteString(" data-passage")
		}
		if node.Data == "a" {
			for _, attribute := range node.Attr {
				if attribute.Key != "href" {
					continue
				}
				if _, ok := knownLinks[attribute.Val]; ok {
					out.WriteString(" href=\"")
					out.WriteString(stdhtml.EscapeString(attribute.Val))
					out.WriteByte('"')
				}
			}
		}
		out.WriteByte('>')
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
		if node.Data != "br" && node.Data != "hr" {
			out.WriteString("</")
			out.WriteString(node.Data)
			out.WriteByte('>')
		}
	}
	visit(root)
	return out.String()
}

func safeEmbeddedTag(tag string) bool {
	switch tag {
	case "article", "section", "div", "p", "h1", "h2", "h3", "h4", "h5", "h6", "strong", "b", "em", "i", "u", "s", "ul", "ol", "li", "blockquote", "table", "thead", "tbody", "tfoot", "tr", "th", "td", "br", "a", "dl", "dt", "dd", "span", "code", "pre", "sup", "sub", "hr":
		return true
	default:
		return false
	}
}

func isEmbeddedHeading(tag string) bool {
	return tag == "h1" || tag == "h2" || tag == "h3" || tag == "h4" || tag == "h5" || tag == "h6"
}

func catalogReference(ref string) (resource, edition, slug, classSlug string, ok bool) {
	parsed, err := url.Parse(ref)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.Fragment != "" || parsed.RawQuery != "" && !strings.HasPrefix(parsed.RawQuery, "class_slug=") {
		return "", "", "", "", false
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) != 4 || parts[0] != "catalog" {
		return "", "", "", "", false
	}
	resource, edition, slug = parts[1], parts[2], parts[3]
	if catalogResourceLabels[resource] == "" || slug == "" || edition != "5e" && edition != "5.5e" {
		return "", "", "", "", false
	}
	if parsed.RawQuery != "" {
		classSlug = parsed.Query().Get("class_slug")
		if resource != "subclasses" || classSlug == "" || len(parsed.Query()) != 1 {
			return "", "", "", "", false
		}
	}
	return resource, edition, slug, classSlug, true
}
