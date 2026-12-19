package web

import (
	"context"
	"strings"
	"testing"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
	"github.com/emiliopalmerini/quintaedizione.online/web/templates"
)

// Inspect the article a DM can read, excluding the two hidden copies for export.
func visibleArticle(t *testing.T, kind string, fields map[string]any) string {
	t.Helper()
	data := catalogDetailPageData(catalog.Detail{
		ResourceType: kind, Name: "Prova", Slug: "prova", Complete: true, Fields: fields,
	}, "5.5e")
	var article strings.Builder
	if err := templates.CatalogArticle(data).Render(context.Background(), &article); err != nil {
		t.Fatal(err)
	}
	visible, _, _ := strings.Cut(article.String(), "<pre ")
	return visible
}

func TestMonsterCombatKeepsAlternateArmorAndMovementBesideTheNumbers(t *testing.T) {
	article := visibleArticle(t, "monsters", map[string]any{
		"type": "fey", "size": "Small", "subtype": "goblinoide", "alignment": "neutrale",
		"armorClass": []any{
			map[string]any{"value": 15, "type": "natural"},
			map[string]any{"value": 11, "condition": map[string]any{"name": "Prono", "slug": "prone"}},
		},
		"hitPoints": map[string]any{"value": 10, "dice": "3d6"},
		"speed":     map[string]any{"walk": "9 m", "swim": "12 m"}, "challengeRating": 0.25,
		"actions": []any{map[string]any{"name": "Morso"}},
	})
	assertReadingOrder(t, article, []string{
		"Fatato", "goblinoide", "Piccola", "neutrale", "catalog-stats",
		">15<", ">10<", ">9 m<", ">1/4<", "CA 11", "/catalog/conditions/5.5e/prone", "3d6", "Nuotare", "12 m", "Morso",
	})
	for _, value := range []string{"Fatato", "Piccola", "Prono", "12 m"} {
		if strings.Count(article, value) != 1 {
			t.Errorf("expected %q exactly once in %s", value, article)
		}
	}
}

func TestMonsterDefensesAndTraitsAreSeparateFromLegendaryActions(t *testing.T) {
	article := visibleArticle(t, "monsters", map[string]any{
		"abilityScores":    map[string]any{"wisdom": 11, "strength": 9, "dexterity": 18},
		"damageImmunities": []any{"fuoco"},
		"proficiencies": []any{
			map[string]any{"proficiency": map[string]any{"name": "Tiro salvezza: SAG"}},
			map[string]any{"proficiency": map[string]any{"name": "Tiro salvezza: DES"}, "value": 7},
		},
		"legendaryActions": []any{map[string]any{"name": "Coda", "description": "Un colpo di coda."}},
		"specialAbilities": []any{map[string]any{"name": "Scaglie", "description": "**Riduce** i danni."}},
		"description":      "La tana del drago.",
	})
	assertReadingOrder(t, article, []string{
		`data-catalog-panel="Azioni"`, "Azioni leggendarie", "Un colpo di coda.",
		`data-catalog-panel="Statistiche"`, "Forza", ">9<", ">-1<", "Destrezza", ">18<", ">+4<",
		"Saggezza", ">11<", ">+0<", "Tiri salvezza", "SAG", "DES +7", "Immunità ai danni", "fuoco",
		`data-catalog-panel="Capacità"`, "Scaglie", "<strong>Riduce</strong>",
		`data-catalog-panel="Descrizione"`, "La tana del drago.",
	})
	for _, value := range []string{"Un colpo di coda.", "Scaglie", "DES +7"} {
		if strings.Count(article, value) != 1 {
			t.Errorf("expected %q exactly once", value)
		}
	}
}

