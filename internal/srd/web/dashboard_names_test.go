package web

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/datastore"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
	webpkg "github.com/emiliopalmerini/quintaedizione.online/pkg/web"
)

type namesSnapshotReader struct {
	items []catalog.SearchDocument
}

func (r namesSnapshotReader) ListSearchDocuments(context.Context) ([]catalog.SearchDocument, string, error) {
	return r.items, "catalog-r7", nil
}

type countingNamesReader struct {
	calls int
}

type monsterAliasFixture map[string]string

func (r monsterAliasFixture) CanonicalSlug(_ context.Context, edition, slug string) (string, bool, error) {
	canonical, ok := r[edition+"/"+slug]
	return canonical, ok, nil
}

func (r *countingNamesReader) ListSearchDocuments(context.Context) ([]catalog.SearchDocument, string, error) {
	r.calls++
	return nil, "snapshot", nil
}

type embeddedNamesFixture struct{}

func (embeddedNamesFixture) ListDashboardNames(_ context.Context, edition string) ([]DashboardNameItem, string, error) {
	if edition != "5.5e" {
		return nil, "embedded-r7", nil
	}
	return []DashboardNameItem{{Href: "/srd/glossario/5.5e/concentrazione", Name: "Concentrazione", Kind: "Glossario"}}, "embedded-r7", nil
}

type countedEmbeddedNames struct {
	calls map[string]int
}

func (r *countedEmbeddedNames) ListDashboardNames(_ context.Context, edition string) ([]DashboardNameItem, string, error) {
	r.calls[edition]++
	return []DashboardNameItem{{Href: embeddedHref("glossario", edition, "term"), Name: "Termine", Kind: "Glossario"}}, "embedded-" + edition, nil
}

func TestS09DashboardNamesReturnsOneEditionCompactNames(t *testing.T) {
	level := int32(3)
	armor, hitPoints := int32(15), int32(10)
	challenge := 0.25
	snapshot := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{
		"5.5e": namesSnapshotReader{items: []catalog.SearchDocument{
			{ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco", EnglishName: "Fireball", SpellLevel: &level, SpellRange: "45 metri", SpellCastingTime: "azione", Sections: []catalog.SearchSection{{ID: "effect", Heading: "Effetto", Text: "DO_NOT_SEND_THIS_SECTION"}}},
			{ResourceType: "monsters", Slug: "goblin", Name: "Goblin guerriero", MonsterArmorClass: &armor, MonsterHitPoints: &hitPoints, MonsterChallengeRating: &challenge},
			{ResourceType: "subclasses", Slug: "path-of-the-berserker", ClassSlug: "barbarian", Name: "Via del berserker"},
		}},
		"5e": namesSnapshotReader{items: []catalog.SearchDocument{{ResourceType: "spells", Slug: "fireball", Name: "Fireball"}}},
	})
	mux := http.NewServeMux()
	RegisterDashboardRoutes(mux, snapshot, embeddedNamesFixture{}, "5.5e", nil, nil)
	handler := webpkg.CompressionMiddleware(mux)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/dashboard/names?edition=5.5e", nil)
	request.Header.Set("Accept-Encoding", "gzip")
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("names status = %d: %s", response.Code, response.Body)
	}
	compressed, err := gzip.NewReader(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(compressed)
	if err != nil {
		t.Fatal(err)
	}
	_ = compressed.Close()
	if strings.Contains(string(data), "DO_NOT_SEND_THIS_SECTION") {
		t.Fatal("compact names response included section text")
	}
	var payload struct {
		Revision string              `json:"revision"`
		Items    []DashboardNameItem `json:"items"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Items) != 4 || payload.Revision == "" {
		t.Fatalf("names payload = %#v", payload)
	}
	byHref := map[string]DashboardNameItem{}
	for _, item := range payload.Items {
		byHref[item.Href] = item
	}
	spell := byHref["/catalog/spells/5.5e/fireball"]
	if spell.Name != "Palla di fuoco" || spell.Alias != "Fireball" || spell.Kind != "Incantesimo" || spell.Facts != "3° livello · 45 metri · azione" {
		t.Fatalf("spell name = %#v", spell)
	}
	if byHref["/catalog/subclasses/5.5e/path-of-the-berserker?class_slug=barbarian"].Name == "" {
		t.Fatalf("subclass destination missing: %#v", byHref)
	}
	if byHref["/srd/glossario/5.5e/concentrazione"].Name != "Concentrazione" {
		t.Fatalf("embedded title missing: %#v", byHref)
	}
	if monster := byHref["/catalog/monsters/5.5e/goblin"]; monster.Facts != "CA 15 · PF 10 · GS 1/4" {
		t.Fatalf("monster facts = %#v", monster)
	}
}

func TestDashboardFactsTranslateTypedEnumerations(t *testing.T) {
	cases := []struct {
		kind, label, value, want string
	}{
		{"proficiencies", "Categoria", "Armor", "Categoria Armature"},
		{"languages", "Categoria", "Exotic", "Categoria Esotico"},
		{"feats", "Tipo", "origin", "Tipo di origine"},
		{"monsters", "Tipo", "fey", "Tipo Fatato"},
		{"races", "Taglia", "Medium", "Taglia Media"},
		{"species", "Taglia", "Medium", "Taglia Media"},
		{"proficiencies", "Categoria", "Rune", "Categoria Rune"},
	}
	for _, tc := range cases {
		t.Run(tc.kind+"/"+tc.value, func(t *testing.T) {
			document := catalog.SearchDocument{ResourceType: tc.kind, QuickFacts: []catalog.SearchQuickFact{{Label: tc.label, Value: tc.value}}}
			if got := dashboardFacts(document); got != tc.want {
				t.Errorf("dashboard facts = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestS09ChallengeRatingKeepsSimpleNumbersAndFractions(t *testing.T) {
	for value, want := range map[float64]string{0: "0", 0.125: "1/8", 0.25: "1/4", 0.5: "1/2", 2: "2"} {
		if got := challengeRating(value); got != want {
			t.Errorf("challengeRating(%v) = %q, want %q", value, got, want)
		}
	}
}

func TestS10RegisterDashboardRoutesDoesNotReadNames(t *testing.T) {
	reader := &countingNamesReader{}
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": reader})
	RegisterDashboardRoutes(http.NewServeMux(), snapshots, nil, "5.5e", nil, nil)
	if reader.calls != 0 {
		t.Fatalf("registering routes triggered %d dashboard list reads", reader.calls)
	}
}

func TestS10DashboardNamesRemainAvailableWithoutCatalogEndpoints(t *testing.T) {
	mux := http.NewServeMux()
	RegisterDashboardRoutes(mux, nil, embeddedNamesFixture{}, "5.5e", nil, nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/dashboard/names", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"revision":"embedded-r7"`) || !strings.Contains(response.Body.String(), "Concentrazione") {
		t.Fatalf("embedded fallback status=%d body=%s", response.Code, response.Body)
	}
}

