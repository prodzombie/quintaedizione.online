package web

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Match the visible article, not the Markdown source or the hidden exports.
// A phrase can span several links or emphasized words. Mark each text node
// independently so that navigation and formatting survive the selection.
func highlightPassage(article string, section passageSection, locator passageLocator, match string) string {
	nodes, err := html.ParseFragment(strings.NewReader(article), &html.Node{Type: html.ElementNode, DataAtom: atom.Div, Data: "div"})
	if err != nil || len(nodes) != 1 || nodes[0].DataAtom != atom.Article {
		return article
	}
	type run struct {
		node  *html.Node
		start int
	}
	var text strings.Builder
	var runs []run
	var read func(*html.Node)
	read = func(node *html.Node) {
		switch node.DataAtom {
		case atom.Pre, atom.Button:
			return
		case atom.P, atom.Div, atom.Dt, atom.Dd, atom.Li, atom.Br, atom.Td, atom.Th,
			atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Section:
			text.WriteByte(' ')
		}
		if node.Type == html.TextNode {
			runs = append(runs, run{node, text.Len()})
			text.WriteString(node.Data)
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			read(child)
		}
	}
	root := nodes[0]
	read(root)
	visible := foldPassageText(text.String())
	needle := foldPassageText(match).text
	if needle == "" {
		return article
	}
	// The same words can occur in an action, a bonus action and a reaction.
	// Locate the original section before looking for a single occurrence.
	start := -1
	if base := strings.Index(visible.text, section.folded); base >= 0 {
		if locator.Heading {
			start = strings.LastIndex(visible.text[:base], needle)
		} else if offset := strings.Index(section.folded, needle); offset >= 0 {
			start = base + offset
		}
	}
	if start < 0 {
		start = strings.Index(visible.text, needle)
	}
	if start < 0 {
		return article
	}
	first, last := int(visible.toOriginal[start]), int(visible.toOriginal[start+len(needle)])
	anchored := false
	for _, part := range runs {
		n := part.node
		from, to := max(first-part.start, 0), min(last-part.start, len(n.Data))
		if from >= to || strings.TrimSpace(n.Data[from:to]) == "" {
			continue
		}
		parent := n.Parent
		if !anchored {
			parent.Attr = append(parent.Attr, html.Attribute{Key: "data-passage"})
			anchored = true
		}
		if from > 0 {
			parent.InsertBefore(&html.Node{Type: html.TextNode, Data: n.Data[:from]}, n)
		}
		mark := &html.Node{Type: html.ElementNode, DataAtom: atom.Mark, Data: "mark"}
		mark.AppendChild(&html.Node{Type: html.TextNode, Data: n.Data[from:to]})
		parent.InsertBefore(mark, n)
		n.Data = n.Data[to:]
	}
	var out strings.Builder
	if err := html.Render(&out, root); err != nil {
		return article
	}
	return out.String()
}