func TestAttackRollsKeepDamageLinksAndTheirConditions(t *testing.T) {
	article := visibleArticle(t, "monsters", map[string]any{
		"actions": []any{map[string]any{
			"name": "Morso", "attackBonus": 4,
			"description": "Il danno aggiuntivo richiede vantaggio.",
			"damage": []any{
				map[string]any{"damageDice": "1d6+2", "damageType": map[string]any{"slug": "piercing", "name": "Perforante"}},
				map[string]any{"damageDice": "1d4", "damageType": map[string]any{"slug": "fire", "name": "Fuoco"}},
			},
		}},
	})
	assertReadingOrder(t, article, []string{
		"<strong>Morso</strong>", "Il danno aggiuntivo richiede vantaggio.", "Per colpire", "+4", "1d6+2",
		`href="/catalog/damage-types/5.5e/piercing">Perforante`, "1d4", `href="/catalog/damage-types/5.5e/fire">Fuoco`,
	})
	if strings.Contains(article, "Dadi di danno") || strings.Contains(article, "Tipo di danno") {
		t.Fatal("expected a single line of damage rolls")
	}
}

func TestSpellHasPersistentFactsAndOnePlaceForEachInstruction(t *testing.T) {
	article := visibleArticle(t, "spells", map[string]any{
		"level": 3, "school": map[string]any{"name": "Invocazione"},
		"duration":  map[string]any{"concentration": false, "text": "istantanea"},
		"casting":   map[string]any{"ritual": false, "time": "azione", "components": map[string]any{"codes": []any{"V", "S"}}},
		"targeting": map[string]any{"range": "45 metri"},
		"effects": map[string]any{
			"savingThrow": map[string]any{"dcType": map[string]any{"name": "DES"}, "dcSuccess": "half"},
			"damage":      []any{map[string]any{"damageAtSlotLevel": map[string]any{"3": "8d6", "4": "9d6"}}},
		},
		"description": "La sfera si espande.", "higherLevel": []any{"Aumenta il danno."},
	})
	assertReadingOrder(t, article, []string{
		"Livello", "Invocazione", "Concentrazione", "Rituale",
		`data-catalog-panel="Effetto"`, "Fallito", "8d6", "Riuscito", "Metà dei danni", "45 metri", "Tempo di lancio", "La sfera si espande.",
		`data-catalog-panel="Lancio"`, "Componenti", "V, S", "Durata", "istantanea",
		`data-catalog-panel="Progressione"`, "Aumenta il danno.", "9d6",
	})
	for _, value := range []string{"45 metri", "La sfera si espande.", "V, S", "Aumenta il danno.", "9d6"} {
		if strings.Count(article, value) != 1 {
			t.Errorf("expected %q exactly once", value)
		}
	}
}

func TestLegacyDurationOmitsOnlyVerifiedCopiesOfSpellText(t *testing.T) {
	for _, tc := range []struct {
		duration, higher, wantDuration, wantHigher string
	}{
		{"1 minuto Appare una mano. Rimane in aria.", "", "1 minuto", ""},
		{"1 minuto Appare una mano. • Rimane in aria. Ai livelli superiori. Due mani.", "Due mani.", "1 minuto", "Due mani."},
		{"1 minuto Appare una mano. Rimane in aria. Ai livelli superiori. Tre mani.", "", "1 minuto", "Tre mani."},
		{"1 minuto Appare una mano. Effetto diverso.", "", "1 minuto Appare una mano. Effetto diverso.", ""},
	} {
		fields := map[string]any{
			"duration":    map[string]any{"text": tc.duration},
			"description": []any{"Appare una mano.", "Rimane in aria."},
		}
		if tc.higher != "" {
			fields["higherLevel"] = []any{tc.higher}
		}
		data := catalogDetailPageData(catalog.Detail{ResourceType: "spells", Complete: true, Fields: fields}, "5e")
		if len(data.SpellCasting) != 1 || data.SpellCasting[0].Value != tc.wantDuration {
			t.Errorf("duration %q, got %+v", tc.wantDuration, data.SpellCasting)
		}
		if tc.wantHigher != "" && (len(data.SpellHigher) != 1 || len(data.SpellHigher[0].Items) != 1 || data.SpellHigher[0].Items[0].Value != tc.wantHigher) {
			t.Errorf("missing higher level text %q", tc.wantHigher)
		}
		if !strings.Contains(data.JSON, tc.duration) || !strings.Contains(data.Markdown, tc.duration) {
			t.Errorf("export lost the original duration %q", tc.duration)
		}
	}
}

