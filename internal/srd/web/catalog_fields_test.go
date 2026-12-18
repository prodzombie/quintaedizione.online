package web

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

func TestItalianLabelsCoverCatalogDetailFields(t *testing.T) {
	seen := map[protoreflect.FullName]bool{}
	missing := map[string]bool{}
	var visit func(protoreflect.MessageDescriptor)
	visit = func(message protoreflect.MessageDescriptor) {
		if message == nil || seen[message.FullName()] {
			return
		}
		seen[message.FullName()] = true
		fields := message.Fields()
		for i := 0; i < fields.Len(); i++ {
			field := fields.Get(i)
			key := field.JSONName()
			if key != "slug" && key != "name" && catalogFieldLabels[key] == "" {
				missing[key] = true
			}
			if field.IsMap() {
				field = field.MapValue()
			}
			visit(field.Message())
		}
	}

	// Each Get response wraps one catalog entry. Walk the published schema
	// so less common fields are checked even when an SRD fixture omits them.
	entries := 0
	protoregistry.GlobalTypes.RangeMessages(func(mt protoreflect.MessageType) bool {
		msg := mt.Descriptor()
		name := string(msg.Name())
		if strings.HasPrefix(name, "Get") && strings.HasSuffix(name, "Response") && msg.Fields().Len() == 1 {
			field := msg.Fields().Get(0).Message()
			if field != nil && field.Fields().ByName("slug") != nil && field.Fields().ByName("name") != nil {
				visit(field)
				entries++
			}
		}
		return true
	})
	if entries != len(catalogResourceLabels) {
		t.Errorf("checked %d details, want %d", entries, len(catalogResourceLabels))
	}
	keys := slices.Sorted(maps.Keys(missing))
	if len(keys) > 0 {
		t.Errorf("missing Italian labels for %s", strings.Join(keys, ", "))
	}
}

func TestCatalogDetailsTranslateTypedEnumerations(t *testing.T) {
	cases := []struct {
		kind, field, raw, want string
	}{
		{"proficiencies", "type", "Armor", "Armature"},
		{"proficiencies", "type", "Artisan's Tools", "Strumenti da artigiano"},
		{"proficiencies", "type", "Gaming Sets", "Set da gioco"},
		{"proficiencies", "type", "Musical Instruments", "Strumenti musicali"},
		{"proficiencies", "type", "Other", "Altro"},
		{"proficiencies", "type", "Saving Throws", "Tiri salvezza"},
		{"proficiencies", "type", "Skills", "Abilità"},
		{"proficiencies", "type", "Tools", "Strumenti"},
		{"proficiencies", "type", "Vehicles", "Veicoli"},
		{"proficiencies", "type", "Weapons", "Armi"},
		{"languages", "type", "Exotic", "Esotico"},
		{"languages", "type", "Standard", "Standard"},
		{"feats", "type", "origin", "di origine"},
		{"feats", "type", "general", "Generale"},
		{"feats", "type", "fighting-style", "Stile di combattimento"},
		{"feats", "type", "epic-boon", "Dono epico"},
		{"feats", "type", "ability-scores", "Punteggi di caratteristica"},
		{"monsters", "type", "aberration", "Aberrazione"},
		{"monsters", "type", "beast", "Bestia"},
		{"monsters", "type", "celestial", "Celestiale"},
		{"monsters", "type", "construct", "Costrutto"},
		{"monsters", "type", "dragon", "Drago"},
		{"monsters", "type", "elemental", "Elementale"},
		{"monsters", "type", "fey", "Fatato"},
		{"monsters", "type", "fiend", "Immondo"},
		{"monsters", "type", "giant", "Gigante"},
		{"monsters", "type", "humanoid", "Umanoide"},
		{"monsters", "type", "monstrosity", "Mostruosità"},
		{"monsters", "type", "ooze", "Melma"},
		{"monsters", "type", "plant", "Vegetale"},
		{"monsters", "type", "swarm of tiny beasts", "Sciame di bestie Minuscole"},
		{"monsters", "type", "swarm of tiny undead", "Sciame di non morti Minuscoli"},
		{"monsters", "type", "undead", "Non morto"},
		{"monsters", "size", "Tiny", "Minuscola"},
		{"monsters", "size", "Small", "Piccola"},
		{"monsters", "size", "Medium", "Media"},
		{"monsters", "size", "Large", "Grande"},
		{"monsters", "size", "Huge", "Enorme"},
		{"monsters", "size", "Gargantuan", "Mastodontica"},
		{"races", "size", "Medium", "Media"},
		{"species", "size", "Medium", "Media"},
	}
	for _, tc := range cases {
		t.Run(tc.kind+"/"+tc.field+"/"+tc.raw, func(t *testing.T) {
			page := catalogPage{kind: tc.kind}
			input := map[string]any{tc.field: tc.raw}
			fields := page.fields(input, false)
			got := ""
			for _, field := range fields {
				if field.Label == catalogFieldLabels[tc.field] {
					got = field.Value
					break
				}
			}
			if got != tc.want {
				t.Errorf("display value for %s=%q is %q, want %q", tc.field, tc.raw, got, tc.want)
			}
			if input[tc.field] != tc.raw {
				t.Errorf("translation changed source value to %#v", input[tc.field])
			}
		})
	}
	unknown := catalogPage{kind: "monsters"}.fields(map[string]any{"type": "psionic"}, false)
	if len(unknown) != 1 || unknown[0].Value != "psionic" {
		t.Errorf("unknown monster type = %#v, want preserved source value", unknown)
	}
}

