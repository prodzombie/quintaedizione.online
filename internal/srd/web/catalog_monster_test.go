package web

import (
	"strings"
	"testing"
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
