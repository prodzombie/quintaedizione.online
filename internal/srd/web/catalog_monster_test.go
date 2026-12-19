package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
)

func TestMonsterUsageBesideActionName(t *testing.T) {
	for _, tt := range []struct {
		name  string
		usage map[string]any
		want  string
	}{
		{"Soffio di freddo", map[string]any{"type": "recharge on roll", "dice": "1d6", "minValue": 5}, "Ricarica 5–6 su 1d6"},
		{"Soffio", map[string]any{"type": "recharge on roll", "dice": "1d6", "minValue": 6}, "Ricarica 6 su 1d6"},
		{"Resistenza leggendaria", map[string]any{"type": "per day", "times": 3, "timesInLair": 4}, "3/giorno (4 nella tana)"},
		{"Teletrasporto", map[string]any{"type": "recharge after rest", "restTypes": []any{"short", "long"}}, "Ricarica dopo un riposo breve o lungo"},
		{"Incubi (1/giorno)", map[string]any{"type": "per day", "times": 1}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			article := visibleArticle(t, "monsters", map[string]any{"bonusActions": []any{map[string]any{
				"name": tt.name, "description": []any{"Effetto."}, "usage": tt.usage,
			}}})
			if strings.Contains(article, "Utilizzo") || strings.Contains(article, "Valore minimo") {
				t.Fatal("usage still appears as a separate field")
			}
			if tt.want == "" {
				if strings.Count(article, "1/giorno") != 1 {
					t.Fatal("daily limit repeated in a short bonus action")
				}
				return
			}
			assertReadingOrder(t, article, []string{"<strong>" + tt.name + "</strong>", tt.want, "Effetto."})
		})
	}
}

func TestColdBreathPutsTheSaveAndDamageInTheRule(t *testing.T) {
	for _, tt := range []struct {
		edition, text string
	}{
		{"5.5e", "Tiro salvezza su Costituzione: CD 19, tutte le creature in un cono di 18 metri. Fallimento: 54 (12d8) danni da freddo. Successo: danni dimezzati."},
		{"5e", "Ogni creatura in quell'area deve effettuare un tiro salvezza su Costituzione con CD 19, subendo 54 (12d8) danni da freddo in caso di fallimento, o la metà dei danni in caso di successo."},
	} {
		t.Run(tt.edition, func(t *testing.T) {
			actions := monsterActions([]any{map[string]any{
				"name": "Soffio di freddo", "description": []any{tt.text},
				"dc": map[string]any{
					"dcType": map[string]any{"slug": "con", "name": "COS"}, "dcValue": 19, "successType": "half",
				},
				"damage": []any{map[string]any{"damageDice": "12d8", "damageType": map[string]any{"slug": "cold", "name": "Freddo"}}},
			}}, catalogPage{kind: "monsters", edition: tt.edition})
			action := actions[0]
			assertReadingOrder(t, action.DescriptionHTML, []string{
				`href="/catalog/ability-scores/` + tt.edition + `/con">Costituzione</a>`, "<strong>CD 19</strong>",
				"<strong>54 (12d8)</strong>", `href="/catalog/damage-types/` + tt.edition + `/cold">freddo</a>`,
			})
			if tt.edition == "5.5e" {
				assertReadingOrder(t, action.DescriptionHTML, []string{"<strong>Fallimento:</strong>", "<strong>Successo:</strong> danni dimezzati."})
			}
			if len(action.Rolls)+len(action.Fields) != 0 {
				t.Fatal("the rule was followed by duplicate statistics")
			}
		})
	}
}

