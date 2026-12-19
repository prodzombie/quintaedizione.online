package web

import (
	"fmt"
	"maps"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"
)

var catalogAbilityNames = map[string]string{"str": "Forza", "dex": "Destrezza", "con": "Costituzione", "int": "Intelligenza", "wis": "Saggezza", "cha": "Carisma"}

var catalogResourceLabels = map[string]string{
	"ability-scores": "Caratteristica", "alignments": "Allineamento",
	"backgrounds": "Background", "classes": "Classe", "subclasses": "Sottoclasse",
	"conditions": "Condizione", "damage-types": "Tipo di danno",
	"equipment": "Equipaggiamento", "equipment-categories": "Categoria di equipaggiamento",
	"feats": "Talento", "languages": "Linguaggio", "magic-items": "Oggetto magico",
	"monsters": "Mostro", "poisons": "Veleno", "proficiencies": "Competenza",
	"races": "Razza", "rules": "Regola", "skills": "Abilità", "species": "Specie",
	"spells": "Incantesimo",
}

func catalogResourceLabel(kind, slug string) string {
	if kind == "rules" && strings.HasPrefix(slug, "glossary-") {
		return "Glossario"
	}
	return catalogResourceLabels[kind]
}

var catalogFieldLabels = map[string]string{
	"level": "Livello", "school": "Scuola", "casting": "Lancio", "time": "Tempo di lancio",
	"ritual": "Rituale", "components": "Componenti", "codes": "Sigle", "material": "Materiale",
	"targeting": "Bersaglio", "range": "Gittata", "areaOfEffect": "Area di effetto", "measurement": "Misura",
	"duration": "Durata", "text": "Testo", "concentration": "Concentrazione", "effects": "Effetti",
	"higherLevel": "Ai livelli superiori", "attackType": "Tipo di attacco",
	"savingThrow": "Tiro salvezza", "damage": "Danni", "damageType": "Tipo di danno",
	"damageAtSlotLevel": "Danni per livello dello slot", "damageAtCharacterLevel": "Danni per livello del personaggio",
	"healAtSlotLevel": "Guarigione per livello dello slot", "dc": "CD", "dcType": "Caratteristica",
	"dcValue": "Valore", "dcSuccess": "In caso di successo", "successType": "Esito",
	"description": "Descrizione", "desc": "Descrizione", "summary": "Sintesi", "note": "Nota", "notes": "Note",
	"size": "Taglia", "type": "Tipo", "subtype": "Sottotipo", "alignment": "Allineamento",
	"challengeRating": "Grado di sfida", "xp": "Punti esperienza", "xpInLair": "PE nella tana",
	"armorClass": "Classe armatura", "hitPoints": "Punti ferita", "dice": "Dadi", "roll": "Tiro",
	"speed": "Velocità", "walk": "Camminare", "swim": "Nuotare", "climb": "Scalare",
	"fly": "Volare", "burrow": "Scavare", "hover": "Fluttuare", "value": "Valore",
	"damageImmunities": "Immunità ai danni", "damageResistances": "Resistenze ai danni",
	"damageVulnerabilities": "Vulnerabilità ai danni", "conditionImmunities": "Immunità alle condizioni",
	"specialAbilities": "Capacità speciali", "actions": "Azioni", "legendaryActions": "Azioni leggendarie",
	"bonusActions": "Azioni bonus", "reactions": "Reazioni", "actionName": "Azione",
	"attackBonus": "Bonus al tiro per colpire", "attacks": "Attacchi", "damageDice": "Dadi di danno",
	"abilityScores": "Caratteristiche", "abilityScore": "Caratteristica", "strength": "Forza",
	"dexterity": "Destrezza", "constitution": "Costituzione", "intelligence": "Intelligenza",
	"wisdom": "Saggezza", "charisma": "Carisma", "senses": "Sensi", "darkvision": "Scurovisione",
	"blindsight": "Vista cieca", "tremorsense": "Percezione tellurica", "truesight": "Vista pura",
	"passivePerception": "Percezione passiva", "forms": "Forme", "usage": "Utilizzo", "times": "Utilizzi",
	"hitDie": "Dado vita", "primaryAbility": "Caratteristica primaria", "spellcasting": "Incantesimi",
	"cantripsKnown": "Trucchetti conosciuti", "spellsKnown": "Incantesimi conosciuti", "preparedSpells": "Incantesimi preparati",
	"spellcastingAbility": "Caratteristica da incantatore", "spell": "Incantesimo", "spells": "Incantesimi",
	"classes": "Classi", "class": "Classe", "subclasses": "Sottoclassi", "subclassReferences": "Sottoclassi disponibili",
	"levels": "Livelli", "progression": "Progressione", "events": "Eventi", "features": "Privilegi",
	"feature": "Privilegio", "grants": "Benefici", "grantedBy": "Concessa da", "granted": "Benefici",
	"savingThrows": "Tiri salvezza", "skillProficiencies": "Competenze nelle abilità", "featureIds": "Privilegi",
	"proficiencies": "Competenze", "proficiency": "Competenza", "proficiencyBonus": "Bonus di competenza",
	"startingProficiencies": "Competenze iniziali", "proficiencyChoices": "Competenze a scelta",
	"subject": "Ambito", "kind": "Categoria", "reference": "Riferimento", "ability": "Caratteristica",
	"skills": "Abilità", "languages": "Linguaggi", "languageOptions": "Linguaggi a scelta",
	"fullName": "Nome completo", "abbreviation": "Abbreviazione", "script": "Alfabeto",
	"typicalSpeakers": "Parlanti tipici", "isRare": "Raro", "characteristics": "Caratteristiche",
	"age": "Età", "sizeDescription": "Descrizione della taglia", "abilityBonuses": "Bonus alle caratteristiche",
	"fixed": "Fissa", "races": "Razze", "subraces": "Sottorazze", "traits": "Tratti", "subspecies": "Sottospecie",
	"benefits": "Benefici", "feat": "Talento", "repeatable": "Ripetibile", "prerequisites": "Prerequisiti",
	"minimumScore": "Punteggio minimo", "minimumLevel": "Livello minimo", "required": "Requisiti",
	"personalityTraits": "Tratti caratteriali", "ideals": "Ideali", "bonds": "Legami", "flaws": "Difetti",
	"equipment": "Equipaggiamento", "equipmentCategory": "Categoria di equipaggiamento",
	"equipmentCategories": "Categorie di equipaggiamento", "startingEquipment": "Equipaggiamento iniziale",
	"cost": "Costo", "costUnit": "Unità di costo", "money": "Denaro", "unit": "Unità", "quantity": "Quantità", "weight": "Peso",
	"gear": "Equipaggiamento", "gearCategory": "Categoria", "weapon": "Arma", "armor": "Armatura",
	"tool": "Strumento", "vehicle": "Veicolo", "properties": "Proprietà", "special": "Speciale",
	"item": "Elemento", "items": "Elementi", "contents": "Contenuto", "capacity": "Capacità",
	"rarity": "Rarità", "variants": "Varianti", "attunement": "Sintonia", "limitedTo": "Limiti",
	"image": "Immagine", "choice": "Scelta", "choices": "Scelte", "choose": "Da scegliere",
	"options": "Opzioni", "from": "Tra", "count": "Numero", "of": "Di", "source": "Origine",
	"navigation": "Regole collegate", "parent": "Regola principale", "children": "Sottosezioni",
	"abilityScoreOptions": "Caratteristiche a scelta", "actionOptions": "Azioni a scelta",
	"alignments": "Allineamenti", "ammunition": "Munizioni", "amount": "Quantità",
	"armorCategory": "Categoria di armatura", "backgrounds": "Background", "base": "Base", "bonus": "Bonus",
	"categoryRange": "Categoria e gittata", "classLevel": "Livello di classe",
	"componentsRequired": "Componenti richieste", "condition": "Condizione", "container": "Contenitore",
	"craft": "Fabbricazione", "damageBonus": "Bonus ai danni", "detail": "Dettagli",
	"dexBonus": "Bonus di Destrezza", "doffTime": "Tempo per togliere", "donTime": "Tempo per indossare",
	"eligibility": "Requisiti", "eligibleIds": "Opzioni disponibili", "entries": "Voci",
	"featureNamed": "Privilegio richiesto", "flavor": "Specializzazione", "info": "Informazioni",
	"isVariant": "Variante", "long": "Lunga", "mastery": "Maestria", "maxBonus": "Bonus massimo",
	"maximumUses": "Utilizzi massimi", "minValue": "Valore minimo", "modifier": "Modificatore",
	"multiattackType": "Tipo di multiattacco", "normal": "Normale", "optionSetType": "Tipo di insieme",
	"ofKind": "Tipo di riferimento", "optionType": "Tipo di opzione", "pool": "Gruppo di opzioni", "prerequisiteOptions": "Prerequisiti a scelta",
	"race": "Razza", "racialTraits": "Tratti razziali", "recovery": "Recupero", "resource": "Risorsa",
	"resourceListUrl": "Elenco delle risorse", "rest": "Riposo", "restTypes": "Tipi di riposo",
	"restriction": "Restrizione", "scales": "Progressione per livello", "slots": "Slot", "species": "Specie",
	"startingOptions": "Opzioni iniziali", "stealthDisadvantage": "Svantaggio a Furtività",
	"storage": "Capienza", "strMinimum": "Forza minima", "string": "Testo", "subclassFlavor": "Specializzazione",
	"subclassLevels": "Livelli di sottoclasse", "subclassSlug": "Identificativo della sottoclasse",
	"throwRange": "Gittata di lancio", "timesInLair": "Utilizzi nella tana", "toolCategory": "Categoria di strumento",
	"trait": "Tratto", "twoHandedDamage": "Danni a due mani", "unlimited": "Illimitato", "utilize": "Utilizzo",
	"vehicleCategory": "Categoria di veicolo", "weaponCategory": "Categoria di arma", "weaponRange": "Gittata dell’arma",
}