func TestSpellScalingUsesTheSuppliedLevelAndEffect(t *testing.T) {
	for _, tc := range []struct {
		effects map[string]any
		order   []string
	}{
		{map[string]any{"damage": []any{map[string]any{
			"damageAtCharacterLevel": map[string]any{"11": "3d10", "1": "1d10", "5": "2d10"},
			"damageType":             map[string]any{"name": "Fuoco"},
		}}}, []string{"livello del personaggio", "1d10 Fuoco", "2d10 Fuoco", "3d10 Fuoco"}},
		{map[string]any{"healAtSlotLevel": map[string]any{"1": "1d8 + MOD", "2": "2d8 + MOD"}},
			[]string{"livello dello slot", `<th scope="col">Guarigione`, "1d8 + MOD", "2d8 + MOD"}},
	} {
		article := visibleArticle(t, "spells", map[string]any{"description": "Testo.", "effects": tc.effects})
		assertReadingOrder(t, article, append([]string{"Testo.", `data-catalog-panel="Progressione"`, `class="catalog-spell-scaling"`}, tc.order...))
		if !strings.Contains(article, `<th scope="row">1</th>`) || strings.Count(article, tc.order[1]) != 1 {
			t.Errorf("expected a single accessible table in %s", article)
		}
	}
	hold := visibleArticle(t, "spells", map[string]any{"description": "Il bersaglio è paralizzato.",
		"effects": map[string]any{"savingThrow": map[string]any{
			"dcType": map[string]any{"slug": "wis", "name": "SAG"}, "dcSuccess": "none",
		}},
	})
	assertReadingOrder(t, hold, []string{"Il bersaglio è paralizzato.", "Tiro salvezza", `href="/catalog/ability-scores/5.5e/wis">Saggezza`, "Nessun effetto"})
}

func TestClassTablePointsToFeaturesOutsideTheSlotsTable(t *testing.T) {
	article := visibleArticle(t, "classes", map[string]any{
		"hitDie": 6,
		"progression": map[string]any{
			"features": []any{map[string]any{"slug": "recovery", "name": "Recupero", "description": "Ripristina uno slot."}},
			"events":   []any{map[string]any{"level": 1, "grants": []any{"recovery"}, "spellcasting": map[string]any{"slots": []any{2}}}},
		},
	})
	assertReadingOrder(t, article, []string{
		"Dado vita", "d6", `data-catalog-panel="Progressione"`, `href="#class-feature-recovery"`,
		`data-catalog-panel="Privilegi"`, `id="class-feature-recovery"`, "Ripristina uno slot.",
		`data-catalog-panel="Incantesimi"`, "Slot incantesimo per livello",
	})
}

func TestClassStartingAndMulticlassGrantsStayDistinct(t *testing.T) {
	ability := map[string]any{"slug": "int", "name": "INT"}
	article := visibleArticle(t, "classes", map[string]any{
		"hitDie": 6, "primaryAbility": map[string]any{"desc": "Intelligenza"},
		"spellcasting": map[string]any{"info": []any{map[string]any{"name": "Libro", "desc": []any{"Un **libro**."}}},
			"spells": "/api/2024/classes/wizard/spells"},
		"progression": map[string]any{"events": []any{
			map[string]any{"type": "starting_class", "grants": map[string]any{
				"savingThrows":  []any{ability},
				"proficiencies": []any{map[string]any{"name": "Armi semplici", "slug": "simple-weapons"}, map[string]any{"name": "Tiro salvezza: INT", "slug": "saving-throw-int"}},
			}, "choices": []any{map[string]any{"source": map[string]any{"desc": "Scegli due abilità."}}}},
			map[string]any{"type": "multiclass_entry", "eligibility": map[string]any{
				"prerequisites": []any{map[string]any{"minimumScore": 13, "abilityScore": ability}},
			}},
			map[string]any{"level": 1, "proficiencyBonus": 2},
		}},
	})
	assertReadingOrder(t, article, []string{
		"Dado vita", "d6", "Intelligenza", "Tiri salvezza", ">INT<", "Progressione di classe",
		`data-catalog-panel="Incantesimi"`, "Un <strong>libro</strong>.",
		`data-catalog-panel="Competenze"`, "Armi semplici", "Scegli due abilità.", "Multiclasse", "13",
	})
	for _, raw := range []string{"Tiro salvezza: INT", "/api/2024/", "starting_class", "multiclass_entry"} {
		if strings.Contains(article, raw) {
			t.Errorf("unexpected repeated or internal value %q", raw)
		}
	}
}