func TestS03DashboardProjectionIsReadOncePerEdition(t *testing.T) {
	first := &countingNamesReader{}
	second := &countingNamesReader{}
	reads := &countedEmbeddedNames{calls: make(map[string]int)}
	index := NewDashboardNameIndex(catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5e": first, "5.5e": second}), reads)
	for _, edition := range []string{"5.5e", "5.5e", "5e"} {
		if _, err := index.Read(t.Context(), edition); err != nil {
			t.Fatal(err)
		}
	}
	if first.calls != 1 || second.calls != 1 || reads.calls["5e"] != 1 || reads.calls["5.5e"] != 1 {
		t.Fatalf("API reads 5e=%d 5.5e=%d embedded reads=%v", first.calls, second.calls, reads.calls)
	}
}

func TestS07EmbeddedMonsterAliasUsesVerifiedCatalogIdentity(t *testing.T) {
	store := datastore.NewStore(map[string][]map[string]any{"mostri": {{"_id": "lupo-mannaro", "_source_short": "5.5e", "title": "Lupo mannaro"}}})
	reader := NewStoreEmbeddedNames(store, monsterAliasFixture{"5.5e/lupo-mannaro": "werewolf-human"})
	items, _, err := reader.ListDashboardNames(t.Context(), "5.5e")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Href != "/catalog/monsters/5.5e/werewolf-human" {
		t.Fatalf("verified alias item = %#v", items)
	}
}

func TestS05GlossaryIncludesBothConcentrazioneDestinations(t *testing.T) {
	store := datastore.NewStore(map[string][]map[string]any{"glossario": {
		{"_id": "concentrazione", "_source_short": "5.5e", "title": "Concentrazione"},
		{"_id": "concentrazione-altro", "_source_short": "5.5e", "title": "Concentrazione"},
	}})
	names := NewStoreEmbeddedNames(store, nil)
	items, _, err := names.ListDashboardNames(t.Context(), "5.5e")
	if err != nil {
		t.Fatal(err)
	}
	concentrationHrefs := map[string]bool{}
	for _, item := range items {
		if item.Name == "Concentrazione" {
			concentrationHrefs[item.Href] = true
		}
	}
	if len(concentrationHrefs) != 2 || !concentrationHrefs["/srd/glossario/5.5e/concentrazione"] || !concentrationHrefs["/srd/glossario/5.5e/concentrazione-altro"] {
		t.Fatalf("same-title embedded identities = %v", concentrationHrefs)
	}
}

func TestOlderEmbeddedTitleSurvivesItsNamesakeInTheNewEdition(t *testing.T) {
	store := datastore.NewStore(map[string][]map[string]any{
		"classi": {
			{"_id": "mago", "_source_short": "5e", "title": "Mago"},
			{"_id": "mago", "_source_short": "5.5e", "title": "Mago"},
		},
	})
	reader := NewStoreEmbeddedNames(store, nil)
	items, _, err := reader.ListDashboardNames(t.Context(), "5e")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Href != "/srd/classi/5e/mago" || items[0].Name != "Mago" {
		t.Fatalf("2014 dashboard titles = %#v", items)
	}
}

func TestS08DashboardCollapsesOnlyTheObservedLegacyRedirect(t *testing.T) {
	// Both historical URLs redirect. Distinct catalog identities remain reachable.
	snapshot := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{
		"5.5e": namesSnapshotReader{items: []catalog.SearchDocument{
			{ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco", EnglishName: "Fireball"},
			{ResourceType: "equipment", Slug: "scudo", Name: "Scudo"},
			{ResourceType: "equipment", Slug: "shield", Name: "Scudo"},
		}},
	})
	store := datastore.NewStore(map[string][]map[string]any{
		"incantesimi":     {{"_id": "palla-di-fuoco", "_source_short": "5.5e", "title": "Palla di fuoco"}},
		"equipaggiamenti": {{"_id": "scudo", "_source_short": "5.5e", "title": "Scudo"}},
	})
	names := NewDashboardNameIndex(snapshot, NewStoreEmbeddedNames(store, nil))
	got, err := names.Read(t.Context(), "5.5e")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"/catalog/equipment/5.5e/scudo",
		"/catalog/equipment/5.5e/shield",
		"/catalog/spells/5.5e/fireball",
	}
	if len(got.Items) != len(want) {
		t.Fatalf("projected identities = %#v", got.Items)
	}
	for i, href := range want {
		if got.Items[i].Href != href {
			t.Errorf("row %d: got %q, want %q", i, got.Items[i].Href, href)
		}
	}
}