func TestMonsterRollsRespectMarkdownAndOnlyMatchWholeValues(t *testing.T) {
	action := monsterActions([]any{map[string]any{
		"description": "Tiro: +40, CD 190, 11d6. [Fuoco](/api/2024/damage-types/fire) e **luci**. <script>alert(1)</script>",
		"attackBonus": 4,
		"damage":      []any{map[string]any{"damageDice": "1d6", "damageType": map[string]any{"slug": "fire", "name": "Fuoco"}}},
		"dc":          map[string]any{"dcValue": 19, "dcType": map[string]any{"slug": "dex", "name": "DES"}},
	}}, catalogPage{kind: "monsters", edition: "5.5e"})[0]
	assertReadingOrder(t, action.DescriptionHTML, []string{"Tiro: +40, CD 190, 11d6.", `href="/catalog/damage-types/5.5e/fire">Fuoco</a>`, "<strong>luci</strong>"})
	if strings.Contains(action.DescriptionHTML, "<script>") || strings.Count(action.DescriptionHTML, "<a ") != 1 {
		t.Fatalf("unsafe or nested markup: %s", action.DescriptionHTML)
	}
	if len(action.Rolls) != 3 || len(action.Fields) != 0 {
		t.Fatalf("missing rolls should be readable without nested fields: %+v", action)
	}
}

func TestMonsterAttackWithFixedDamage(t *testing.T) {
	action := monsterActions([]any{map[string]any{
		"description": "Attacco con arma da mischia: +0 al tiro per colpire, un bersaglio. Colpito: 1 danno perforante.",
		"attackBonus": 0,
		"damage":      []any{map[string]any{"damageDice": "1", "damageType": map[string]any{"slug": "piercing", "name": "Perforante"}}},
	}}, catalogPage{kind: "monsters", edition: "5e"})[0]
	assertReadingOrder(t, action.DescriptionHTML, []string{"<strong>+0</strong>", "<strong>1</strong> danno", `href="/catalog/damage-types/5e/piercing">perforante</a>`})
	if len(action.Rolls) != 0 {
		t.Fatal("fixed damage repeated")
	}
}

func TestMageCastsFromOneLinkedListWithTheOriginalNotes(t *testing.T) {
	const rule = "Il mago lancia uno dei seguenti incantesimi, utilizzando Intelligenza come caratteristica da incantatore (CD del tiro salvezza sull'incantesimo 14): 1/giorno ciascuno: Cono di freddo, volare 2/giorno ciascuno: Invisibilità, palla di fuoco (di 4º livello) A volontà: Armatura magica (inclusa nella CA), luce"
	day := func(n int) map[string]any { return map[string]any{"type": "per day", "times": n} }
	atWill := map[string]any{"type": "at will"}
	article := visibleArticle(t, "monsters", map[string]any{"actions": []any{map[string]any{
		"name": "Incantesimi", "description": []any{rule},
		"spellcasting": map[string]any{
			"ability": map[string]any{"slug": "int", "name": "INT"}, "dc": 14, "componentsRequired": []any{"V", "S", "M"},
			"spells": []any{
				map[string]any{"name": "Luce", "slug": "light", "usage": atWill},
				map[string]any{"name": "Armatura magica", "slug": "mage-armor", "usage": atWill, "notes": "Incluso nella CA"},
				map[string]any{"name": "Palla di fuoco", "slug": "fireball", "level": 4, "usage": day(2)},
				map[string]any{"name": "Invisibilità", "slug": "invisibility", "usage": day(2)},
				map[string]any{"name": "Cono di freddo", "slug": "cone-of-cold", "usage": day(1)},
				map[string]any{"name": "Volare", "slug": "fly", "usage": day(1)},
			},
		},
	}}})
	for _, field := range []string{"Componenti richieste", "Utilizzo", "Livello", "Caratteristica", "Incluso nella CA"} {
		if strings.Contains(article, field) {
			t.Fatalf("casting metadata repeated: %s", field)
		}
	}
	assertReadingOrder(t, article, []string{
		"<strong>Incantesimi</strong>", "V, S, M", "Il mago lancia", `href="/catalog/ability-scores/5.5e/int">Intelligenza</a>`, "<strong>14</strong>",
		"<dt>1/giorno ciascuno:</dt>", `href="/catalog/spells/5.5e/cone-of-cold">Cono di freddo</a>`, `href="/catalog/spells/5.5e/fly">volare</a>`,
		"<dt>2/giorno ciascuno:</dt>", `href="/catalog/spells/5.5e/invisibility">Invisibilità</a>`, `href="/catalog/spells/5.5e/fireball">palla di fuoco</a> (di 4º livello)`,
		"<dt>A volontà:</dt>", `href="/catalog/spells/5.5e/mage-armor">Armatura magica</a> (inclusa nella CA)`, `href="/catalog/spells/5.5e/light">luce</a>`,
	})
	if strings.Count(article, "/catalog/spells/") != 6 || strings.Count(article, "A volontà") != 1 {
		t.Fatal("expected one occurrence of each spell and frequency")
	}
}