func TestLineagesExposeEachGrantOnceInLevelOrder(t *testing.T) {
	article := visibleArticle(t, "species", map[string]any{
		"size": map[string]any{"fixed": "Media"}, "speed": 30, "type": "Humanoid",
		"traits": []any{map[string]any{"name": "Retaggio"}},
		"subspecies": []any{map[string]any{"name": "Drow", "detail": map[string]any{
			"name": "Drow", "species": map[string]any{"name": "Prova", "slug": "prova"},
			"traits": []any{
				map[string]any{"level": 5, "trait": map[string]any{"name": "Oscurità"}},
				map[string]any{"level": 1, "trait": map[string]any{"name": "Luci danzanti"}},
			},
		}}},
	})
	assertReadingOrder(t, article, []string{"catalog-facts", "Media", "Velocità", ">30<", "Umanoide", `data-catalog-panel="Tratti"`, "Retaggio", `data-catalog-panel="Sottospecie"`, "<h3>Drow</h3>", "Livello 1", "Luci danzanti", "Livello 5", "Oscurità"})
	for _, dup := range []string{"Prova", "Drow"} {
		if strings.Count(article, dup) != 1 {
			t.Errorf("%s appears more than once", dup)
		}
	}
}

func TestRuleClausesAndMarkdownRowsKeepTheirStructure(t *testing.T) {
	article := visibleArticle(t, "conditions", map[string]any{
		"description": []any{"Effetti:\n**Movimento.** Metà velocità.\n**Attacco.** Svantaggio.", "| Livello | Effetto |", "|---|---|", "| 1 | Prova |", "| 2 | Penalità |", "Fine."},
	})
	assertReadingOrder(t, article, []string{"<p>Effetti:</p>", "<p><strong>Movimento.</strong> Metà velocità.</p>", "<p><strong>Attacco.</strong>", `class="catalog-table-scroll"`, "<th", "Livello", ">Penalità</td>", "</table>", "<p>Fine.</p>"})
	if strings.Contains(article, "|---") {
		t.Error("a Markdown separator is visible")
	}
}

func TestBackgroundPlacesGrantedBenefitsBeforeAlternativeKits(t *testing.T) {
	article := visibleArticle(t, "backgrounds", map[string]any{
		"benefits": map[string]any{"feat": map[string]any{"name": "Guaritore", "slug": "healer"}, "proficiencies": []any{map[string]any{"name": "Medicina"}}},
		"startingEquipment": map[string]any{"options": []any{map[string]any{"choose": 1, "from": map[string]any{"options": []any{
			map[string]any{"optionType": "multiple", "items": []any{map[string]any{"optionType": "money", "count": 8, "unit": "mo"}}},
			map[string]any{"optionType": "money", "count": 50, "unit": "mo"},
		}}}}},
		"characteristics": map[string]any{"bonds": map[string]any{"choose": 1, "from": []any{"Una casa", "Un amico"}}},
	})
	assertReadingOrder(t, article, []string{`data-catalog-panel="Benefici"`, "Talento", ">Guaritore<", "Competenze", "Medicina", `data-catalog-panel="Equipaggiamento"`, "Scegli 1", `<ol type="A"`, "8 mo", "50 mo", `data-catalog-panel="Carattere"`, "Legami", "Una casa", "Un amico"})
}

func TestFeatRequirementsAreVisibleBesideTheRuling(t *testing.T) {
	article := visibleArticle(t, "feats", map[string]any{
		"type": "general", "repeatable": "Puoi ottenerlo più volte.",
		"prerequisites": map[string]any{"required": []any{map[string]any{"featureNamed": "Incantesimi", "minimumLevel": 4}}},
		"description":   "**Beneficio.** Aggiungi un dado.",
	})
	assertReadingOrder(t, article, []string{"catalog-facts", "Tipo", "Generale", "Prerequisiti", "Livello minimo", ">4<", "Privilegio richiesto", "Incantesimi", "Ripetibile", "più volte", "<strong>Beneficio.</strong>"})
	if strings.Contains(article, "data-catalog-panel") {
		t.Error("a short feat needs no panels")
	}
}