var catalogSizeLabels = map[string]string{
	"Tiny": "Minuscola", "Small": "Piccola", "Medium": "Media", "Large": "Grande",
	"Huge": "Enorme", "Gargantuan": "Mastodontica",
}

var classRequirementLabels = map[string]string{"level": "Livello", "feature": "Privilegio"}

var successfulSaveLabels = map[string]string{
	"none": "Nessun effetto se il tiro salvezza riesce",
	"half": "Danni dimezzati se il tiro salvezza riesce",
}

var catalogEnumLabels = map[string]map[string]map[string]string{
	"spells": {
		"attackType": {"melee": "In mischia", "ranged": "A distanza"},
		"dcSuccess":  {"none": "Nessun effetto", "half": "Metà dei danni", "other": "Vedi il testo dell’incantesimo"},
	},
	"proficiencies": {"type": {
		"Armor": "Armature", "Artisan's Tools": "Strumenti da artigiano", "Gaming Sets": "Set da gioco",
		"Musical Instruments": "Strumenti musicali", "Other": "Altro", "Saving Throws": "Tiri salvezza",
		"Skills": "Abilità", "Tools": "Strumenti", "Vehicles": "Veicoli", "Weapons": "Armi",
	}},
	"languages": {"type": {"Exotic": "Esotico"}},
	"feats": {"type": {
		"ability-scores": "Punteggi di caratteristica", "epic-boon": "Dono epico",
		"fighting-style": "Stile di combattimento", "general": "Generale", "origin": "di origine",
	}},
	"equipment": {"successType": successfulSaveLabels, "unit": {"ft/round": "piedi per round", "mph": "miglia all’ora"}},
	"monsters": {
		"successType": successfulSaveLabels,
		"type": {
			"aberration": "Aberrazione", "beast": "Bestia", "celestial": "Celestiale", "construct": "Costrutto",
			"dragon": "Drago", "elemental": "Elementale", "fey": "Fatato", "fiend": "Immondo", "giant": "Gigante",
			"humanoid": "Umanoide", "monstrosity": "Mostruosità", "ooze": "Melma", "plant": "Vegetale",
			"swarm of tiny beasts": "Sciame di bestie Minuscole", "swarm of tiny undead": "Sciame di non morti Minuscoli",
			"swarm of Tiny beasts": "Sciame di bestie Minuscole", "undead": "Non morto",
			"at will": "A volontà", "per day": "Al giorno", "recharge on roll": "Ricarica con tiro di dado",
			"recharge after rest": "Ricarica dopo un riposo", "damage": "Danni",
		},
		"size": catalogSizeLabels,
	},
	"races":       {"size": catalogSizeLabels},
	"species":     {"size": catalogSizeLabels, "type": {"Humanoid": "Umanoide"}},
	"backgrounds": {"unit": {"gp": "mo"}},
	"classes":     {"type": classRequirementLabels, "unit": {"gp": "mo"}},
	"subclasses":  {"type": classRequirementLabels},
	"poisons":     {"type": {"contact": "Contatto", "ingested": "Ingestione", "inhaled": "Inalazione", "injury": "Ferimento"}},
}