func TestMonsterMultiattackShowsOnlyTheActualChoices(t *testing.T) {
	page := catalogPage{kind: "monsters"}
	for key, tag := range map[string]string{"actions": "actions", "actionOptions": "action_options"} {
		fields := page.fields(map[string]any{
			"multiattackType": tag,
			key:               []any{map[string]any{"actionName": "Pugnale", "count": "2", "type": "ranged"}},
		}, false)
		if len(fields) != 1 || fields[0].Label != catalogFieldLabels[key] || len(fields[0].Items) != 1 {
			t.Errorf("%s exposes metadata alongside the actions: %+v", tag, fields)
		}
	}
}

func TestCountedMonsterAttacks(t *testing.T) {
	page := catalogPage{kind: "monsters"}
	for attack, label := range map[string]string{
		"ranged": "a distanza", "melee": "in mischia", "special": "speciale", "ability": "capacità", "magic": "magia",
	} {
		source := map[string]any{"actionName": "Artiglio", "count": "2", "type": attack}
		if attack == "melee" {
			source["optionType"] = "action"
			source["description"] = []any{"Se è in forma di oni"}
		}
		field := page.value("", source)
		if field.Value != "2 × Artiglio ("+label+")" {
			t.Errorf("wrong attack summary: %q", field.Value)
		}
		if attack == "melee" {
			if len(field.Fields) != 1 || len(field.Fields[0].Items) != 1 || field.Fields[0].Items[0].Value != "Se è in forma di oni" {
				t.Errorf("expected only the condition as additional text: %+v", field)
			}
		} else if len(field.Fields) != 0 {
			t.Errorf("unexpected metadata: %+v", field.Fields)
		}
		if source["actionName"] != "Artiglio" {
			t.Fatal("mutated source data")
		}
	}
}

func TestAbilityBonusChoiceHasAnAbilityLink(t *testing.T) {
	page := catalogPage{kind: "races", edition: "5e"}
	option := map[string]any{"optionType": "ability_bonus", "abilityScore": map[string]any{"name": "DES", "slug": "dex"}, "bonus": 1}
	got := page.value("", option)
	if got.Value != "DES +1" || got.Href != "/catalog/ability-scores/5e/dex" || len(got.Fields) != 0 {
		t.Errorf("wrong bonus choice: %+v", got)
	}
}

func TestBackgroundLanguageChoiceIsReadable(t *testing.T) {
	page := catalogPage{kind: "backgrounds", edition: "5e"}
	option := map[string]any{"choose": 2, "type": "languages", "from": map[string]any{"optionSetType": "resource_list", "resourceListUrl": "/api/2014/languages"}}
	got := page.value("", option)
	if got.Value != "Scegli 2 lingue" || len(got.Fields) != 0 {
		t.Errorf("wrong language choice: %+v", got)
	}
	option["choose"] = 1
	if single := page.value("", option); single.Value != "Scegli 1 lingua" {
		t.Errorf("wrong language choice for one: %+v", single)
	}
}

func TestBackgroundEquipmentCategoryChoiceHasOneLink(t *testing.T) {
	page := catalogPage{kind: "backgrounds", edition: "5.5e"}
	choice := map[string]any{"choose": 1, "type": "equipment", "from": map[string]any{"optionSetType": "equipment_category", "equipmentCategory": map[string]any{"name": "Giochi", "slug": "gaming-sets"}}}
	for _, option := range []any{choice, map[string]any{"optionType": "choice", "choice": choice}} {
		got := page.value("", option)
		if got.Value != "Scegli 1 dalla categoria Giochi" || got.Href != "/catalog/equipment-categories/5.5e/gaming-sets" || len(got.Fields) != 0 {
			t.Errorf("wrong category choice: %+v", got)
		}
	}
}

func TestBackgroundReferenceKindDeterminesTheDestination(t *testing.T) {
	page := catalogPage{kind: "backgrounds", edition: "5.5e"}
	for _, tc := range []struct{ kind, slug, name, collection string }{
		{"equipment-categories", "holy-symbols", "Simboli sacri", "equipment-categories"},
		{"equipment", "spear", "Lancia", "equipment"},
		{"", "spear", "Lancia", "equipment"},
	} {
		source := map[string]any{"count": 1, "optionType": "counted_reference", "of": map[string]any{"name": tc.name, "slug": tc.slug}}
		if tc.kind != "" {
			source["ofKind"] = tc.kind
		}
		got := page.value("", source)
		if got.Value != "1 × "+tc.name || got.Href != "/catalog/"+tc.collection+"/5.5e/"+tc.slug || len(got.Fields) != 0 {
			t.Errorf("wrong link for %s: %+v", tc.name, got)
		}
	}
}