func TestEquipmentRulingKeepsBothDamageRollsAndArmorLimits(t *testing.T) {
	damage := func(dice string) map[string]any {
		return map[string]any{"damageDice": dice, "damageType": map[string]any{"name": "Tagliente", "slug": "slashing"}}
	}
	category := map[string]any{"name": "Armi da guerra", "slug": "martial-weapons"}
	weapon := visibleArticle(t, "equipment", map[string]any{"cost": map[string]any{"quantity": "15", "unit": "mo"}, "weight": 3, "equipmentCategory": category, "equipmentCategories": []any{category},
		"weapon": map[string]any{"damage": damage("1d8"), "twoHandedDamage": damage("1d10"), "mastery": map[string]any{"name": "Fiaccare"}, "properties": []any{map[string]any{"name": "Versatile"}}, "range": map[string]any{"normal": 5}}})
	assertReadingOrder(t, weapon, []string{"catalog-facts", "Danni", ">1d8<", `href="/catalog/damage-types/5.5e/slashing"`, "Danni a due mani", ">1d10<", "15 mo", "Peso", "Proprietà", "Versatile", "Maestria", "Fiaccare", "Gittata", "Armi da guerra"})
	if strings.Count(weapon, "Armi da guerra") != 1 {
		t.Error("duplicate category")
	}
	armor := visibleArticle(t, "equipment", map[string]any{"armor": map[string]any{
		"armorClass": map[string]any{"base": 14, "dexBonus": true, "maxBonus": 2}, "strMinimum": 0, "stealthDisadvantage": false, "donTime": "5 minuti", "doffTime": "1 minuto",
	}})
	assertReadingOrder(t, armor, []string{"catalog-facts", "Classe armatura", "14", "Destrezza", "massimo 2", "Forza minima", ">0<", "Svantaggio a Furtività", ">No<", "5 minuti", "1 minuto"})
}

func TestEquipmentUsesPreserveQuantitiesUnitsAndCheckDifficulty(t *testing.T) {
	acid := map[string]any{"slug": "acid", "name": "Acido"}
	ability := map[string]any{"slug": "int", "name": "INT"}
	tool := visibleArticle(t, "equipment", map[string]any{"tool": map[string]any{
		"ability": ability, "utilize": []any{map[string]any{"name": "Identificare una sostanza", "dc": map[string]any{"dcValue": 15, "dcType": ability, "successType": "none"}}},
		"craft": []any{acid},
	}})
	assertReadingOrder(t, tool, []string{"Caratteristica", `href="/catalog/ability-scores/5.5e/int"`, "Identificare una sostanza", "CD 15", "Fabbricazione", `href="/catalog/equipment/5.5e/acid"`})
	if strings.Contains(tool, "tiro salvezza") {
		t.Error("a tool check was presented as a save")
	}
	vehicle := visibleArticle(t, "equipment", map[string]any{"vehicle": map[string]any{"speed": map[string]any{"quantity": 12, "unit": "km/h"}, "capacity": "1 tonnellata"}})
	assertReadingOrder(t, vehicle, []string{"Velocità", "12 km/h", "Capacità", "1 tonnellata"})
	pack := visibleArticle(t, "equipment", map[string]any{"container": map[string]any{"contents": []any{map[string]any{"item": acid, "quantity": 2}}}})
	assertReadingOrder(t, pack, []string{"Contenuto", `href="/catalog/equipment/5.5e/acid">2 × Acido`})
}