func TestMonsterSlotLevelsUseThePreparedSpellsEvenWhenTheTextRepeatsCantrips(t *testing.T) {
	article := visibleArticle(t, "monsters", map[string]any{"specialAbilities": []any{map[string]any{
		"name":        "Incantesimi",
		"description": "Il mago ha a disposizione i seguenti incantesimi: Trucchetti (a volontà): luce 1° livello (4 slot): luce 2° livello (3 slot): passo velato",
		"spellcasting": map[string]any{
			"slots": map[string]any{"1": 4, "2": 3},
			"spells": []any{
				map[string]any{"name": "Luce", "slug": "light"},
				map[string]any{"name": "Scudo", "slug": "shield", "level": 1},
				map[string]any{"name": "Passo velato", "slug": "misty-step", "level": 2},
			},
		},
	}}})
	assertReadingOrder(t, article, []string{
		"<dt>Trucchetti (a volontà):</dt>", "/light", "<dt>1° livello (4 slot):</dt>", "/shield", "<dt>2° livello (3 slot):</dt>", "/misty-step",
	})
	if strings.Count(strings.ToLower(article), "luce") != 1 {
		t.Fatal("cantrips repeated as first-level spells")
	}
}

func TestMonsterSpellsMentionedInAnActionStayInTheirSentence(t *testing.T) {
	action := monsterActions([]any{map[string]any{
		"name": "Magia di protezione", "description": "Il mago lancia controincantesimo o scudo come risposta all'innesco.",
		"spellcasting": map[string]any{"spells": []any{
			map[string]any{"name": "Scudo", "slug": "shield", "level": 1},
			map[string]any{"name": "Controincantesimo", "slug": "counterspell", "level": 3},
		}},
	}}, catalogPage{kind: "monsters", edition: "5e"})[0]
	if len(action.Fields) != 0 || !strings.Contains(action.DescriptionHTML, `Il mago lancia <a href="/catalog/spells/5e/counterspell">controincantesimo</a> o <a href="/catalog/spells/5e/shield">scudo</a> come risposta`) {
		t.Fatalf("expected a single sentence with both references: %+v", action)
	}
}

func TestMonsterCastingRulePreservesUnlistedSpellsAndRestrictions(t *testing.T) {
	article := visibleArticle(t, "monsters", map[string]any{"actions": []any{map[string]any{
		"name": "Incantesimi", "description": "Il mago lancia a scelta: A volontà: luce, un altro incantesimo. Soltanto di notte.",
		"spellcasting": map[string]any{"spells": []any{
			map[string]any{"name": "Luce", "slug": "light", "usage": map[string]any{"type": "at will"}},
		}},
	}}})
	if !strings.Contains(article, `href="/catalog/spells/5.5e/light">luce</a>, un altro incantesimo. Soltanto di notte.`) {
		t.Fatal("incomplete metadata removed part of the rule")
	}
}