func translateCatalogEnum(kind, field, value string) string {
	if translated := catalogEnumLabels[kind][field][value]; translated != "" {
		return translated
	}
	return value
}

// A reference without a resource type gets its destination from the owning field.
// Some related data (e.g. magic schools) has no detail RPC.
var referenceTypes = map[string]string{
	"abilityScore": "ability-scores", "abilityScores": "ability-scores",
	"ability": "ability-scores", "savingThrows": "ability-scores",
	"dcType": "ability-scores", "spellcastingAbility": "ability-scores",
	"skills": "skills", "alignments": "alignments", "feat": "feats",
	"classes": "classes", "class": "classes", "backgrounds": "backgrounds",
	"subclasses": "subclasses", "subclassReferences": "subclasses",
	"condition": "conditions", "conditionImmunities": "conditions",
	"damageType": "damage-types", "spell": "spells", "spells": "spells",
	"armor": "equipment", "equipment": "equipment", "equipmentCategory": "equipment-categories",
	"ammunition": "equipment", "storage": "equipment", "craft": "equipment",
	"equipmentCategories": "equipment-categories", "forms": "monsters",
	"proficiency": "proficiencies", "proficiencies": "proficiencies",
	"startingProficiencies": "proficiencies", "children": "rules", "parent": "rules",
}