type retryMonsterLookup struct{ calls int }

func (r *retryMonsterLookup) CanonicalSlug(context.Context, string, string) (string, bool, error) {
	r.calls++
	if r.calls == 1 {
		return "", false, context.Canceled
	}
	return "goblin-warrior", true, nil
}

func TestS07InterruptedAliasLookupCannotCacheDuplicateNames(t *testing.T) {
	store := datastore.NewStore(map[string][]map[string]any{
		"mostri": {{"_id": "goblin-guerriero", "_source_short": "5.5e", "title": "Goblin guerriero"}},
	})
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": namesSnapshotReader{
		items: []catalog.SearchDocument{{ResourceType: "monsters", Slug: "goblin-warrior", Name: "Goblin guerriero"}},
	}})
	resolver := &retryMonsterLookup{}
	index := NewDashboardNameIndex(snapshots, NewStoreEmbeddedNames(store, resolver))
	if first, err := index.Read(t.Context(), "5.5e"); err == nil || len(first.Items) > 0 {
		t.Errorf("interrupted read exposed %d entries", len(first.Items))
	}
	retried, err := index.Read(t.Context(), "5.5e")
	if err != nil || len(retried.Items) != 1 || retried.Items[0].Href != "/catalog/monsters/5.5e/goblin-warrior" || resolver.calls != 2 {
		t.Fatalf("retry after canceled lookup: %v, %v, calls=%d", retried, err, resolver.calls)
	}
}

func TestCatalogNameKeepsOldTitleAndGlossaryLabel(t *testing.T) {
	snapshot := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{
		"5.5e": namesSnapshotReader{items: []catalog.SearchDocument{
			{ResourceType: "rules", Slug: "glossary-proficiency", Name: "Competenza", EnglishName: "Proficiency"},
			{ResourceType: "rules", Slug: "proficiency", Name: "Competenza", EnglishName: "Proficiency"},
			{ResourceType: "magic-items", Slug: "armor", Name: "Armatura", EnglishName: "Armor"},
		}},
	})
	got, err := NewDashboardNameIndex(snapshot, nil).Read(t.Context(), "5.5e")
	if err != nil || len(got.Items) != 3 {
		t.Fatalf("names %v, error %v", got, err)
	}
	armor := got.Items[0]
	if armor.LegacyTitle != "Armatura +1, +2 o +3" || armor.Alias != "Armor" || got.Items[1].Kind != "Glossario" || got.Items[2].Kind != "Regola" {
		t.Errorf("missing alias or ambiguous type in %v", got.Items)
	}
}