func TestMonsterCastingWithoutProseStillShowsTheRollsAndRestrictions(t *testing.T) {
	article := visibleArticle(t, "monsters", map[string]any{"actions": []any{map[string]any{
		"name": "Incantesimi",
		"spellcasting": map[string]any{
			"ability": map[string]any{"slug": "int", "name": "INT"}, "dc": 14, "modifier": 6,
			"spells": []any{map[string]any{
				"name": "Invisibilità", "slug": "invisibility", "usage": map[string]any{"type": "per day", "times": 1},
				"notes": "Solo su sé stesso",
			}},
		},
	}}})
	for _, want := range []string{"Intelligenza", "CD 14", "+6", "1/giorno", "Invisibilità</a> (Solo su sé stesso)"} {
		if !strings.Contains(article, want) {
			t.Errorf("missing casting fact %q", want)
		}
	}
}

func TestMonsterSpellsWithoutSlugsResolveOnlyUnambiguousNamesInTheirEdition(t *testing.T) {
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{
		"5e": namesSnapshotReader{items: []catalog.SearchDocument{
			{ResourceType: "monsters", Slug: "mage", Name: "Mago"},
			{ResourceType: "spells", Slug: "light", Name: "Luce"},
			{ResourceType: "spells", Slug: "shield", Name: "Scudo"},
			{ResourceType: "equipment", Slug: "shield", Name: "Scudo"},
			{ResourceType: "spells", Slug: "first", Name: "Doppio"},
			{ResourceType: "spells", Slug: "second", Name: "Doppio"},
		}},
		"5.5e": namesSnapshotReader{items: []catalog.SearchDocument{{ResourceType: "spells", Slug: "other", Name: "Altro"}}},
	})
	reader := catalogDetailStub{detail: catalog.Detail{
		ResourceType: "monsters", Slug: "mage", Name: "Mago", Complete: true,
		Fields: map[string]any{"specialAbilities": []any{map[string]any{
			"name": "Incantesimi", "description": "Il mago dispone di: Trucchetti (a volontà): luce 1° livello (4 slot): scudo, doppio, altro",
			"spellcasting": map[string]any{"slots": map[string]any{"1": 4}, "spells": []any{
				map[string]any{"name": "Luce"}, map[string]any{"name": "Scudo", "level": 1},
				map[string]any{"name": "Doppio", "level": 1}, map[string]any{"name": "Altro", "level": 1},
			}},
		}}},
	}}
	mux := http.NewServeMux()
	RegisterDashboardRoutes(mux, snapshots, "5.5e", map[string]CatalogDetailReader{"5e": reader})
	for _, path := range []string{"/catalog/monsters/5e/mage", "/dashboard/entry?ref=/catalog/monsters/5e/mage"} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		article, exports, _ := strings.Cut(response.Body.String(), "<pre ")
		if response.Code != http.StatusOK || strings.Count(article, `href="/catalog/spells/`) != 2 ||
			!strings.Contains(article, `href="/catalog/spells/5e/light">luce</a>`) ||
			!strings.Contains(article, `href="/catalog/spells/5e/shield">scudo</a>, doppio, altro`) {
			t.Errorf("GET %s returned %d without the two unique spell links", path, response.Code)
		}
		if strings.Contains(exports, "/catalog/spells/") {
			t.Fatal("presentation links were added to the exports")
		}
	}
}

func TestMultiattackLinksTheChoicesInTheRule(t *testing.T) {
	article := visibleArticle(t, "monsters", map[string]any{"actions": []any{
		map[string]any{
			"name":            "Multiattacco",
			"description":     "L'aboleth effettua due attacchi Tentacolo e usa Consuma ricordi o Domina mente, se disponibili.",
			"multiattackType": "actions",
			"actions":         []any{map[string]any{"actionName": "Tentacolo", "count": "2", "type": "melee"}},
			"actionOptions": map[string]any{"choose": 1, "type": "action", "from": map[string]any{"options": []any{
				map[string]any{"optionType": "action", "actionName": "Consuma ricordi", "count": "1", "type": "special"},
				map[string]any{"optionType": "action", "actionName": "Domina mente", "count": "1", "type": "special"},
			}}},
		},
		map[string]any{"name": "Tentacolo", "description": "Un attacco."},
		map[string]any{"name": "Consuma ricordi", "description": "Un effetto."},
		map[string]any{"name": "Domina mente", "description": "Un altro effetto."},
	}})
	_, actions, _ := strings.Cut(article, `id="azione-0"`)
	rule, _, _ := strings.Cut(actions, "</li>")
	assertReadingOrder(t, rule, []string{
		`due attacchi <a href="#azione-1">Tentacolo</a>`, `usa <a href="#azione-2">Consuma ricordi</a>`,
		`o <a href="#azione-3">Domina mente</a>, se disponibili.`,
	})
	if strings.Contains(rule, "<dl") {
		t.Fatal("the count and alternatives were repeated after the rule")
	}
}

