package catalog

import (
	"context"
	"errors"
	"sync"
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

type fakeFallback struct {
	items []monster.Monster
}

func (f fakeFallback) Search(_ context.Context, query monster.SearchQuery) ([]monster.Monster, error) {
	var result []monster.Monster
	for _, item := range f.items {
		if item.Source == query.Source {
			result = append(result, item)
		}
	}
	return result, nil
}

func (f fakeFallback) FindByID(_ context.Context, source, id string) (monster.Monster, error) {
	for _, item := range f.items {
		if item.Source == source && item.ID == id {
			return item, nil
		}
	}
	return monster.Monster{}, errors.New("not found")
}

func (f fakeFallback) Facets(context.Context, string) (monster.FacetSet, error) {
	return monster.FacetSet{}, nil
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
	reader := NewMonsterReader(map[string]MonsterCatalog{"5e": api}, nil)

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

func TestMonsterReaderFallsBackByEditionNameForSparseAPIResource(t *testing.T) {
	api := &fakeCatalog{
		summaries: []catalogapi.MonsterSummary{{Slug: "giant-octopus", Name: "Piovra gigante"}},
		monsters: map[string]*catalogapi.MonsterResource{
			"giant-octopus": {Slug: "giant-octopus", Name: "Piovra gigante", HasCombatStats: false},
		},
	}
	fallback := fakeFallback{items: []monster.Monster{{ID: "piovra", Source: "5.5e", Name: "Piovra gigante", XP: 200}}}
	reader := NewMonsterReader(map[string]MonsterCatalog{"5.5e": api}, fallback)

	got, err := reader.Search(context.Background(), monster.SearchQuery{Source: "5.5e", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "piovra" || got[0].XP != 200 {
		t.Fatalf("sparse API fallback = %#v, want embedded legacy record", got)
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
	fallback := fakeFallback{items: []monster.Monster{
		{ID: "legacy-ghoul", Source: "5.5e", Name: "GHÓUL", XP: 200},
		{ID: "lupo-mannaro", Source: "5.5e", Name: "Lupo mannaro", XP: 700},
		{ID: "vampiro", Source: "5.5e", Name: "Vampiro", XP: 10000},
		{ID: "piovra", Source: "5.5e", Name: "Piovra", XP: 10},
	}}
	reader := NewMonsterReader(map[string]MonsterCatalog{"5.5e": api}, fallback)

	cases := []struct {
		id       string
		wantName string
		wantXP   int
	}{
		{id: "legacy-ghoul", wantName: "Ghoul", wantXP: 200},
		{id: "lupo-mannaro", wantName: "Lupo mannaro, forma umana", wantXP: 700},
		{id: "vampiro", wantName: "Vampiro, forma di vampiro", wantXP: 10000},
		{id: "piovra", wantName: "Piovra", wantXP: 10},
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

func TestEditionAwareReaderUsesTypedMonsterResources(t *testing.T) {
	api := &fakeCatalog{
		summaries: []catalogapi.MonsterSummary{{Slug: "ghoul", Name: "Ghoul API"}},
		monsters: map[string]*catalogapi.MonsterResource{
			"ghoul": {Slug: "ghoul", Name: "Ghoul API", Type: "undead", ChallengeRating: 1, XP: 200, HasCombatStats: true},
		},
	}
	fallback := fakeFallback{items: []monster.Monster{{ID: "ghoul", Source: "5e", Name: "Ghoul embedded", XP: 200}}}
	reader := NewMonsterReader(map[string]MonsterCatalog{"5e": api}, fallback)

	got, err := reader.Search(context.Background(), monster.SearchQuery{Source: "5e", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("Search = %#v, want one monster", got)
	}
	if got[0].Name != "Ghoul API" || api.listCalls != 1 {
		t.Fatalf("reader used %q and made %d list calls, want typed API resource", got[0].Name, api.listCalls)
	}
}

func TestLegacyAliasLookupIsSafeDuringOtherEditionCacheWrites(t *testing.T) {
	reader := NewMonsterReader(nil, nil)
	reader.legacySlugs["5e"] = map[string]string{"old-ghoul": "ghoul"}
	start := make(chan struct{})
	var writers sync.WaitGroup
	writers.Add(1)
	go func() {
		defer writers.Done()
		<-start
		for i := 0; i < 10000; i++ {
			reader.mu.Lock()
			reader.legacySlugs["5.5e"] = map[string]string{"old-ghoul": "ghoul"}
			reader.mu.Unlock()
		}
	}()
	close(start)
	for i := 0; i < 10000; i++ {
		if got := reader.legacySlug("5e", "old-ghoul"); got != "ghoul" {
			t.Fatalf("legacySlug() = %q, want ghoul", got)
		}
	}
	writers.Wait()
}

func TestCanonicalSlugReturnsOnlyVerifiedAPIIdentities(t *testing.T) {
	api := &fakeCatalog{
		summaries: []catalogapi.MonsterSummary{
			{Slug: "werewolf-human", Name: "Lupo mannaro, forma umana"},
			{Slug: "giant-octopus", Name: "Piovra gigante"},
		},
		monsters: map[string]*catalogapi.MonsterResource{
			"werewolf-human": {Slug: "werewolf-human", Name: "Lupo mannaro, forma umana", ChallengeRating: 3, XP: 700, HasCombatStats: true},
			"giant-octopus":  {Slug: "giant-octopus", Name: "Piovra gigante", ChallengeRating: 1, XP: 200, HasCombatStats: true},
		},
	}
	fallback := fakeFallback{items: []monster.Monster{
		{ID: "lupo-mannaro", Source: "5.5e", Name: "Lupo mannaro"},
		{ID: "piovra", Source: "5.5e", Name: "Piovra"},
	}}
	reader := NewMonsterReader(map[string]MonsterCatalog{"5.5e": api}, fallback)

	slug, found, err := reader.CanonicalSlug(context.Background(), "5.5e", "lupo-mannaro")
	if err != nil || !found || slug != "werewolf-human" {
		t.Fatalf("CanonicalSlug(lupo-mannaro) = %q, %t, %v", slug, found, err)
	}
	slug, found, err = reader.CanonicalSlug(context.Background(), "5.5e", "piovra")
	if err != nil || found {
		t.Fatalf("CanonicalSlug(piovra) = %q, %t, %v, want unresolved", slug, found, err)
	}
}

func TestSparseMonsterIsNotACanonicalRedirect(t *testing.T) {
	api := &fakeCatalog{
		summaries: []catalogapi.MonsterSummary{{Slug: "giant-octopus", Name: "Piovra gigante"}},
		monsters: map[string]*catalogapi.MonsterResource{
			"giant-octopus": {Slug: "giant-octopus", Name: "Piovra gigante"},
		},
	}
	fallback := fakeFallback{items: []monster.Monster{{ID: "piovra", Source: "5.5e", Name: "Piovra gigante", XP: 200}}}
	reader := NewMonsterReader(map[string]MonsterCatalog{"5.5e": api}, fallback)
	if slug, found, err := reader.CanonicalSlug(t.Context(), "5.5e", "piovra"); err != nil || found || slug != "" {
		t.Fatalf("embedded record became a redirect to %q, err %v", slug, err)
	}
}

func TestPickerSlugResolvesWithoutAnEmbeddedCounterpart(t *testing.T) {
	api := &fakeCatalog{
		summaries: []catalogapi.MonsterSummary{{Slug: "vampire-vampire", Name: "Vampiro"}},
		monsters:  map[string]*catalogapi.MonsterResource{"vampire-vampire": {Slug: "vampire-vampire", Name: "Vampiro", HasCombatStats: true}},
	}
	reader := NewMonsterReader(map[string]MonsterCatalog{"5.5e": api}, nil)
	got, found, err := reader.CanonicalSlug(t.Context(), "5.5e", "vampire-vampire")
	if err != nil || !found || got != "vampire-vampire" {
		t.Fatalf("picker link resolves to %q, found %t, err %v", got, found, err)
	}
}