func TestMagicItemVariantsLinkFromTheEffectWithoutEmptyPanels(t *testing.T) {
	fields := map[string]any{"description": []any{"Oggetto meraviglioso", "Dimezza i danni."}, "attunement": map[string]any{"required": true, "restriction": "per un mago"}, "rarity": map[string]any{"name": "Raro"}, "variants": map[string]any{"entries": []any{map[string]any{"name": "Tipo I", "slug": "one"}}}}
	article := visibleArticle(t, "magic-items", fields)
	assertReadingOrder(t, article, []string{`class="catalog-subtitle"`, "Oggetto meraviglioso", `data-catalog-panel="Effetto"`, "Dimezza i danni.", "catalog-facts", "Richiede sintonia: per un mago", "Rarità", "Raro", `data-catalog-panel="Varianti"`, `href="/catalog/magic-items/5.5e/one">Tipo I`})
	fields["variants"] = map[string]any{}
	if strings.Contains(visibleArticle(t, "magic-items", fields), "Varianti") {
		t.Error("empty variants were shown")
	}
}

func TestRuleNavigationOnlyTabsWhenBothPartsAreUseful(t *testing.T) {
	fields := map[string]any{"description": "Risolvi la prova.", "navigation": map[string]any{
		"children": []any{map[string]any{"name": "Decidere la CD", "slug": "difficulty"}},
		"parent":   map[string]any{"name": "Caratteristiche", "slug": "abilities"},
	}}
	rule := visibleArticle(t, "rules", fields)
	assertReadingOrder(t, rule, []string{`data-catalog-panel="Regola"`, "Risolvi la prova.", `data-catalog-panel="Sottosezioni"`, `href="/catalog/rules/5.5e/difficulty"`, `href="/catalog/rules/5.5e/abilities"`})
	delete(fields, "description")
	if index := visibleArticle(t, "rules", fields); strings.Count(index, "data-catalog-panel") != 1 || !strings.Contains(index, "Decidere la CD") {
		t.Error("empty text panel on an index")
	}
	fields["description"] = "Risolvi la prova."
	delete(fields["navigation"].(map[string]any), "children")
	if leaf := visibleArticle(t, "rules", fields); strings.Count(leaf, "data-catalog-panel") > 1 || !strings.Contains(leaf, "Caratteristiche") {
		t.Error("a single parent link should stay with the rule")
	}
}

func TestBriefReferencesKeepRelationshipsInView(t *testing.T) {
	ability := map[string]any{"slug": "dex", "name": "DES"}
	skill := map[string]any{"slug": "acrobatics", "name": "Acrobazia"}
	for _, tc := range []struct {
		kind   string
		fields map[string]any
		order  []string
	}{
		{"skills", map[string]any{"abilityScore": ability, "description": "Rimani in piedi."}, []string{"catalog-facts", "Caratteristica", `href="/catalog/ability-scores/5.5e/dex"`, "Rimani in piedi."}},
		{"ability-scores", map[string]any{"fullName": "Destrezza", "skills": []any{skill}, "description": "Agilità."}, []string{"catalog-facts", "Destrezza", `href="/catalog/skills/5.5e/acrobatics"`, "Agilità."}},
		{"languages", map[string]any{"isRare": false, "note": "Comprende diversi dialetti."}, []string{"catalog-facts", "Raro", ">No<", "Comprende diversi dialetti."}},
		{"languages", map[string]any{"type": "Exotic", "script": "Elfico", "typicalSpeakers": []any{"Mercanti"}, "description": "Dalle profondità."}, []string{"catalog-facts", "Esotico", "Elfico", "Mercanti", "Dalle profondità."}},
		{"proficiencies", map[string]any{"subject": map[string]any{"kind": "skills", "reference": skill}, "type": "Skills", "grantedBy": map[string]any{"classes": []any{map[string]any{"slug": "fighter", "name": "Guerriero"}}}}, []string{"catalog-facts", "Ambito", "Acrobazia", "Tipo", "Abilità", "Classi", `href="/catalog/classes/5.5e/fighter"`}},
	} {
		article := visibleArticle(t, tc.kind, tc.fields)
		assertReadingOrder(t, article, tc.order)
		if strings.Count(article, "data-catalog-panel") > 1 {
			t.Errorf("%s split over tabs", tc.kind)
		}
	}
}