func TestAlternateBreathsAndConditionalDamageStayInTheNarrative(t *testing.T) {
	save := map[string]any{"dcType": map[string]any{"slug": "con", "name": "COS"}, "dcValue": 15, "successType": "half"}
	poison := map[string]any{"damageDice": "7d6", "damageType": map[string]any{"slug": "poison", "name": "Veleno"}}
	choice := func(options ...any) map[string]any {
		return map[string]any{"choose": 1, "from": map[string]any{"options": options}}
	}
	for _, tt := range []struct {
		name, text string
		fields     map[string]any
		want       []string
	}{
		{
			"Soffi", "Usa uno di questi soffi. Soffio velenoso. Tiro salvezza su Costituzione con CD 15, subendo 24 (7d6) danni da veleno. Soffio di sonno. Il bersaglio si addormenta.",
			map[string]any{"options": choice(
				map[string]any{"name": "Soffio velenoso", "dc": save, "damage": []any{poison}},
				map[string]any{"name": "Soffio di sonno"},
			)},
			[]string{`/con">Costituzione</a>`, "<strong>CD 15</strong>", "<strong>24 (7d6)</strong>", `/poison">veleno</a>`, "Il bersaglio si addormenta."},
		},
		{
			"Spada corta", "Se colpito, il bersaglio effettua un tiro salvezza su Costituzione con CD 15, subendo 24 (7d6) danni da veleno in caso di fallimento.",
			map[string]any{"damage": []any{map[string]any{"dc": save, "damageType": poison["damageType"], "damageDice": "7d6"}}},
			[]string{`/con">Costituzione</a>`, "<strong>CD 15</strong>", "<strong>24 (7d6)</strong>", `/poison">veleno</a> in caso di fallimento.`},
		},
		{
			"Scimitarra", "Colpito: 3 (1d6) danni da fulmine o da tuono (a scelta del djinni).",
			map[string]any{"damage": []any{choice(
				map[string]any{"optionType": "damage", "damageDice": "1d6", "damageType": map[string]any{"slug": "lightning", "name": "Fulmine"}},
				map[string]any{"optionType": "damage", "damageDice": "1d6", "damageType": map[string]any{"slug": "thunder", "name": "Tuono"}},
			)}},
			[]string{"<strong>3 (1d6)</strong>", `/lightning">fulmine</a> o da`, `/thunder">tuono</a> (a scelta del djinni).`},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.fields["name"], tt.fields["description"] = tt.name, tt.text
			action := monsterActions([]any{tt.fields}, catalogPage{kind: "monsters", edition: "5e"})[0]
			assertReadingOrder(t, action.DescriptionHTML, tt.want)
			if len(action.Rolls)+len(action.Fields) != 0 {
				t.Fatal("duplicate branches below the rule")
			}
		})
	}
}

func TestMissingConditionalRollRetainsItsSavingThrow(t *testing.T) {
	article := visibleArticle(t, "monsters", map[string]any{"actions": []any{map[string]any{
		"name": "Pungiglione", "description": "Un colpo può avvelenare il bersaglio.",
		"damage": []any{map[string]any{
			"damageDice": "2d6", "damageType": map[string]any{"slug": "poison", "name": "Veleno"},
			"dc": map[string]any{"dcValue": 15, "dcType": map[string]any{"slug": "con", "name": "COS"}, "successType": "half"},
		}},
	}}})
	for _, want := range []string{"2d6", "/poison", "15", "/con", "dimezzati"} {
		if !strings.Contains(article, want) {
			t.Errorf("missing condition %s", want)
		}
	}
}

