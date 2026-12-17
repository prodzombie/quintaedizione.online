package mappers

import (
	"testing"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/domain"
)

func TestClassProgressionFeaturesAreOrderedByLevel(t *testing.T) {
	doc := &domain.Document{Fields: map[string]any{"features": []map[string]any{
		{"name": "Privilegio di secondo livello", "level": 2},
		{"name": "Privilegio di primo livello", "level": 1},
		{"name": "Altro privilegio di primo livello", "level": 1},
	}}}
	class := buildClassStatBlock(doc)
	want := []string{"Privilegio di primo livello", "Altro privilegio di primo livello", "Privilegio di secondo livello"}
	if len(class.Progression) != len(want) {
		t.Fatalf("progression has %d features, want %d", len(class.Progression), len(want))
	}
	for index, name := range want {
		if class.Progression[index].Name != name {
			t.Fatalf("progression feature %d = %q, want %q", index, class.Progression[index].Name, name)
		}
	}
}

func TestClassMapperCarriesParsedHitPointsAndLevelTable(t *testing.T) {
	doc := &domain.Document{Fields: map[string]any{
		"hit_points_html": `<p>6 al 1° livello.</p>`,
		"level_table": []map[string]any{{
			"level": "1°", "proficiency_bonus": "+2", "features": "Incantesimi",
			"cantrips": "3", "spell_slots": []string{"2", "—"},
		}},
	}}
	class := buildClassStatBlock(doc)
	if class.HitPointsHTML != `<p>6 al 1° livello.</p>` {
		t.Fatalf("hit points HTML = %q", class.HitPointsHTML)
	}
	if len(class.LevelTable) != 1 || class.LevelTable[0].Level != "1°" || class.LevelTable[0].Features != "Incantesimi" || len(class.LevelTable[0].SpellSlots) != 2 {
		t.Fatalf("mapped level table = %#v", class.LevelTable)
	}
}
