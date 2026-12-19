package web

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"
	"github.com/gomarkdown/markdown/ast"
)

// Match whole rolls, including an optional printed average. Keep the original
// spacing and wording even when the API gives a compact roll such as 1d6+2.
const diceExpression = `\d+d\d+(?:\s*[+−-]\s*\d+)?`

var monsterToken = regexp.MustCompile(`(?i)\b(?:fallimento|successo|colpito):|\bCD \d+\b|\b\d+\s*\(` + diceExpression + `\)|\b` + diceExpression + `\b|[+−-]\d+\b|\b(\d+) dann[oi]\b|\pL+`)

var damagePlurals = map[string]string{
	"contundente": "contundenti", "perforante": "perforanti", "tagliente": "taglienti",
	"necrotico": "necrotici", "psichico": "psichici", "radioso": "radiosi",
}

type monsterTerms struct {
	rolls map[string]bool
	links map[string]string
}

func rollKey(text string) string {
	if text == "+0" {
		return "0"
	}
	if _, dice, ok := strings.Cut(text, "("); ok {
		text = strings.TrimSuffix(dice, ")")
	}
	return strings.ReplaceAll(strings.ReplaceAll(text, " ", ""), "−", "-")
}

func (terms monsterTerms) ability(page catalogPage, raw any) models.CatalogDetailField {
	ref, _ := raw.(map[string]any)
	slug, _ := ref["slug"].(string)
	field := page.value("ability-scores", ref)
	if name := catalogAbilityNames[slug]; name != "" {
		field.Value = name
		terms.links[strings.ToLower(name)] = field.Href
	}
	return field
}

func (page catalogPage) monsterRule(source string, detail map[string]any) (string, []models.CatalogDetailField) {
	terms := monsterTerms{rolls: make(map[string]bool), links: make(map[string]string)}
	var bonus string
	if value := detail["attackBonus"]; value != nil {
		bonus = signedBonus(value)
		terms.rolls[bonus] = false
		delete(detail, "attackBonus")
	}
	dc, _ := detail["dc"].(map[string]any)
	var save models.CatalogDetailField
	if dc != nil {
		save = terms.ability(page, dc["dcType"])
		if value := dc["dcValue"]; value != nil {
			save.Prefix = fmt.Sprint("CD ", value)
			terms.rolls[rollKey(save.Prefix)] = false
		}
	}
	damage, _ := detail["damage"].([]any)
	var dice []models.CatalogDetailField
	for _, raw := range damage {
		if field, ok := page.damageRoll(raw); ok {
			dice = append(dice, field)
			terms.rolls[rollKey(field.Prefix)] = false
			name := strings.ToLower(field.Value)
			terms.links["danni "+name] = field.Href
			if plural := damagePlurals[name]; plural != "" {
				terms.links["danni "+plural] = field.Href
			}
		}
	}
	html := renderCatalogProseWith(source, terms.decorate)

	// Some entries give a rule without its rolls, or only structured data.
	var missing []models.CatalogDetailField
	if bonus != "" && !terms.rolls[bonus] {
		missing = append(missing, models.CatalogDetailField{Label: "Per colpire", Value: bonus})
	}
	if save.Value != "" || save.Prefix != "" {
		delete(detail, "dc")
		seen := terms.rolls[rollKey(save.Prefix)]
		if save.Prefix == "" {
			seen = strings.Contains(source, save.Value)
		}
		if !seen {
			save.Label = "Tiro salvezza"
			missing = append(missing, save)
			if outcome := successfulSaveLabels[fmt.Sprint(dc["successType"])]; outcome != "" {
				missing = append(missing, models.CatalogDetailField{Label: "Successo", Value: outcome})
			}
		}
	}
	if len(dice) == len(damage) {
		delete(detail, "damage")
		var remaining []models.CatalogDetailField
		for _, field := range dice {
			if !terms.rolls[rollKey(field.Prefix)] {
				remaining = append(remaining, field)
			}
		}
		if len(remaining) > 0 {
			missing = append(missing, models.CatalogDetailField{Label: "Danni", Items: remaining})
		}
	}
	return html, missing
}

// Decorate only Markdown text. The same renderer still escapes all content,
// sanitizes links and leaves existing links, code and image labels alone.
func (terms monsterTerms) decorate(parent ast.Node) {
	switch parent.(type) {
	case *ast.Link, *ast.Image:
		return
	}
	var children []ast.Node
	for _, child := range parent.GetChildren() {
		text, ok := child.(*ast.Text)
		if !ok {
			terms.decorate(child)
			children = append(children, child)
			continue
		}
		source := string(text.Literal)
		last := 0
		for _, span := range monsterToken.FindAllStringSubmatchIndex(source, -1) {
			start, end := span[0], span[1]
			if span[2] >= 0 { // Fixed damage, e.g. "1 danno perforante".
				end = span[3]
			}
			word := source[start:end]
			key := rollKey(word)
			_, roll := terms.rolls[key]
			if roll {
				terms.rolls[key] = true
			}
			name := strings.ToLower(word)
			if strings.HasSuffix(source[:start], "danni da ") || strings.HasSuffix(source[:start], "danni ") || strings.HasSuffix(source[:start], "danno ") {
				name = "danni " + name
			}
			var wrapper ast.Node
			if href := terms.links[name]; href != "" {
				wrapper = &ast.Link{Destination: []byte(href)}
			} else if _, bold := parent.(*ast.Strong); !bold && (roll || strings.HasSuffix(word, ":")) {
				wrapper = &ast.Strong{}
			} else {
				continue
			}
			if start > last {
				children = append(children, &ast.Text{Leaf: ast.Leaf{Parent: parent, Literal: text.Literal[last:start]}})
			}
			wrapper.SetParent(parent)
			ast.AppendChild(wrapper, &ast.Text{Leaf: ast.Leaf{Literal: text.Literal[start:end]}})
			children = append(children, wrapper)
			last = end
		}
		if last < len(source) {
			text.Literal = text.Literal[last:]
			children = append(children, text)
		}
	}
	if len(children) > 0 {
		parent.SetChildren(children)
	}
}