type catalogPage struct {
	edition, kind, slug string
	spellHrefs          func() map[string]string
}

// take projects a group in reading order. Anything left over is still
// rendered by fields, including new API fields the layout does not know.
func (d catalogPage) take(remaining map[string]any, keys ...string) []models.CatalogDetailField {
	var group []models.CatalogDetailField
	for _, key := range keys {
		if value := remaining[key]; value != nil {
			group = append(group, d.fields(map[string]any{key: value}, false)...)
			delete(remaining, key)
		}
	}
	return group
}

func copyGroup(parent map[string]any, key string) map[string]any {
	child, ok := parent[key].(map[string]any)
	if !ok {
		return nil
	}
	copy := maps.Clone(child)
	parent[key] = copy
	return copy
}

func (d catalogPage) damageRoll(raw any) (models.CatalogDetailField, bool) {
	damage, _ := raw.(map[string]any)
	dice, _ := damage["damageDice"].(string)
	if len(damage) != 2 || dice == "" || damage["damageType"] == nil {
		return models.CatalogDetailField{}, false
	}
	field := d.value("damage-types", damage["damageType"])
	field.Prefix = dice
	return field, true
}

func catalogHref(edition, kind, slug, classSlug string) string {
	if kind == "subclasses" {
		if classSlug == "" {
			return ""
		}
		return (catalogPage{edition: edition, kind: "classes", slug: classSlug}).referenceURL(kind, slug)
	}
	return (catalogPage{edition: edition}).referenceURL(kind, slug)
}

func (d catalogPage) referenceURL(kind, slug string) string {
	if catalogResourceLabels[kind] == "" || slug == "" || slug == "." || slug == ".." {
		return ""
	}
	path := "/catalog/" + kind + "/" + url.PathEscape(d.edition) + "/" + url.PathEscape(slug)
	if kind == "subclasses" {
		if d.kind != "classes" {
			return ""
		}
		path += "?class_slug=" + url.QueryEscape(d.slug)
	}
	return path
}

