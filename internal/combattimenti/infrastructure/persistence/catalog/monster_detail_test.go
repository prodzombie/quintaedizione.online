package catalog

import (
	"testing"

	catalogapi "github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
)

func TestMonsterFromTypedResourceMapsCombatPickerFields(t *testing.T) {
	hitPointsRoll := "5d8"
	resource := &catalogapi.MonsterResource{
		Slug: "ghoul", Name: "Ghoul", Size: "Media", Type: "undead", ChallengeRating: 0.25, XP: 50,
		HitPoints: 22, HitPointsRoll: hitPointsRoll,
		ArmorClass:     []catalogapi.MonsterArmorClass{{Value: 12, Type: "natural"}},
		Speed:          &catalogapi.MonsterSpeed{Walk: "9 m", Fly: "18 m"},
		HasCombatStats: true,
	}

	got := monsterFromTypedResource("5e", resource)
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
