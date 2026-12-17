package web

import (
	"context"
	"fmt"
	"strings"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/domain/collections"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/datastore"
	"golang.org/x/net/html"
)

type EmbeddedPassageSection struct {
	Href    string
	Heading string
	ID      string
	Text    string
	Links   []DashboardPreviewLink
}

type EmbeddedPassageReader interface {
	ListDashboardPassages(context.Context, string) ([]EmbeddedPassageSection, string, error)
}

type StoreEmbeddedPassages struct {
	store *datastore.Store
}

func NewStoreEmbeddedPassages(store *datastore.Store) *StoreEmbeddedPassages {
	return &StoreEmbeddedPassages{store: store}
}

func (reader *StoreEmbeddedPassages) ListDashboardPassages(_ context.Context, edition string) ([]EmbeddedPassageSection, string, error) {
	if reader == nil || reader.store == nil {
		return nil, "", fmt.Errorf("embedded passage store unavailable")
	}
	var result []EmbeddedPassageSection
	collectionNames := collections.GetAllCollections()
	for _, collection := range collectionNames {
		items, _ := reader.store.Query(collection.String(), nil, 0, 0)
		for _, item := range items {
			source, _ := item["_source_short"].(string)
			if source != edition {
				continue
			}
			slug, _ := item["_id"].(string)
			title, _ := item["title"].(string)
			body, _ := item["content"].(string)
			if body == "" {
				body, _ = item["raw_content"].(string)
			}
			href := embeddedHref(collection.String(), edition, slug)
			if href == "" || body == "" {
				continue
			}
			result = append(result, embeddedHTMLSections(href, title, slug, body)...)
		}
	}
	return result, "embedded-" + edition, nil
}

func embeddedHTMLSections(href, title, slug, body string) []EmbeddedPassageSection {
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return nil
	}
	return readEmbeddedSections(doc, href, title, slug, nil)
}

// Use the same byte positions when indexing visible text and highlighting a
// saved range. Inline markup may split the selected phrase across text nodes.
func readEmbeddedSections(doc *html.Node, href, title, slug string, visitText func(*html.Node, string, int, string)) []EmbeddedPassageSection {
	var sections []EmbeddedPassageSection
	currentHeading := title
	currentID := "content"
	var current strings.Builder
	space := false
	var currentLinks []DashboardPreviewLink
	sectionNumber := 0
	flush := func() {
		text := strings.TrimSpace(current.String())
		if text != "" {
			sections = append(sections, EmbeddedPassageSection{Href: href, Heading: currentHeading, ID: currentID, Text: text, Links: append([]DashboardPreviewLink(nil), currentLinks...)})
		}
		current.Reset()
		space = false
		currentLinks = nil
	}
	var textOf func(*html.Node) string
	textOf = func(node *html.Node) string {
		var builder strings.Builder
		var visit func(*html.Node)
		visit = func(n *html.Node) {
			if n.Type == html.TextNode {
				builder.WriteString(n.Data)
			}
			for child := n.FirstChild; child != nil; child = child.NextSibling {
				visit(child)
			}
		}
		visit(node)
		return strings.TrimSpace(builder.String())
	}
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode {
			switch node.Data {
			case "h1", "h2", "h3", "h4", "h5", "h6":
				flush()
				currentHeading = textOf(node)
				currentID = ""
				for _, attr := range node.Attr {
					if attr.Key == "id" {
						currentID = attr.Val
						break
					}
				}
				sectionNumber++
				if currentID == "" {
					currentID = fmt.Sprintf("%s-section-%d", slug, sectionNumber)
				}
				return
			case "a":
				href := ""
				for _, attr := range node.Attr {
					if attr.Key == "href" {
						href = attr.Val
						break
					}
				}
				if href != "" {
					currentLinks = append(currentLinks, DashboardPreviewLink{Href: href, Name: textOf(node)})
				}
			case "p", "li", "br", "tr", "blockquote", "th", "td":
				space = true
			}
		}
		if node.Type == html.TextNode {
			value := strings.TrimSpace(node.Data)
			if value == "" {
				space = space || node.Data != ""
				return
			}
			// A tag is not a word boundary. Inline markup often touches
			// punctuation or follows an apostrophe in the Italian text.
			if current.Len() > 0 && (space || !strings.HasPrefix(node.Data, value)) {
				current.WriteByte(' ')
			}
			if visitText != nil {
				visitText(node, currentID, current.Len(), value)
			}
			current.WriteString(value)
			space = !strings.HasSuffix(node.Data, value)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
		if node.Type == html.ElementNode && (node.Data == "p" || node.Data == "li" || node.Data == "br" || node.Data == "tr" || node.Data == "blockquote") {
			space = true
		}
	}
	walk(doc)
	flush()
	return sections
}
