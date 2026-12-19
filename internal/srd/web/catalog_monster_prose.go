package web

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"
	"github.com/gomarkdown/markdown/ast"
)

// Match whole rolls, including an optional printed average. Keep the original
// spacing and wording even when the API gives a compact roll such as 1d6+2.
const diceExpression = `\d+d\d+(?:\s*[+−-]\s*\d+)?`

var monsterToken = regexp.MustCompile(`(?i)\b(?:fallimento|successo|colpito):` +
	`|\bCD \d+\b|[+−-]\d+\b` +
	`|\b\d+\s*\(` + diceExpression + `\)|\b` + diceExpression + `\b` +
	`|\b(\d+) dann[oi]\b` +
	`|\bCD del tiro salvezza sull['’]incantesimo (\d+)\b` +
	`|\pL+`)

var printedAttack = regexp.MustCompile(`(?i)\btiro per colpire[^:.]*:\s*[+−-]\d+|[+−-]\d+ al tiro per colpire\b`)

var damagePlurals = map[string]string{
	"contundente": "contundenti", "perforante": "perforanti", "tagliente": "taglienti",
	"necrotico": "necrotici", "psichico": "psichici", "radioso": "radiosi",
}

type monsterTerms struct {
	rolls         map[string]bool
	links         map[string]string
	names         map[string]string
	printedDC     bool
	printedDamage int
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

func (terms monsterTerms) save(page catalogPage, dc map[string]any) models.CatalogDetailField {
	save := terms.ability(page, dc["dcType"])
	if value := dc["dcValue"]; value != nil {
		save.Prefix = fmt.Sprint("CD ", value)
		terms.rolls[rollKey(save.Prefix)] = false
	}
	return save
}

func (terms monsterTerms) damage(field models.CatalogDetailField) {
	terms.rolls[rollKey(field.Prefix)] = false
	name := strings.ToLower(field.Value)
	terms.links["danni "+name] = field.Href
	if plural := damagePlurals[name]; plural != "" {
		terms.links["danni "+plural] = field.Href
	}
}

// Older stat blocks put saves on individual damage rolls or on alternative
// attacks. Keep their conditions in the sentence instead of summing the dice.
func (terms monsterTerms) effects(page catalogPage, raw any) []string {
	var keys []string
	switch value := raw.(type) {
	case []any:
		for _, item := range value {
			keys = append(keys, terms.effects(page, item)...)
		}
	case map[string]any:
		if dc, ok := value["dc"].(map[string]any); ok {
			save := terms.save(page, dc)
			keys = append(keys, rollKey(save.Prefix))
		}
		if dice, _ := value["damageDice"].(string); dice != "" {
			field := page.value("damage-types", value["damageType"])
			field.Prefix = dice
			terms.damage(field)
			keys = append(keys, rollKey(dice))
		}
		for _, key := range []string{"damage", "from", "options"} {
			keys = append(keys, terms.effects(page, value[key])...)
		}
	}
	return keys
}

// Multiattacks refer to the regular actions. Their order is also the order of
// the jump targets in turnDetails. Never guess which of two names is meant.
func (terms monsterTerms) linkActions(items []any, current string) {
	for i, raw := range items {
		action, _ := raw.(map[string]any)
		name, _ := action["name"].(string)
		if name == "" {
			// Incomplete entries may be skipped when building the list.
			return
		}
		if name == current {
			continue
		}
		name = strings.ToLower(name)
		if _, exists := terms.names[name]; exists {
			terms.names[name] = ""
		} else {
			terms.names[name] = fmt.Sprintf("#azione-%d", i)
		}
	}
}

func (page catalogPage) monsterRule(entry *models.CatalogMonsterTurnAction, source string, detail map[string]any, terms monsterTerms) {
	if casting, ok := detail["spellcasting"].(map[string]any); ok {
		source = page.monsterSpells(entry, source, casting, terms)
		delete(detail, "spellcasting")
	}
	var bonus string
	if value := detail["attackBonus"]; value != nil {
		bonus = signedBonus(value)
		terms.rolls[bonus] = false
		delete(detail, "attackBonus")
	}
	dc, _ := detail["dc"].(map[string]any)
	damage, _ := detail["damage"].([]any)
	if len(damage) == 1 && dc == nil {
		if single, ok := damage[0].(map[string]any); ok {
			if condition, ok := single["dc"].(map[string]any); ok {
				dc = condition
				damage = []any{withoutFields(single, "dc")}
			}
		}
	}
	var save models.CatalogDetailField
	if dc != nil {
		save = terms.save(page, dc)
		// Some rules start with the failure effect. Only synthesize a lead-in
		// from a known ability and a numeric DC, never from free-form Markdown.
		if strings.HasPrefix(source, "Fallimento:") {
			ref, _ := dc["dcType"].(map[string]any)
			slug, _ := ref["slug"].(string)
			value, _ := strconv.Atoi(fmt.Sprint(dc["dcValue"]))
			if ability := catalogAbilityNames[slug]; ability != "" && value > 0 {
				source = fmt.Sprintf("Tiro salvezza su %s: CD %d. %s", ability, value, source)
			}
		}
	}
	var dice []models.CatalogDetailField
	for _, raw := range damage {
		if field, ok := page.damageRoll(raw); ok {
			dice = append(dice, field)
			terms.damage(field)
		}
	}
	alternatives := make(map[string][]string)
	for _, key := range []string{"options", "attacks", "damage"} {
		if detail[key] != nil && (key != "damage" || len(dice) != len(damage)) {
			alternatives[key] = terms.effects(page, detail[key])
		}
	}
	entry.DescriptionHTML = renderCatalogProseWith(source, terms.decorate)
	for key, rolls := range alternatives {
		if len(rolls) > 0 && !slices.ContainsFunc(rolls, func(roll string) bool { return !terms.rolls[roll] }) {
			delete(detail, key)
		}
	}

	// Supplement missing rolls only. In a few entries the numeric fields
	// disagree with the printed rule, which remains the source for display.
	var missing []models.CatalogDetailField
	if bonus != "" && !terms.rolls[bonus] && !printedAttack.MatchString(source) && (bonus != "0" || source == "") {
		missing = append(missing, models.CatalogDetailField{Label: "Per colpire", Value: bonus})
	}
	if save.Value != "" || save.Prefix != "" {
		delete(detail, "dc")
		seen := terms.rolls[rollKey(save.Prefix)] || (save.Prefix == "" || terms.printedDC) && strings.Contains(source, save.Value)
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
			if terms.printedDamage < len(dice) && !terms.rolls[rollKey(field.Prefix)] {
				remaining = append(remaining, field)
			}
		}
		if len(remaining) > 0 {
			missing = append(missing, models.CatalogDetailField{Label: "Danni", Items: remaining})
		}
	}
	entry.Rolls = append(entry.Rolls, missing...)
}