func TestConflictingCatalogRollsNeverAppendASecondRule(t *testing.T) {
	article := visibleArticle(t, "monsters", map[string]any{"actions": []any{
		map[string]any{
			"name": "Morso", "attackBonus": 7,
			"description": "Attacco con arma da mischia: +17 al tiro per colpire, un bersaglio.",
		},
		map[string]any{
			"name": "Artiglio", "attackBonus": 6,
			"description": "Tiro per colpire in mischia: +8, portata 1,5 m.",
		},
		map[string]any{
			"name": "Attacco d'ala", "description": "Un tiro salvezza su Destrezza con CD 21.",
			"dc": map[string]any{"dcValue": 22, "dcType": map[string]any{"slug": "dex", "name": "DES"}},
		},
		map[string]any{
			"name": "Squarcio", "description": "Colpito: 17 (2d6 + 8) danni taglienti più 10 (3d6) danni da veleno.",
			"damage": []any{
				map[string]any{"damageDice": "2d8+8", "damageType": map[string]any{"slug": "slashing", "name": "Tagliente"}},
				map[string]any{"damageDice": "3d6", "damageType": map[string]any{"slug": "poison", "name": "Veleno"}},
			},
		},
		map[string]any{"name": "Movimento", "description": "Il vampiro si muove.", "attackBonus": 0},
	}})
	assertReadingOrder(t, article, []string{"+17", "+8", "CD 21", "17 (2d6 + 8)", "10 (3d6)", "Il vampiro si muove."})
	if strings.Contains(article, "catalog-notes") || strings.Contains(article, "catalog-detail-fields") {
		t.Fatal("a conflicting roll or unused zero appeared under the rule")
	}
}

func TestSavingThrowPrecedesAnOutcomeOnlyRule(t *testing.T) {
	const description = "Fallimento: il bersaglio è avvelenato fino al termine del proprio turno successivo."
	entry := map[string]any{
		"name": "Nube fetida", "description": description,
		"dc": map[string]any{"dcValue": 11, "dcType": map[string]any{"slug": "con", "name": "COS"}, "successType": "none"},
	}
	action := monsterActions([]any{entry}, catalogPage{kind: "monsters", edition: "5.5e"})[0]
	assertReadingOrder(t, action.DescriptionHTML, []string{
		"Tiro salvezza su", `href="/catalog/ability-scores/5.5e/con">Costituzione</a>`, "<strong>CD 11</strong>",
		"<br>", "<strong>Fallimento:</strong> il bersaglio è avvelenato",
	})
	if len(action.Rolls)+len(action.Fields) != 0 || entry["description"] != description {
		t.Fatal("the missing save should be supplied only to the reading text")
	}
}

func TestPinnedSpellPassageSpansItsUsageAndName(t *testing.T) {
	const phrase = "A volontà: luce"
	article := visibleArticle(t, "monsters", map[string]any{"actions": []any{map[string]any{
		"name": "Incantesimi", "description": "Il mago può lanciare: " + phrase,
		"spellcasting": map[string]any{"spells": []any{map[string]any{"name": "Luce", "slug": "light"}}},
	}}})
	marked := highlightPassage(article, passageSection{}, passageLocator{}, phrase)
	if !strings.Contains(marked, "<mark>A volontà:</mark>") || !strings.Contains(marked, `/light"><mark>luce</mark></a>`) {
		t.Fatal("the saved passage must still match across the group label and the linked spell")
	}
	if strings.Count(marked, "/catalog/spells/5.5e/light") != 1 {
		t.Fatal("the spell's usage is already specified in the text")
	}
}
