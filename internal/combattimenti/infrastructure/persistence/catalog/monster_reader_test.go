package catalog

import (
	"context"
	"testing"

	"github.com/emiliopalmerini/quintaedizione.online/internal/combattimenti/domain/monster"
	catalogapi "github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
)

type fakeCatalog struct {
	summaries []catalogapi.MonsterSummary
	monsters  map[string]*catalogapi.MonsterResource
	listCalls int
	getCalls  int
}

func (f *fakeCatalog) ListMonsters(context.Context) ([]catalogapi.MonsterSummary, error) {
	f.listCalls++
	return append([]catalogapi.MonsterSummary(nil), f.summaries...), nil
}

func (f *fakeCatalog) GetMonster(_ context.Context, slug string) (*catalogapi.MonsterResource, error) {
	f.getCalls++
	return f.monsters[slug], nil
}

func TestMonsterReaderHydratesAndCachesOneEditionSnapshot(t *testing.T) {
	api := &fakeCatalog{
		summaries: []catalogapi.MonsterSummary{{Slug: "ghoul", Name: "Ghoul"}, {Slug: "skeleton", Name: "Scheletro"}},
		monsters: map[string]*catalogapi.MonsterResource{
			"ghoul":    {Slug: "ghoul", Name: "Ghoul", Type: "undead", Size: "Media", ChallengeRating: 0.25, XP: 50, HasCombatStats: true},
			"skeleton": {Slug: "skeleton", Name: "Scheletro", Type: "undead", Size: "Media", ChallengeRating: 0.25, XP: 50, HasCombatStats: true},
		},
	}
	reader := NewMonsterReader(map[string]MonsterCatalog{"5e": api})

	got, err := reader.Search(context.Background(), monster.SearchQuery{Source: "5e", Query: "gho", Type: "Non morto", MinCR: 0.25, MaxCR: 0.25, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "ghoul" || got[0].XP != 50 {
		t.Fatalf("filtered Search = %#v", got)
	}
	if _, err := reader.Facets(context.Background(), "5e"); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.Search(context.Background(), monster.SearchQuery{Source: "5e", Limit: 10}); err != nil {
		t.Fatal(err)
	}
	if api.listCalls != 1 || api.getCalls != 2 {
		t.Fatalf("API calls after repeated queries: list=%d get=%d, want 1 and 2", api.listCalls, api.getCalls)
	}
}

func TestMissingMonsterStatsAreNotCached(t *testing.T) {
	api := &fakeCatalog{
		summaries: []catalogapi.MonsterSummary{{Slug: "octopus", Name: "Piovra"}},
		monsters:  map[string]*catalogapi.MonsterResource{"octopus": {Slug: "octopus", Name: "Piovra"}},
	}
	reader := NewMonsterReader(map[string]MonsterCatalog{"5.5e": api})
	if _, err := reader.FindByID(t.Context(), "5.5e", "piovra"); err == nil {
		t.Fatal("cannot price a missing stat block")
	}
	api.monsters["octopus"].HasCombatStats = true
	api.monsters["octopus"].XP = 10
	got, err := reader.FindByID(t.Context(), "5.5e", "piovra")
	if err != nil || got.XP != 10 || got.ID != "piovra" {
		t.Errorf("retry = %v, %v", got, err)
	}
}

func TestMonsterReaderResolvesLegacyIDsWithoutGuessingVariants(t *testing.T) {
	api := &fakeCatalog{
		summaries: []catalogapi.MonsterSummary{
			{Slug: "ghoul", Name: "Ghoul"},
			{Slug: "werewolf-human", Name: "Lupo mannaro, forma umana"},
			{Slug: "vampire-vampire", Name: "Vampiro, forma di vampiro"},
			{Slug: "giant-octopus", Name: "Piovra gigante"},
		},
		monsters: map[string]*catalogapi.MonsterResource{
			"ghoul":           {Slug: "ghoul", Name: "Ghoul", Type: "undead", ChallengeRating: 1, XP: 200, HasCombatStats: true},
			"werewolf-human":  {Slug: "werewolf-human", Name: "Lupo mannaro, forma umana", Type: "humanoid", ChallengeRating: 3, XP: 700, HasCombatStats: true},
			"vampire-vampire": {Slug: "vampire-vampire", Name: "Vampiro, forma di vampiro", Type: "undead", ChallengeRating: 13, XP: 10000, HasCombatStats: true},
			"giant-octopus":   {Slug: "giant-octopus", Name: "Piovra gigante", Type: "beast", ChallengeRating: 1, XP: 200, HasCombatStats: true},
		},
	}
	reader := NewMonsterReader(map[string]MonsterCatalog{"5.5e": api})
	if _, err := reader.FindByID(t.Context(), "5.5e", "piovra"); err == nil {
		t.Fatal("a giant octopus is not an octopus")
	}
	cases := []struct {
		id       string
		wantName string
		wantXP   int
	}{
		{id: "ghoul", wantName: "Ghoul", wantXP: 200},
		{id: "lupo-mannaro", wantName: "Lupo mannaro, forma umana", wantXP: 700},
		{id: "vampiro", wantName: "Vampiro, forma di vampiro", wantXP: 10000},
		{id: "giant-octopus", wantName: "Piovra gigante", wantXP: 200},
	}
	for _, test := range cases {
		got, err := reader.FindByID(context.Background(), "5.5e", test.id)
		if err != nil {
			t.Errorf("FindByID(%q): %v", test.id, err)
			continue
		}
		if got.ID != test.id || got.Name != test.wantName || got.XP != test.wantXP {
			t.Errorf("FindByID(%q) = %+v, want preserved ID and %q/%d XP", test.id, got, test.wantName, test.wantXP)
		}
	}
}

func TestUnconfiguredEditionReportsAnUnavailableCatalog(t *testing.T) {
	reader := NewMonsterReader(nil)
	if _, err := reader.Search(t.Context(), monster.SearchQuery{Source: "5e"}); err == nil {
		t.Fatal("missing catalog is not an empty list")
	}
	if _, err := reader.FindByID(t.Context(), "5.5e", "goblin"); err == nil {
		t.Fatal("missing monster must not be priced")
	}
}
