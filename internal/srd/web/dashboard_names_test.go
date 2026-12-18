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

func (r *countingNamesReader) ListSearchDocuments(context.Context) ([]catalog.SearchDocument, string, error) {
	r.calls++
	return nil, "snapshot", nil
}

func TestS09DashboardNamesReturnsOneEditionCompactNames(t *testing.T) {
	level := int32(3)
	armor, hitPoints := int32(15), int32(10)
	challenge := 0.25
	snapshot := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{
		"5.5e": namesSnapshotReader{items: []catalog.SearchDocument{
			{ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco", EnglishName: "Fireball", SpellLevel: &level, SpellRange: "45 metri", SpellCastingTime: "azione", Sections: []catalog.SearchSection{{ID: "effect", Heading: "Effetto", Text: "DO_NOT_SEND_THIS_SECTION"}}},
			{ResourceType: "monsters", Slug: "goblin", Name: "Goblin guerriero", MonsterArmorClass: &armor, MonsterHitPoints: &hitPoints, MonsterChallengeRating: &challenge},
			{ResourceType: "rules", Slug: "glossary-concentration", Name: "Concentrazione"},
			{ResourceType: "subclasses", Slug: "path-of-the-berserker", ClassSlug: "barbarian", Name: "Via del berserker"},
		}},
		"5e": namesSnapshotReader{items: []catalog.SearchDocument{{ResourceType: "spells", Slug: "fireball", Name: "Fireball"}}},
	})
	mux := http.NewServeMux()
	RegisterDashboardRoutes(mux, snapshot, "5.5e", nil)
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
	if byHref["/catalog/rules/5.5e/glossary-concentration"].Name != "Concentrazione" {
		t.Fatalf("glossary title missing: %#v", byHref)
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
	RegisterDashboardRoutes(http.NewServeMux(), snapshots, "5.5e", nil)
	if reader.calls != 0 {
		t.Fatalf("registering routes triggered %d dashboard list reads", reader.calls)
	}
}

func TestDashboardReportsUnavailableCatalog(t *testing.T) {
	mux := http.NewServeMux()
	RegisterDashboardRoutes(mux, nil, "5.5e", nil)
	for _, path := range []string{"/dashboard/names", "/dashboard/passages?q=test", "/dashboard/preview?ref=/catalog/rules/5.5e/combat"} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusServiceUnavailable {
			t.Errorf("%s returned %d, want explicit 503", path, response.Code)
		}
	}
}

func TestS03DashboardProjectionIsReadOncePerEdition(t *testing.T) {
	first := &countingNamesReader{}
	second := &countingNamesReader{}
	index := NewDashboardNameIndex(catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5e": first, "5.5e": second}))
	for _, edition := range []string{"5.5e", "5.5e", "5e"} {
		if _, err := index.Read(t.Context(), edition); err != nil {
			t.Fatal(err)
		}
	}
	if first.calls != 1 || second.calls != 1 {
		t.Fatalf("API reads 5e=%d 5.5e=%d", first.calls, second.calls)
	}
}

func TestOlderTitleSurvivesItsNamesakeInTheNewEdition(t *testing.T) {
	reader := namesSnapshotReader{items: []catalog.SearchDocument{{ResourceType: "classes", Slug: "wizard", Name: "Mago"}}}
	index := NewDashboardNameIndex(catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5e": reader, "5.5e": reader}))
	for _, edition := range []string{"5e", "5.5e"} {
		got, err := index.Read(t.Context(), edition)
		if err != nil || len(got.Items) != 1 || got.Items[0].Href != "/catalog/classes/"+edition+"/wizard" {
			t.Errorf("%s names %v, error %v", edition, got, err)
		}
	}
}

func TestDistinctCatalogIdentitiesSurviveEqualTitles(t *testing.T) {
	snapshot := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{
		"5.5e": namesSnapshotReader{items: []catalog.SearchDocument{
			{ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco", EnglishName: "Fireball"},
			{ResourceType: "equipment", Slug: "scudo", Name: "Scudo"},
			{ResourceType: "equipment", Slug: "shield", Name: "Scudo"},
		}},
	})
	names := NewDashboardNameIndex(snapshot)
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

type retrySnapshot struct{ calls int }

func (r *retrySnapshot) ListSearchDocuments(context.Context) ([]catalog.SearchDocument, string, error) {
	r.calls++
	if r.calls == 1 {
		return nil, "", context.Canceled
	}
	return []catalog.SearchDocument{{ResourceType: "monsters", Slug: "goblin-warrior", Name: "Goblin guerriero"}}, "r2", nil
}

func TestInterruptedSnapshotIsRetried(t *testing.T) {
	resolver := &retrySnapshot{}
	index := NewDashboardNameIndex(catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": resolver}))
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
	got, err := NewDashboardNameIndex(snapshot).Read(t.Context(), "5.5e")
	if err != nil || len(got.Items) != 3 {
		t.Fatalf("names %v, error %v", got, err)
	}
	armor := got.Items[0]
	if armor.LegacyTitle != "Armatura +1, +2 o +3" || armor.Alias != "Armor" || got.Items[1].Kind != "Glossario" || got.Items[2].Kind != "Regola" {
		t.Errorf("missing alias or ambiguous type in %v", got.Items)
	}
}

func TestNativeDashboardSearchUsesEditionNamesAndText(t *testing.T) {
	mux := http.NewServeMux()
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{
		"5e": namesSnapshotReader{items: []catalog.SearchDocument{
			{ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco", EnglishName: "Fireball", Sections: []catalog.SearchSection{{ID: "effect", Text: "Metà dei danni."}}},
		}},
	})
	RegisterDashboardRoutes(mux, snapshots, "5.5e", nil)
	for _, q := range []string{"palla+di+fuoco", "fireball", "meta+dei+danni"} {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest("GET", "/?edition=5e&q="+q, nil))
		html := response.Body.String()
		for _, want := range []string{`name="edition"`, `value="5e" selected`, `href="/catalog/spells/5e/fireball"`, "Palla di fuoco"} {
			if response.Code != 200 || !strings.Contains(html, want) {
				t.Errorf("q=%s returned %d, missing %q in server-rendered results", q, response.Code, want)
			}
		}
	}
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, httptest.NewRequest("GET", "/?q=fireball", nil))
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "Ricerca temporaneamente non disponibile") {
		t.Error("an unavailable edition must still offer the dashboard and a retryable search form")
	}
}