func TestEquipmentIndexGroupsMembersByTheirDestination(t *testing.T) {
	ordinary := map[string]any{"kind": "equipment", "reference": map[string]any{"slug": "shield", "name": "Scudo"}}
	magic := map[string]any{"kind": "magic-items", "reference": map[string]any{"slug": "shield-1", "name": "Scudo +1"}}
	article := visibleArticle(t, "equipment-categories", map[string]any{"equipment": []any{ordinary, magic}})
	assertReadingOrder(t, article, []string{`data-catalog-panel="Equipaggiamento"`, `href="/catalog/equipment/5.5e/shield"`, `data-catalog-panel="Oggetti magici"`, `href="/catalog/magic-items/5.5e/shield-1"`})
	if one := visibleArticle(t, "equipment-categories", map[string]any{"equipment": []any{ordinary}}); strings.Contains(one, "Oggetti magici") {
		t.Error("empty magic item tab")
	}
}

func TestLegacyDurationPreservesAClauseMissingBeforeTheTable(t *testing.T) {
	fields := map[string]any{
		"description": []any{"Nasce un corpo. Il GM tira un", "| d100 | Forma |", "|---|---|", "| 01–10 | Elfo |", "La creatura ricorda."},
		"duration":    map[string]any{"text": "Istantanea Nasce un corpo. Il GM tira un d100 o sceglie. d100 Forma 01–10 Elfo La creatura ricorda."},
	}
	data := catalogDetailPageData(catalog.Detail{ResourceType: "spells", Complete: true, Fields: fields}, "5e")
	if len(data.SpellCasting) != 1 || data.SpellCasting[0].Value != "Istantanea" {
		t.Errorf("duration includes a table: %+v", data.SpellCasting)
	}
	assertReadingOrder(t, data.DescriptionHTML, []string{"Il GM tira un d100 o sceglie.", "<table>", "Elfo", "La creatura ricorda."})
	if !strings.Contains(data.JSON, "Istantanea Nasce un corpo.") || strings.Contains(data.Description, "o sceglie.") {
		t.Error("original fields changed")
	}
}

func TestFeatAlternativeScoresStayWithTheLevelRequirement(t *testing.T) {
	article := visibleArticle(t, "feats", map[string]any{
		"prerequisites": map[string]any{
			"required": []any{map[string]any{"minimumLevel": 4}},
			"options":  map[string]any{"choose": 1, "description": "Forza o Destrezza 13+", "from": []any{"Forza 13+", "Destrezza 13+"}},
		}, "description": "Afferra un avversario.",
	})
	if strings.Count(article, ">Prerequisiti<") != 1 {
		t.Error("the heading for prerequisites is repeated")
	}
	assertReadingOrder(t, article, []string{"catalog-facts", "Livello minimo", ">4<", "Scegli 1: Forza o Destrezza 13+", "Destrezza 13+</span></li>", "Afferra un avversario."})
}

func TestOptionalSizeAndGrantedTraitsKeepTheFactBarShort(t *testing.T) {
	article := visibleArticle(t, "species", map[string]any{
		"size": map[string]any{"options": map[string]any{"choose": 1, "description": "Scegli una taglia quando selezioni questa specie.", "from": map[string]any{"options": []any{
			map[string]any{"optionType": "size", "size": "Piccola"}, map[string]any{"optionType": "size", "size": "Media"},
		}}}}, "speed": 30, "traits": []any{map[string]any{"name": "Versatile"}},
	})
	assertReadingOrder(t, article, []string{"Taglia", "Piccola o Media", "Velocità", ">30<", "Tratti", "Versatile", "Scegli una taglia quando selezioni questa specie."})
	if strings.Contains(article, "Scegli 1: Scegli") {
		t.Error("repeated instruction")
	}
}

func TestLevelTableOmitsEntirelyEmptyColumns(t *testing.T) {
	article := visibleArticle(t, "classes", map[string]any{
		"progression": map[string]any{
			"features": []any{map[string]any{"slug": "rage", "name": "Ira"}},
			"events":   []any{map[string]any{"level": 1, "grants": []any{"rage"}}},
		},
	})
	if strings.Contains(article, "Benefici di sottoclasse") || strings.Contains(article, "Scelte") {
		t.Error("empty progression columns are taking space from the features")
	}
	assertReadingOrder(t, article, []string{"Benefici automatici", "Ira"})
}
