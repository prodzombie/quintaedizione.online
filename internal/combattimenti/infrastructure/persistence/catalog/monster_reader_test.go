package catalog

import (
	"context"
	"testing"

	"github.com/emiliopalmerini/quintaedizione.online/internal/combattimenti/domain/monster"
	catalogapi "github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
)

type fakeCatalog struct {
	summaries []catalogapi.MonsterSummary
	details   map[string]catalogapi.Detail
	listCalls int
	getCalls  int
}

func (f *fakeCatalog) ListMonsters(context.Context) ([]catalogapi.MonsterSummary, error) {
	f.listCalls++
	return append([]catalogapi.MonsterSummary(nil), f.summaries...), nil
}

func (f *fakeCatalog) GetDetail(_ context.Context, resourceType, slug, _ string) (catalogapi.Detail, error) {
	f.getCalls++
	if resourceType != "monsters" {
		panic("unexpected resource type " + resourceType)
	}
	return f.details[slug], nil
}

func TestMonsterReaderHydratesAndCachesOneEditionSnapshot(t *testing.T) {
	api := &fakeCatalog{
		summaries: []catalogapi.MonsterSummary{{Slug: "ghoul", Name: "Ghoul"}, {Slug: "skeleton", Name: "Scheletro"}},
		details: map[string]catalogapi.Detail{
			"ghoul":    {Name: "Ghoul", Complete: true, Fields: map[string]any{"name": "Ghoul", "type": "undead", "size": "Media", "challenge_rating": float64(0.25), "xp": float64(50)}},
			"skeleton": {Name: "Scheletro", Complete: true, Fields: map[string]any{"name": "Scheletro", "type": "undead", "size": "Media", "challenge_rating": float64(0.25), "xp": float64(50)}},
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
