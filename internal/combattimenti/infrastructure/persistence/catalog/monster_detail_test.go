package catalog

import (
	"testing"

	catalogapi "github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
)

func TestMonsterFromDetailMapsItalianCombatFields(t *testing.T) {
	detail := catalogapi.Detail{
		Name: "Ghoul",
		Fields: map[string]any{
			"name":             "Ghoul",
			"size":             "Media",
			"type":             "undead",
			"challenge_rating": float64(0.25),
			"xp":               float64(50),
			"hit_points":       float64(22),
			"hit_points_roll":  "5d8",
			"armor_class":      []any{map[string]any{"value": float64(12), "type": "natural"}},
			"speed":            map[string]any{"walk": "9 m", "fly": "18 m"},
		},
		Complete: true,
	}

	got, err := monsterFromDetail("5e", "ghoul", detail)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "ghoul" || got.Source != "5e" || got.Name != "Ghoul" {
		t.Fatalf("identity = %+v", got)
	}
	if got.Type != "Non morto" || got.Size != "Media" || got.CR != "1/4" || got.XP != 50 {
		t.Errorf("classification/pricing = %+v", got)
	}
	if got.HP != "22 (5d8)" || got.AC != "12 (armatura naturale)" || got.Speed != "9 m, volo 18 m" {
		t.Errorf("combat stats = HP %q, AC %q, speed %q", got.HP, got.AC, got.Speed)
	}
}
