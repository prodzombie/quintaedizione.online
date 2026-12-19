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