func (d catalogPage) fields(values map[string]any, root bool) []models.CatalogDetailField {
	keys := make([]string, 0, len(values))
	for key := range values {
		if key == "slug" || key == "name" || root && (key == "description" || key == "descriptionParagraphs" || key == "image") {
			continue
		}
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if d.kind == "proficiencies" && (keys[i] == "subject" || keys[j] == "subject") {
			return keys[i] == "subject"
		}
		if d.kind == "equipment-categories" && (keys[i] == "equipment" || keys[j] == "equipment") {
			return keys[i] == "equipment"
		}
		if d.kind == "backgrounds" || d.kind == "feats" {
			priority := map[string]int{"prerequisites": 0, "eligibility": 0, "benefits": 1, "choices": 2, "choice": 2, "startingEquipment": 3, "equipment": 4, "repeatable": 5, "notes": 6}
			a, aok := priority[keys[i]]
			b, bok := priority[keys[j]]
			if aok != bok {
				return aok
			}
			if aok && a != b {
				return a < b
			}
		}
		if (keys[i] == "required" || keys[i] == "options") && (keys[j] == "required" || keys[j] == "options") {
			return keys[i] == "required"
		}
		if d.kind == "languages" && (keys[i] == "type" || keys[j] == "type") {
			return keys[i] == "type"
		}
		// Slot and character levels run from 1 to 20.
		a, errA := strconv.Atoi(keys[i])
		b, errB := strconv.Atoi(keys[j])
		if errA == nil && errB == nil {
			return a < b
		}
		return keys[i] < keys[j]
	})
	fields := make([]models.CatalogDetailField, 0, len(keys))
	for _, key := range keys {
		if d.kind == "monsters" && key == "multiattackType" &&
			(values[key] == "actions" && values["actions"] != nil || values[key] == "action_options" && values["actionOptions"] != nil) {
			continue
		}
		if key == "optionType" && (values[key] == "breath" || values[key] == "damage" || values[key] == "ideal") {
			continue
		}
		if values[key] == nil {
			continue
		}
		var field models.CatalogDetailField
		if d.kind == "magic-items" && key == "attunement" {
			attunement, _ := values[key].(map[string]any)
			if required, ok := attunement["required"].(bool); ok && required {
				field.Value = "Richiede sintonia"
			} else {
				field.Value = "Non richiede sintonia"
			}
			if restriction, ok := attunement["restriction"].(string); ok && restriction != "" {
				field.Value += ": " + restriction
			}
		} else {
			field = d.value(referenceTypes[key], values[key])
		}
		if value, ok := values[key].(string); ok {
			field.Value = translateCatalogEnum(d.kind, key, value)
		}
		if d.kind == "monsters" && key == "value" && values["proficiency"] != nil && field.Value != "0" && !strings.HasPrefix(field.Value, "-") {
			field.Value = "+" + field.Value
		}
		if strings.TrimSpace(field.Value) == "" && len(field.Fields) == 0 && len(field.Items) == 0 {
			continue
		}
		field.Label = catalogFieldLabels[key]
		if field.Label == "" {
			field.Label = detailFieldLabel(key)
		}
		fields = append(fields, field)
	}
	return fields
}