func TestRemainingDetailTypesUseItalianGameTerms(t *testing.T) {
	for _, tc := range []struct{ kind, code, display string }{
		{"monsters", "per day", "Al giorno"}, {"monsters", "at will", "A volontà"},
		{"monsters", "recharge on roll", "Ricarica con tiro di dado"}, {"monsters", "recharge after rest", "Ricarica dopo un riposo"},
		{"monsters", "damage", "Danni"}, {"monsters", "swarm of Tiny beasts", "Sciame di bestie Minuscole"},
		{"species", "Humanoid", "Umanoide"},
		{"classes", "level", "Livello"}, {"classes", "feature", "Privilegio"},
		{"subclasses", "level", "Livello"}, {"subclasses", "feature", "Privilegio"},
		{"poisons", "ingested", "Ingestione"}, {"poisons", "inhaled", "Inalazione"},
		{"poisons", "injury", "Ferimento"}, {"poisons", "contact", "Contatto"},
	} {
		fields := catalogPage{kind: tc.kind}.fields(map[string]any{"type": tc.code}, false)
		if len(fields) != 1 || fields[0].Value != tc.display {
			t.Errorf("wrong term for %s %s: %+v", tc.kind, tc.code, fields)
		}
	}
}

func TestSavingThrowOutcomesExplainWhatSuccessMeans(t *testing.T) {
	for _, kind := range []string{"monsters", "equipment"} {
		for code, want := range map[string]string{"none": "Nessun effetto se il tiro salvezza riesce", "half": "Danni dimezzati se il tiro salvezza riesce"} {
			got := catalogPage{kind: kind}.fields(map[string]any{"successType": code}, false)
			if len(got) != 1 || got[0].Value != want {
				t.Errorf("wrong save outcome for %s: %+v", kind, got)
			}
		}
	}
}

func TestSimpleCharacterOptionsLeadWithTheActualValue(t *testing.T) {
	for _, tc := range []struct {
		kind, code, key string
		source          any
		display         string
	}{
		{"backgrounds", "string", "string", "Difendo il mio tempio.", "Difendo il mio tempio."},
		{"species", "size", "size", "Piccola", "Piccola"},
		{"races", "reference", "item", map[string]any{"slug": "dwarvish", "name": "Nanico"}, "Nanico"},
	} {
		field := catalogPage{kind: tc.kind}.value("", map[string]any{"optionType": tc.code, tc.key: tc.source})
		if field.Value != tc.display || len(field.Fields) > 0 {
			t.Errorf("wrong option value: %+v", field)
		}
	}
}

func TestRuleChoicesRetainContentWithoutTheOptionTag(t *testing.T) {
	for _, tc := range []struct {
		kind, code, key string
		source          any
	}{
		{"monsters", "breath", "description", []any{"Soffio di fuoco"}},
		{"monsters", "damage", "damageDice", "1d6"},
		{"backgrounds", "ideal", "description", "Tradizione."},
	} {
		source := map[string]any{"optionType": tc.code, tc.key: tc.source}
		field := catalogPage{kind: tc.kind}.value("", source)
		if len(field.Fields) != 1 || field.Fields[0].Label != catalogFieldLabels[tc.key] || source["optionType"] != tc.code {
			t.Errorf("exposed option tag or lost content for %s: %+v", tc.code, field)
		}
	}
}

func TestEquipmentUnitsKeepTheirOriginalMagnitude(t *testing.T) {
	for _, tc := range []struct{ kind, code, display string }{
		{"equipment", "ft/round", "piedi per round"},
		{"equipment", "mph", "miglia all’ora"},
		{"backgrounds", "gp", "mo"},
	} {
		fields := catalogPage{kind: tc.kind}.fields(map[string]any{"unit": tc.code}, false)
		if len(fields) != 1 || fields[0].Value != tc.display {
			t.Errorf("wrong Italian unit for %s: %+v", tc.kind, fields)
		}
	}
	money := catalogPage{kind: "classes"}.value("", map[string]any{"optionType": "money", "unit": "gp", "count": 7})
	if money.Value != "7 mo" {
		t.Errorf("wrong Italian unit for class money: %+v", money)
	}
}

func TestSpellEffectsUseItalianAttackAndSaveTerms(t *testing.T) {
	page := catalogPage{kind: "spells"}
	for _, tc := range []struct{ key, code, want string }{
		{"attackType", "melee", "In mischia"}, {"attackType", "ranged", "A distanza"},
		{"dcSuccess", "half", "Metà dei danni"}, {"dcSuccess", "none", "Nessun effetto"},
		{"dcSuccess", "other", "Vedi il testo dell’incantesimo"},
	} {
		source := map[string]any{tc.key: tc.code}
		got := page.fields(source, false)
		if len(got) != 1 || got[0].Value != tc.want || source[tc.key] != tc.code {
			t.Errorf("unreadable spell term %s: %+v", tc.code, got)
		}
	}
}