// Prefer the longest complete name, e.g. "scudo di fuoco" before "scudo".
func (terms monsterTerms) namedLink(text string) (int, string) {
	var length int
	var href string
	for name, link := range terms.names {
		if len(name) <= length || len(name) > len(text) || !strings.EqualFold(text[:len(name)], name) {
			continue
		}
		next, _ := utf8.DecodeRuneInString(text[len(name):])
		if !unicode.IsLetter(next) && !unicode.IsDigit(next) {
			length, href = len(name), link
		}
	}
	return length, href
}

// Decorate only Markdown text. The same renderer still escapes all content,
// sanitizes links and leaves existing links, code and image labels alone.
func (terms *monsterTerms) decorate(parent ast.Node) {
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
			if start < last {
				continue
			}
			if span[2] >= 0 { // Fixed damage, e.g. "1 danno perforante".
				end = span[3]
			}
			word := source[start:end]
			key := rollKey(word)
			switch {
			case strings.HasPrefix(word, "CD "):
				terms.printedDC = true
			case strings.HasPrefix(source[end:], " dann") && (span[2] >= 0 || strings.HasSuffix(word, ")")):
				terms.printedDamage++
			}
			if span[4] >= 0 { // Only the number in a long spell save DC.
				start = span[4]
				key = "CD" + source[start:end]
			}
			_, roll := terms.rolls[key]
			if roll {
				terms.rolls[key] = true
			}
			name := strings.ToLower(word)
			if strings.HasSuffix(source[:start], "danni da ") || strings.HasSuffix(source[:start], "danni ") ||
				strings.HasSuffix(source[:start], "danno ") || strings.HasSuffix(source[:start], "o da ") {
				name = "danni " + name
			}
			var wrapper ast.Node
			if size, href := terms.namedLink(source[start:]); href != "" {
				end = start + size
				wrapper = &ast.Link{Destination: []byte(href)}
			} else if href := terms.links[name]; href != "" {
				wrapper = &ast.Link{Destination: []byte(href)}
			} else if _, bold := parent.(*ast.Strong); !bold && (roll || strings.HasSuffix(word, ":")) {
				wrapper = &ast.Strong{}
			} else {
				continue
			}
			if start > last {
				children = append(children, &ast.Text{Leaf: ast.Leaf{Parent: parent, Literal: text.Literal[last:start]}})
			}
			if start > 0 && source[start-1] == ' ' && (word == "Fallimento:" || word == "Colpito:") {
				children = append(children, &ast.Hardbreak{Leaf: ast.Leaf{Parent: parent}})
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