func (d catalogPage) value(kind string, value any) models.CatalogDetailField {
	var field models.CatalogDetailField
	switch v := value.(type) {
	case map[string]any:
		item, _ := v["equipment"].(map[string]any)
		if d.kind == "equipment" && item == nil {
			item, _ = v["item"].(map[string]any)
		}
		if item != nil && len(v) == 2 && v["quantity"] != nil {
			field = d.value("equipment", item)
			field.Value = fmt.Sprint(v["quantity"]) + " × " + field.Value
			return field
		}
		if name, ok := v["actionName"].(string); ok && d.kind == "monsters" && name != "" && v["count"] != nil {
			attack, _ := v["type"].(string)
			label := map[string]string{"melee": "in mischia", "ranged": "a distanza", "special": "speciale", "ability": "capacità", "magic": "magia"}[attack]
			if label != "" {
				field.Value = fmt.Sprint(v["count"]) + " × " + name + " (" + label + ")"
				extra := withoutFields(v, "actionName", "count", "type", "optionType")
				field.Fields = d.fields(extra, false)
				return field
			}
		}
		optionType, _ := v["optionType"].(string)
		switch optionType {
		case "reference":
			if item, ok := v["item"].(map[string]any); ok {
				return d.value(kind, item)
			}
		case "string", "size":
			if text, ok := v[optionType].(string); ok {
				field.Value = translateCatalogEnum(d.kind, optionType, text)
				return field
			}
		case "choice":
			if choice, ok := v["choice"].(map[string]any); ok {
				return d.value("", choice)
			}
		case "counted_reference":
			ref, _ := v["of"].(map[string]any)
			name, _ := ref["name"].(string)
			if name == "" {
				name, _ = ref["slug"].(string)
			}
			if note, _ := ref["note"].(string); note != "" {
				name += " (" + note + ")"
			}
			if count := v["count"]; count != nil {
				field.Value = fmt.Sprint(count) + " × " + name
			} else {
				field.Value = name
			}
			if slug, _ := ref["slug"].(string); slug != "" {
				target := "equipment"
				if v["ofKind"] == "equipment-categories" {
					target = "equipment-categories"
				}
				field.Href = d.referenceURL(target, slug)
			}
			return field
		case "money":
			if count := v["count"]; count != nil {
				field.Value = fmt.Sprint(count) + " " + translateCatalogEnum(d.kind, "unit", fmt.Sprint(v["unit"]))
			}
			return field
		case "multiple":
			if items, ok := v["items"].([]any); ok {
				for _, item := range items {
					field.Items = append(field.Items, d.value("", item))
				}
			}
			return field
		case "ability_bonus":
			if ability, ok := v["abilityScore"].(map[string]any); ok && v["bonus"] != nil {
				field = d.value("ability-scores", ability)
				field.Value += " " + signedBonus(v["bonus"])
				return field
			}
		case "score_prerequisite":
			ability, _ := v["abilityScore"].(map[string]any)
			name, _ := ability["name"].(string)
			slug, _ := ability["slug"].(string)
			if label := catalogAbilityNames[slug]; label != "" {
				name = label
			}
			if minimum := v["minimumScore"]; minimum != nil {
				field.Value = name + " " + fmt.Sprint(minimum) + "+"
			}
			return field
		}
		if choose, hasCount := v["choose"]; hasCount {
			from := v["from"]
			options, ok := from.([]any)
			if source, sourceOK := from.(map[string]any); sourceOK {
				if v["type"] == "languages" && source["optionSetType"] == "resource_list" {
					field.Value = "Scegli " + fmt.Sprint(choose) + " lingue"
					if fmt.Sprint(choose) == "1" {
						field.Value = "Scegli 1 lingua"
					}
					return field
				}
				if category, ok := source["equipmentCategory"].(map[string]any); ok && source["optionSetType"] == "equipment_category" {
					field = d.value("equipment-categories", category)
					field.Value = "Scegli " + fmt.Sprint(choose) + " dalla categoria " + field.Value
					return field
				}
				options, ok = source["options"].([]any)
			}
			if ok {
				field.Value = "Scegli " + fmt.Sprint(choose)
				if description, ok := v["description"].(string); ok && description != "" {
					field.Value += ": " + description
				}
				for _, option := range options {
					field.Items = append(field.Items, d.value("", option))
				}
				return field
			}
		}
		if ref, ok := v["reference"].(map[string]any); ok {
			target, _ := v["kind"].(string)
			return d.value(target, ref)
		}
		slug, _ := v["slug"].(string)
		field.Href = d.referenceURL(kind, slug)
		field.Value, _ = v["name"].(string)
		if field.Value == "" {
			field.Value = slug
		}
		field.Fields = d.fields(v, false)
	case []any:
		for _, item := range v {
			field.Items = append(field.Items, d.value(kind, item))
		}
	case bool:
		field.Value = "No"
		if v {
			field.Value = "Sì"
		}
	case string:
		field.Value = v
	default:
		field.Value = fmt.Sprint(v)
	}
	return field
}
