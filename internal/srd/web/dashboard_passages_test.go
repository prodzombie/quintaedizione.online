package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	jsondata "github.com/emiliopalmerini/quintaedizione-data-ita/data/srd"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/application/parsers"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/datastore"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
	htmlparser "golang.org/x/net/html"
)

func catalogPassagesHandler(reader catalog.SearchDocumentReader) http.Handler {
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": reader})
	return DashboardPassagesHandler(NewDashboardPassageIndex(snapshots, nil), "5.5e")
}

func TestP01PassagesMatchWithinOneCatalogSection(t *testing.T) {
	reader := namesSnapshotReader{items: []catalog.SearchDocument{{
		ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco",
		Sections: []catalog.SearchSection{
			{ID: "higher-level", Heading: "Ai livelli superiori", Text: "I danni aumentano di 1d6 per ogni livello."},
			{ID: "effect", Heading: "Effetto", Text: "Ogni creatura subisce danni."},
		},
	}}}
	handler := catalogPassagesHandler(reader)
	search := func(query string) []DashboardPassageItem {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, "/dashboard/passages?edition=5.5e&q="+url.QueryEscape(query), nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("passage query %q returned %d: %s", query, response.Code, response.Body)
		}
		var payload struct {
			Items []DashboardPassageItem `json:"items"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if len(payload.Items) == 0 && !strings.Contains(response.Body.String(), `"items":[]`) {
			t.Fatalf("empty passage results were not encoded as an empty array: %s", response.Body)
		}
		return payload.Items
	}
	inside := search("1d6 per ogni livello")
	if len(inside) != 1 || inside[0].Heading != "Ai livelli superiori" || inside[0].Href != "/catalog/spells/5.5e/fireball" || inside[0].At == "" {
		t.Fatalf("higher-level passage = %#v", inside)
	}
	across := search("livello ogni creatura")
	if len(across) != 0 {
		t.Fatalf("phrase crossing two sections matched: %#v", across)
	}
}

func TestP02EmbeddedPassagesSearchTheFullConcentrazioneDefinition(t *testing.T) {
	store := loadActualSRDStore(t)
	embedded := NewStoreEmbeddedPassages(store)
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": namesSnapshotReader{items: nil}})
	handler := DashboardPassagesHandler(NewDashboardPassageIndex(snapshots, embedded), "5.5e")
	request := httptest.NewRequest(http.MethodGet, "/dashboard/passages?edition=5.5e&q="+url.QueryEscape("metà dei danni subiti"), nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("embedded passage status=%d body=%s", response.Code, response.Body)
	}
	var payload struct {
		Items []DashboardPassageItem `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Items) != 1 || payload.Items[0].Href != "/srd/glossario/5.5e/concentrazione" || !strings.EqualFold(payload.Items[0].Match, "metà dei danni subiti") {
		t.Fatalf("full embedded passage = %#v", payload.Items)
	}
}

func TestP03NestedCoperturaPassageKeepsItsOwningRulePage(t *testing.T) {
	store := loadActualSRDStore(t)
	handler := DashboardPassagesHandler(NewDashboardPassageIndex(nil, NewStoreEmbeddedPassages(store)), "5.5e")
	request := httptest.NewRequest(http.MethodGet, "/dashboard/passages?edition=5.5e&q="+url.QueryEscape("i gradi non sono cumulativi"), nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("nested rule status=%d body=%s", response.Code, response.Body)
	}
	var payload struct {
		Items []DashboardPassageItem `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Items) != 1 || payload.Items[0].Href != "/srd/regole/5.5e/combattimento" || payload.Items[0].Heading != "Copertura" {
		t.Fatalf("nested Copertura passage = %#v", payload.Items)
	}
}

func TestP04FoldedQueryReturnsOriginalAccentedCharacters(t *testing.T) {
	reader := namesSnapshotReader{items: []catalog.SearchDocument{{ResourceType: "conditions", Slug: "focus", Name: "Concentrazione", Sections: []catalog.SearchSection{{ID: "definition", Heading: "Definizione", Text: "Il bersaglio subisce metà dei danni."}}}}}
	handler := catalogPassagesHandler(reader)
	request := httptest.NewRequest(http.MethodGet, "/dashboard/passages?edition=5.5e&q="+url.QueryEscape("meta dei danni"), nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	var payload struct {
		Items []DashboardPassageItem `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Items) != 1 || payload.Items[0].Match != "metà dei danni" || !strings.Contains(payload.Items[0].Before+payload.Items[0].Match+payload.Items[0].After, "metà dei danni") {
		t.Fatalf("folded match did not preserve original text: %#v", payload.Items)
	}
}

func TestP05PassagePunctuationIsLiteral(t *testing.T) {
	reader := namesSnapshotReader{items: []catalog.SearchDocument{{ResourceType: "spells", Slug: "fixture", Name: "Fixture", Sections: []catalog.SearchSection{{ID: "description", Heading: "Descrizione", Text: "axb then a.b"}}}}}
	handler := catalogPassagesHandler(reader)
	request := httptest.NewRequest(http.MethodGet, "/dashboard/passages?edition=5.5e&q="+url.QueryEscape("a.b"), nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	var payload struct {
		Items []DashboardPassageItem `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Items) != 1 || payload.Items[0].Match != "a.b" {
		t.Fatalf("literal punctuation matches = %#v", payload.Items)
	}
}

func TestP06ShortTrimmedQuerySkipsSnapshotReads(t *testing.T) {
	reader := &countingNamesReader{}
	handler := catalogPassagesHandler(reader)
	for _, query := range []string{"  éa  ", "́̀̂"} {
		request := httptest.NewRequest(http.MethodGet, "/dashboard/passages?edition=5.5e&q="+url.QueryEscape(query), nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"items":[]`) || reader.calls != 0 {
			t.Fatalf("query %q status=%d reads=%d body=%s", query, response.Code, reader.calls, response.Body)
		}
	}
}

func TestP07ActionHeadingReturnsItsFullBonusAction(t *testing.T) {
	reader := namesSnapshotReader{items: []catalog.SearchDocument{{
		ResourceType: "monsters", Slug: "goblin-guerriero", Name: "Goblin guerriero",
		Sections: []catalog.SearchSection{{ID: "bonus-actions/fuga-agile", Heading: "Fuga agile", Text: "Il goblin effettua l'azione di Disimpegno o Nascondersi."}},
	}}}
	handler := catalogPassagesHandler(reader)
	request := httptest.NewRequest(http.MethodGet, "/dashboard/passages?edition=5.5e&q="+url.QueryEscape("Fuga agile"), nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("action passage status=%d body=%s", response.Code, response.Body)
	}
	var payload struct {
		Items []DashboardPassageItem `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Items) != 1 {
		t.Fatalf("action heading matches = %#v", payload.Items)
	}
	item := payload.Items[0]
	if item.Href != "/catalog/monsters/5.5e/goblin-guerriero" || item.Heading != "Azione bonus" || item.Match != "Fuga agile" || item.After != "\nIl goblin effettua l'azione di Disimpegno o Nascondersi." {
		t.Fatalf("bonus action preview = %#v", item)
	}
}

func TestP08ContinuationPagesThroughStableDistinctReferences(t *testing.T) {
	items := make([]catalog.SearchDocument, 21)
	for i := range items {
		slug := fmt.Sprintf("item-%02d", i)
		items[i] = catalog.SearchDocument{ResourceType: "spells", Slug: slug, Name: slug, Sections: []catalog.SearchSection{
			{ID: "description", Heading: "Descrizione", Text: "ricerca stabile, ricerca stabile"},
			{ID: "higher-level", Heading: "Ai livelli superiori", Text: "ricerca stabile"},
		}}
	}
	handler := catalogPassagesHandler(namesSnapshotReader{items: items})
	readPage := func(after string) DashboardPassagesResponse {
		t.Helper()
		target := "/dashboard/passages?edition=5.5e&q=" + url.QueryEscape("ricerca stabile")
		if after != "" {
			target += "&after=" + url.QueryEscape(after)
		}
		request := httptest.NewRequest(http.MethodGet, target, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("passage page status=%d body=%s", response.Code, response.Body)
		}
		var payload DashboardPassagesResponse
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		return payload
	}
	first := readPage("")
	if len(first.Items) != 20 || first.Next == "" {
		t.Fatalf("first page count=%d next=%q", len(first.Items), first.Next)
	}
	if last := first.Items[19]; last.Heading != "Descrizione" || last.Before != "" {
		t.Fatalf("expected the first match at the page boundary, got %#v", last)
	}
	second := readPage(first.Next)
	if len(second.Items) != 1 || second.Next != "" || second.Items[0].Href != "/catalog/spells/5.5e/item-20" {
		t.Fatalf("second page = %#v", second)
	}
}

func TestP09PreviewReturnsFactsAndOpeningDefinitionWithoutFullPayload(t *testing.T) {
	reader := namesSnapshotReader{items: []catalog.SearchDocument{{
		ResourceType: "conditions", Slug: "prono", Name: "Prono", QuickFacts: []catalog.SearchQuickFact{{Label: "Condizione", Value: "Movimento limitato"}},
		Sections: []catalog.SearchSection{{ID: "definition", Heading: "Prono", Text: "Una creatura prona può strisciare oppure rialzarsi spendendo metà del movimento."}},
	}}}
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": reader})
	names := NewDashboardNameIndex(snapshots, nil)
	passages := NewDashboardPassageIndex(snapshots, nil)
	handler := DashboardPreviewHandler(names, passages)
	request := httptest.NewRequest(http.MethodGet, "/dashboard/preview?ref="+url.QueryEscape("/catalog/conditions/5.5e/prono"), nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("preview status=%d body=%s", response.Code, response.Body)
	}
	var payload struct {
		Name     string `json:"name"`
		Kind     string `json:"kind"`
		Facts    string `json:"facts"`
		Heading  string `json:"heading"`
		Match    string `json:"match"`
		At       string `json:"at"`
		Sections any    `json:"sections"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Name != "Prono" || payload.Kind != "Condizione" || payload.Facts != "Condizione Movimento limitato" || payload.Heading != "Prono" || !strings.Contains(payload.Match, "metà del movimento") || payload.At == "" || payload.Sections != nil {
		t.Fatalf("preview payload = %#v; body=%s", payload, response.Body)
	}
}

func TestP10LocatorUsesSectionDigestAcrossRevisions(t *testing.T) {
	section := newPassageSection("/catalog/conditions/5.5e/prono", "Prono", "definition", "Una creatura prona può strisciare oppure rialzarsi.")
	locator := encodePassageLocator("old-revision", section, passageLocator{Start: 4, End: 12})
	var restored DashboardPreview
	if !restorePassage(&restored, []passageSection{section}, section.href, locator) {
		t.Fatal("unchanged passage became unavailable after an unrelated revision change")
	}
	changed := newPassageSection(section.href, section.heading, section.id, "Una creatura prona ora può soltanto strisciare.")
	if restorePassage(&restored, []passageSection{changed}, section.href, locator) {
		t.Fatal("edited passage restored an obsolete byte range")
	}
}

func TestP10EditedPassageReturnsExplicitUnavailableResponse(t *testing.T) {
	makeReader := func(text string) namesSnapshotReader {
		return namesSnapshotReader{items: []catalog.SearchDocument{{ResourceType: "conditions", Slug: "prono", Name: "Prono", Sections: []catalog.SearchSection{{ID: "definition", Heading: "Prono", Text: text}}}}}
	}
	oldSnapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": makeReader("Una creatura prona può strisciare oppure rialzarsi.")})
	passageHandler := DashboardPassagesHandler(NewDashboardPassageIndex(oldSnapshots, nil), "5.5e")
	search := httptest.NewRecorder()
	passageHandler.ServeHTTP(search, httptest.NewRequest(http.MethodGet, "/dashboard/passages?edition=5.5e&q="+url.QueryEscape("creatura prona"), nil))
	var found DashboardPassagesResponse
	if err := json.Unmarshal(search.Body.Bytes(), &found); err != nil || len(found.Items) != 1 {
		t.Fatalf("initial passage=%s err=%v", search.Body, err)
	}
	newSnapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": makeReader("Una creatura prona ora può soltanto strisciare.")})
	handler := DashboardPreviewHandler(NewDashboardNameIndex(newSnapshots, nil), NewDashboardPassageIndex(newSnapshots, nil))
	target := "/dashboard/preview?ref=" + url.QueryEscape(found.Items[0].Href) + "&at=" + url.QueryEscape(found.Items[0].At)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
	var unavailable struct {
		Available bool `json:"available"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &unavailable); err != nil || response.Code != http.StatusGone || unavailable.Available {
		t.Fatalf("edited passage status=%d body=%s err=%v", response.Code, response.Body, err)
	}
}

func TestP10PreviewRestoresASelectionFromAnySection(t *testing.T) {
	reader := namesSnapshotReader{items: []catalog.SearchDocument{{ResourceType: "rules", Slug: "combat", Name: "Combattimento", Sections: []catalog.SearchSection{
		{ID: "a-intro", Heading: "Panoramica", Text: "Regola iniziale."},
		{ID: "z-coverage", Heading: "Copertura", Text: "I gradi di copertura non sono cumulativi."},
	}}}}
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": reader})
	passages := DashboardPassagesHandler(NewDashboardPassageIndex(snapshots, nil), "5.5e")
	search := httptest.NewRecorder()
	passages.ServeHTTP(search, httptest.NewRequest(http.MethodGet, "/dashboard/passages?edition=5.5e&q="+url.QueryEscape("gradi di copertura"), nil))
	var found DashboardPassagesResponse
	if err := json.Unmarshal(search.Body.Bytes(), &found); err != nil || len(found.Items) != 1 {
		t.Fatalf("passage=%s err=%v", search.Body, err)
	}
	handler := DashboardPreviewHandler(NewDashboardNameIndex(snapshots, nil), NewDashboardPassageIndex(snapshots, nil))
	target := "/dashboard/preview?ref=" + url.QueryEscape(found.Items[0].Href) + "&at=" + url.QueryEscape(found.Items[0].At)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
	var preview DashboardPreview
	if err := json.Unmarshal(response.Body.Bytes(), &preview); err != nil || response.Code != http.StatusOK || preview.Heading != "Copertura" || preview.Match != "gradi di copertura" {
		t.Fatalf("second section preview status=%d body=%s err=%v", response.Code, response.Body, err)
	}
}

func TestP10NamedEmbeddedHeadingCanBeSearchedAsItsOriginalMatch(t *testing.T) {
	reader := NewStoreEmbeddedPassages(datastore.NewStore(map[string][]map[string]any{
		"regole": {{"_id": "combattimento", "_source_short": "5.5e", "title": "Combattimento",
			"content": "<p>Prima regola.</p><h2>Copertura</h2><p>I gradi di copertura non sono cumulativi.</p>"}},
	}))
	handler := DashboardPassagesHandler(NewDashboardPassageIndex(nil, reader), "5.5e")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/dashboard/passages?edition=5.5e&q=Copertura", nil))
	var payload DashboardPassagesResponse
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil || len(payload.Items) != 1 || payload.Items[0].Match != "Copertura" || payload.Items[0].After != "\nI gradi di copertura non sono cumulativi." {
		t.Fatalf("embedded heading result=%s err=%v", response.Body, err)
	}
}

func TestP10KnownNameWithoutPassageStillReturnsFacts(t *testing.T) {
	reader := namesSnapshotReader{items: []catalog.SearchDocument{{ResourceType: "equipment-categories", Slug: "armor", Name: "Armature", QuickFacts: []catalog.SearchQuickFact{{Label: "Categoria", Value: "Armature"}}}}}
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": reader})
	handler := DashboardPreviewHandler(NewDashboardNameIndex(snapshots, nil), NewDashboardPassageIndex(snapshots, nil))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/dashboard/preview?ref="+url.QueryEscape("/catalog/equipment-categories/5.5e/armor"), nil))
	var preview DashboardPreview
	if err := json.Unmarshal(response.Body.Bytes(), &preview); err != nil || response.Code != http.StatusOK || preview.Name != "Armature" || preview.Facts != "Categoria Armature" || preview.At != "" {
		t.Fatalf("facts-only preview status=%d body=%s err=%v", response.Code, response.Body, err)
	}
}

func TestP11EntryReturnsFullSafeFragmentAtSelectedAction(t *testing.T) {
	reader := namesSnapshotReader{items: []catalog.SearchDocument{{ResourceType: "monsters", Slug: "goblin-guerriero", Name: "Goblin guerriero", Sections: []catalog.SearchSection{{ID: "bonus-actions/fuga-agile", Heading: "Fuga agile", Text: "Il goblin effettua l'azione di Disimpegno o Nascondersi."}}}}}
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": reader})
	passages := NewDashboardPassageIndex(snapshots, nil)
	search, err := passages.Search(context.Background(), "5.5e", "Fuga agile", "")
	if err != nil || len(search.Items) != 1 {
		t.Fatalf("action search=%#v err=%v", search, err)
	}
	detail := catalog.Detail{ResourceType: "monsters", Slug: "goblin-guerriero", Name: "Goblin guerriero", Complete: true, Fields: map[string]any{
		"armorClass": []any{map[string]any{"value": 15}}, "hitPoints": map[string]any{"value": 10},
		"bonusActions": []any{map[string]any{"name": "Fuga agile", "description": "Il goblin effettua l'azione di Disimpegno o Nascondersi."}},
		"notes":        "<script>alert(1)</script>",
	}}
	handler := http.NewServeMux()
	RegisterDashboardRoutes(handler, snapshots, nil, "5.5e", nil, map[string]CatalogDetailReader{"5.5e": catalogDetailStub{detail: detail}})
	target := "/dashboard/entry?ref=" + url.QueryEscape(search.Items[0].Href) + "&at=" + url.QueryEscape(search.Items[0].At)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, "data-passage") || !strings.Contains(body, "Nascondersi") || !strings.Contains(body, "<dt>CA</dt><dd>15</dd>") || !strings.Contains(body, "<dt>PF</dt><dd>10</dd>") || strings.Contains(body, "<script>") || !strings.Contains(body, "catalog-json") || !strings.Contains(body, "catalog-markdown") || strings.Contains(body, "<html") {
		t.Fatalf("entry fragment status=%d body=%s", response.Code, body)
	}
}

func TestP12EmbeddedRuleEntryKeepsFullCoperturaSection(t *testing.T) {
	store := loadActualSRDStore(t)
	embedded := NewStoreEmbeddedPassages(store)
	sections, _, err := embedded.ListDashboardPassages(context.Background(), "5.5e")
	if err != nil {
		t.Fatal(err)
	}
	var coverage EmbeddedPassageSection
	for _, section := range sections {
		if section.Href == "/srd/regole/5.5e/combattimento" && section.Heading == "Copertura" {
			coverage = section
			break
		}
	}
	if coverage.Text == "" {
		t.Fatal("actual Combattimento source has no Copertura section")
	}
	passageIndex := NewDashboardPassageIndex(nil, embedded)
	found, err := passageIndex.Search(context.Background(), "5.5e", "i gradi non sono cumulativi", "")
	if err != nil || len(found.Items) != 1 || found.Items[0].Heading != "Copertura" {
		t.Fatalf("Copertura passage=%#v err=%v", found.Items, err)
	}
	names := NewDashboardNameIndex(nil, NewStoreEmbeddedNames(store, nil))
	handler := DashboardEntryHandler(names, nil, passageIndex)
	target := "/dashboard/entry?ref=" + url.QueryEscape(coverage.Href) + "&at=" + url.QueryEscape(found.Items[0].At)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, "data-passage") || !strings.Contains(body, "Copertura") || !strings.Contains(normalizePassageText(htmlText(body)), normalizePassageText(coverage.Text)) || !strings.Contains(body, `href="/srd/regole/5.5e/le-sei-caratteristiche"`) || strings.Contains(body, "<html") || strings.Contains(body, "<script>") {
		t.Fatalf("embedded full rule status=%d length=%d body=%s", response.Code, len(body), body)
	}
	withoutSelection := httptest.NewRecorder()
	handler.ServeHTTP(withoutSelection, httptest.NewRequest(http.MethodGet, "/dashboard/entry?ref="+url.QueryEscape(coverage.Href), nil))
	if withoutSelection.Code != http.StatusOK || strings.Contains(withoutSelection.Body.String(), "data-passage") {
		t.Fatalf("entry without locator status=%d contains a passage marker: %s", withoutSelection.Code, withoutSelection.Body)
	}
}

func TestP13EntryRejectsUnknownAndExternalReferencesWithoutFetching(t *testing.T) {
	reader := &countedDetailReader{detail: catalog.Detail{ResourceType: "conditions", Slug: "prono", Name: "Prono", Fields: map[string]any{"description": "test"}, Complete: true}}
	snapshot := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": namesSnapshotReader{items: []catalog.SearchDocument{{ResourceType: "conditions", Slug: "prono", Name: "Prono", Sections: []catalog.SearchSection{{ID: "definition", Heading: "Prono", Text: "Una creatura prona può strisciare."}}}}}})
	mux := http.NewServeMux()
	RegisterDashboardRoutes(mux, snapshot, nil, "5.5e", nil, map[string]CatalogDetailReader{"5.5e": reader})
	for _, ref := range []string{"https://example.com/5.5e/prono", "//example.com/catalog/conditions/5.5e/prono", "/catalog/conditions/5.5e/unknown"} {
		request := httptest.NewRequest(http.MethodGet, "/dashboard/entry?ref="+url.QueryEscape(ref), nil)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != http.StatusNotFound {
			t.Fatalf("reference %q status=%d body=%s", ref, response.Code, response.Body)
		}
	}
	if reader.calls != 0 {
		t.Fatalf("unknown references triggered %d detail reads", reader.calls)
	}
}

func TestP11EntryHighlightsOneMiddlePhraseInTheCompleteDescription(t *testing.T) {
	reader := namesSnapshotReader{items: []catalog.SearchDocument{{ResourceType: "conditions", Slug: "prono", Name: "Prono", Sections: []catalog.SearchSection{{ID: "definition", Heading: "Prono", Text: "Una creatura prona può strisciare oppure rialzarsi."}}}}}
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": reader})
	passages := NewDashboardPassageIndex(snapshots, nil)
	found, err := passages.Search(context.Background(), "5.5e", "strisciare", "")
	if err != nil || len(found.Items) != 1 {
		t.Fatalf("passage search=%#v err=%v", found, err)
	}
	detail := catalog.Detail{ResourceType: "conditions", Slug: "prono", Name: "Prono", Complete: true, Fields: map[string]any{"description": "La condizione ha inizio. Una creatura prona può strisciare oppure rialzarsi. La condizione termina dopo l'azione."}}
	mux := http.NewServeMux()
	RegisterDashboardRoutes(mux, snapshots, nil, "5.5e", nil, map[string]CatalogDetailReader{"5.5e": catalogDetailStub{detail: detail}})
	target := "/dashboard/entry?ref=" + url.QueryEscape(found.Items[0].Href) + "&at=" + url.QueryEscape(found.Items[0].At)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
	body := response.Body.String()
	if response.Code != http.StatusOK || strings.Count(body, "data-passage") != 1 || !strings.Contains(body, "<mark>strisciare</mark>") || !strings.Contains(body, "La condizione termina dopo l&#39;azione.") || strings.Contains(body, "<html") {
		t.Fatalf("middle phrase fragment status=%d body=%s", response.Code, body)
	}
}

func TestP11NestedActionPhraseIsAnchoredInItsOwnField(t *testing.T) {
	reader := namesSnapshotReader{items: []catalog.SearchDocument{{ResourceType: "monsters", Slug: "goblin-guerriero", Name: "Goblin guerriero", Sections: []catalog.SearchSection{{ID: "bonus-actions/fuga-agile", Heading: "Fuga agile", Text: "Il goblin effettua Disimpegno o Nascondersi."}}}}}
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": reader})
	passages := NewDashboardPassageIndex(snapshots, nil)
	revision, sections, err := passages.Sections(context.Background(), "5.5e")
	if err != nil || len(sections) != 1 {
		t.Fatalf("sections=%#v err=%v", sections, err)
	}
	start := strings.Index(sections[0].text, "Disimpegno")
	at := encodePassageLocator(revision, sections[0], passageLocator{Start: start, End: start + len("Disimpegno")})
	detail := catalog.Detail{ResourceType: "monsters", Slug: "goblin-guerriero", Name: "Goblin guerriero", Complete: true, Fields: map[string]any{
		"actions":      []any{map[string]any{"name": "Fendente", "description": "Questo attacco può essere evitato con Disimpegno."}},
		"bonusActions": []any{map[string]any{"name": "Fuga agile", "description": "Il goblin effettua Disimpegno o Nascondersi."}},
	}}
	mux := http.NewServeMux()
	RegisterDashboardRoutes(mux, snapshots, nil, "5.5e", nil, map[string]CatalogDetailReader{"5.5e": catalogDetailStub{detail: detail}})
	target := "/dashboard/entry?ref=" + url.QueryEscape("/catalog/monsters/5.5e/goblin-guerriero") + "&at=" + url.QueryEscape(at)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
	body := response.Body.String()
	if response.Code != http.StatusOK || strings.Count(body, "data-passage") != 1 || strings.Index(body, "Fuga agile") > strings.Index(body, "data-passage") || !strings.Contains(body, "<mark>Disimpegno</mark>") {
		t.Fatalf("nested selection was not scoped to Fuga agile: status=%d body=%s", response.Code, body)
	}
}

func TestPassageFoldWhitespaceAndApostrophesPreservesSourceSpan(t *testing.T) {
	const source = "L’azione\t di\n  prova è completa."
	reader := namesSnapshotReader{items: []catalog.SearchDocument{{ResourceType: "rules", Slug: "combat", Name: "Combattimento", Sections: []catalog.SearchSection{{ID: "definition", Heading: "Definizione", Text: source}}}}}
	handler := catalogPassagesHandler(reader)
	request := httptest.NewRequest(http.MethodGet, "/dashboard/passages?edition=5.5e&q="+url.QueryEscape("l'azione di prova"), nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	var payload DashboardPassagesResponse
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Items) != 1 || payload.Items[0].Match != "L’azione\t di\n  prova" {
		t.Fatalf("folded source span = %#v", payload.Items)
	}
}

func TestPassageHeadingMatchRestoresOnlyTheMatchedSubstring(t *testing.T) {
	reader := namesSnapshotReader{items: []catalog.SearchDocument{{ResourceType: "monsters", Slug: "goblin-guerriero", Name: "Goblin guerriero", Sections: []catalog.SearchSection{{ID: "bonus-actions/fuga-agile", Heading: "Fuga agile", Text: "Il goblin effettua l'azione di Disimpegno o Nascondersi."}}}}}
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": reader})
	passages := NewDashboardPassageIndex(snapshots, nil)
	found, err := passages.Search(context.Background(), "5.5e", "fuga agi", "")
	if err != nil || len(found.Items) != 1 {
		t.Fatalf("heading search=%#v err=%v", found, err)
	}
	item := found.Items[0]
	if item.Heading != "Azione bonus" || item.Before != "" || item.Match != "Fuga agi" || !strings.HasPrefix(item.After, "le") || !strings.Contains(item.After, "Il goblin effettua") {
		t.Fatalf("partial heading match=%#v", item)
	}
	handler := DashboardPreviewHandler(NewDashboardNameIndex(snapshots, nil), passages)
	target := "/dashboard/preview?ref=" + url.QueryEscape(item.Href) + "&at=" + url.QueryEscape(item.At)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
	var restored DashboardPreview
	if err := json.Unmarshal(response.Body.Bytes(), &restored); err != nil || response.Code != http.StatusOK || restored.Match != item.Match || restored.After != item.After || restored.Heading != item.Heading {
		t.Fatalf("restored partial heading status=%d body=%s err=%v", response.Code, response.Body, err)
	}
}

func TestPassageDoesNotSearchSyntheticDescriptionHeadings(t *testing.T) {
	reader := namesSnapshotReader{items: []catalog.SearchDocument{{ResourceType: "rules", Slug: "example", Name: "Regola", Sections: []catalog.SearchSection{{ID: "description", Heading: "Descrizione", Text: "Questa frase parla di un'altra cosa."}}}}}
	handler := catalogPassagesHandler(reader)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/dashboard/passages?edition=5.5e&q=Descrizione", nil))
	var payload DashboardPassagesResponse
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Items) != 0 {
		t.Fatalf("synthetic heading became a passage match: %#v", payload.Items)
	}
}

func TestCatalogPassageAndPreviewExposeOnlyKnownInternalLinks(t *testing.T) {
	const text = "La CD è pari alla metà dei danni subiti. [Incapacitato](/api/2024/conditions/incapacitated) o morto. [Altro](/api/2024/rules/missing). [Esterno](https://example.test/)."
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": namesSnapshotReader{items: []catalog.SearchDocument{
		{ResourceType: "rules", Slug: "glossary-concentration", Name: "Concentrazione", Sections: []catalog.SearchSection{{ID: "description", Text: text}}},
		{ResourceType: "conditions", Slug: "incapacitated", Name: "Incapacitato"},
	}}})
	names := NewDashboardNameIndex(snapshots, nil)
	passages := NewDashboardPassageIndex(snapshots, nil)
	if html := renderCatalogProse(text); !strings.Contains(html, `href="/catalog/conditions/5.5e/incapacitated"`) {
		t.Errorf("missing condition link in article %s", html)
	}
	found, err := passages.Search(context.Background(), "5.5e", "metà dei danni subiti", "")
	if err != nil || len(found.Items) != 1 {
		t.Fatalf("Concentrazione hit=%#v err=%v", found.Items, err)
	}
	containsExpected := func(links []DashboardPreviewLink) bool {
		return len(links) == 1 && links[0].Name == "Incapacitato" && links[0].Href == "/catalog/conditions/5.5e/incapacitated"
	}
	if !containsExpected(found.Items[0].Links) {
		t.Fatalf("passage links = %#v", found.Items[0].Links)
	}
	handler := DashboardPreviewHandler(names, passages)
	target := "/dashboard/preview?ref=" + url.QueryEscape(found.Items[0].Href) + "&at=" + url.QueryEscape(found.Items[0].At)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
	var preview DashboardPreview
	if err := json.Unmarshal(response.Body.Bytes(), &preview); err != nil || response.Code != http.StatusOK || !containsExpected(preview.Links) {
		t.Fatalf("preview links status=%d body=%s err=%v", response.Code, response.Body, err)
	}
}

type countedDetailReader struct {
	detail catalog.Detail
	calls  int
}

func (reader *countedDetailReader) GetDetail(context.Context, string, string, string) (catalog.Detail, error) {
	reader.calls++
	return reader.detail, nil
}

func htmlText(fragment string) string {
	root, err := htmlparser.Parse(strings.NewReader(fragment))
	if err != nil {
		return ""
	}
	var text strings.Builder
	var visit func(*htmlparser.Node)
	visit = func(node *htmlparser.Node) {
		if node.Type == htmlparser.TextNode {
			text.WriteString(node.Data)
		}
		switch node.Data {
		case "p", "li", "tr", "th", "td", "br", "blockquote":
			text.WriteByte(' ')
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(root)
	return text.String()
}

func normalizePassageText(value string) string { return strings.Join(strings.Fields(value), " ") }

func loadActualSRDStore(t *testing.T) *datastore.Store {
	t.Helper()
	linker, err := parsers.NewCrossLinker(jsondata.Files)
	if err != nil {
		t.Fatal(err)
	}
	loader := datastore.NewLoader(jsondata.Files, parsers.NewMarkdownRenderer(linker))
	data, _, err := loader.LoadAll()
	if err != nil {
		t.Fatal(err)
	}
	datastore.EnrichDescriptions(data)
	return datastore.NewStore(data)
}

func TestPassagesUseOnlyDestinationsAvailableInTheNameIndex(t *testing.T) {
	store := datastore.NewStore(map[string][]map[string]any{
		"incantesimi": {
			{"_id": "palla-di-fuoco", "_source_short": "5.5e", "title": "Palla di fuoco", "content": "<p>Una scia di luce.</p>"},
			{"_id": "altra", "_source_short": "5.5e", "title": "Palla di fuoco", "content": "<p>Una scia di luce diversa.</p>"},
		},
	})
	reader := namesSnapshotReader{items: []catalog.SearchDocument{{
		ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco",
		Sections: []catalog.SearchSection{{ID: "description", Text: "Una scia di luce brillante."}},
	}}}
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": reader})
	mux := http.NewServeMux()
	RegisterDashboardRoutes(mux, snapshots, NewStoreEmbeddedNames(store, nil), "5.5e", NewStoreEmbeddedPassages(store), nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/dashboard/passages?q=scia", nil))
	var hits DashboardPassagesResponse
	if err := json.Unmarshal(response.Body.Bytes(), &hits); err != nil {
		t.Fatal(err)
	}
	if len(hits.Items) != 2 || hits.Items[0].Href != "/catalog/spells/5.5e/fireball" || hits.Items[1].Href != "/srd/incantesimi/5.5e/altra" {
		t.Fatalf("want the catalog hit and the unresolved same-name entry, got %s", response.Body)
	}
}

func TestEmbeddedPassagePunctuationFollowsVisibleInlineText(t *testing.T) {
	body := "<p>L’<strong>azione</strong> di <em>Disimpegno</em>.</p>\n<p>Una seconda <a href=\"/voce\">frase</a>!</p>"
	sections := embeddedHTMLSections("/voce", "Regola", "regola", body)
	if len(sections) != 1 || sections[0].Text != "L’azione di Disimpegno. Una seconda frase!" {
		t.Fatalf("reading order and punctuation = %#v", sections)
	}
}

func TestExpandedEmbeddedCardMarksTheSelectedWordsAcrossInlineElements(t *testing.T) {
	store := datastore.NewStore(map[string][]map[string]any{
		"glossario": {{
			"_id": "testo", "_source_short": "5.5e", "title": "Testo",
			"content": "<p>Una prima frase. A ogni turno si perde <strong>metà</strong> dei danni subiti.</p>",
		}},
	})
	embedded := NewStoreEmbeddedPassages(store)
	passages := NewDashboardPassageIndex(nil, embedded)
	hits, err := passages.Search(t.Context(), "5.5e", "meta dei danni subiti", "")
	if err != nil || len(hits.Items) != 1 {
		t.Fatalf("embedded match = %v, %v", hits.Items, err)
	}
	names := NewDashboardNameIndex(nil, NewStoreEmbeddedNames(store, nil))
	handler := DashboardEntryHandler(names, nil, passages)
	request := "/dashboard/entry?ref=" + url.QueryEscape(hits.Items[0].Href) + "&at=" + url.QueryEscape(hits.Items[0].At)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, request, nil))
	body := response.Body.String()
	if strings.Count(body, "data-passage") != 1 || !strings.Contains(body, "si perde <strong><mark data-passage>metà</mark></strong> <mark>dei danni subiti</mark>.") {
		t.Fatalf("the selected words should be the only scroll target: %s", body)
	}
}

func TestPinnedDefinitionRestoresOnlyTheInspectedExcerpt(t *testing.T) {
	reader := namesSnapshotReader{items: []catalog.SearchDocument{{
		ResourceType: "conditions", Slug: "prone", Name: "Prono",
		Sections: []catalog.SearchSection{{ID: "definition", Heading: "Prono", Text: strings.Repeat("Il movimento è limitato. ", 16)}},
	}}}
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": reader})
	handler := DashboardPreviewHandler(NewDashboardNameIndex(snapshots, nil), NewDashboardPassageIndex(snapshots, nil))
	preview := func(at string) DashboardPreview {
		request := httptest.NewRequest(http.MethodGet, "/dashboard/preview?ref=/catalog/conditions/5.5e/prone&at="+url.QueryEscape(at), nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		var p DashboardPreview
		if err := json.Unmarshal(response.Body.Bytes(), &p); err != nil || !p.Available || p.At == "" || p.Match == "" {
			t.Fatalf("preview = %s, error = %v", response.Body, err)
		}
		return p
	}
	opening := preview("")
	saved := preview(opening.At)
	if saved.Match != opening.Match || saved.Before != opening.Before || saved.After != opening.After {
		t.Fatalf("restored extra context %q or %q around pinned definition", saved.Before, saved.After)
	}
}

func TestDashboardReadsMarkdownAsVisibleText(t *testing.T) {
	source := "**Movimento limitato.** Puoi [strisciare](/regole) o *rialzarti*. 2 * 3 = 6."
	reader := namesSnapshotReader{items: []catalog.SearchDocument{{
		ResourceType: "conditions", Slug: "prone", Name: "Prono",
		Sections: []catalog.SearchSection{{ID: "description", Heading: "Prono", Text: source}},
	}}}
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": reader})
	index := NewDashboardPassageIndex(snapshots, nil)
	_, sections, err := index.Sections(context.Background(), "5.5e")
	if err != nil || len(sections) != 1 {
		t.Fatalf("sections: %d, error = %v", len(sections), err)
	}
	const visible = "Movimento limitato. Puoi strisciare o rialzarti. 2 * 3 = 6."
	if sections[0].text != visible {
		t.Fatalf("opening definition = %q", sections[0].text)
	}
	hits, err := index.Search(t.Context(), "5.5e", "puoi strisciare o rialzarti", "")
	if err != nil || len(hits.Items) != 1 {
		t.Fatalf("definition search = %#v, %v", hits.Items, err)
	}
	detail := catalog.Detail{ResourceType: "conditions", Slug: "prone", Name: "Prono", Fields: map[string]any{"description": source}}
	handler := DashboardEntryHandler(NewDashboardNameIndex(snapshots, nil), map[string]CatalogDetailReader{"5.5e": catalogDetailStub{detail: detail}}, index)
	request := "/dashboard/entry?ref=" + url.QueryEscape(hits.Items[0].Href) + "&at=" + url.QueryEscape(hits.Items[0].At)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, request, nil))
	body := response.Body.String()
	if strings.Count(body, "data-passage") != 1 || !strings.Contains(body, `<a href="/regole"><mark>strisciare</mark></a>`) || !strings.Contains(body, "<em><mark>rialzarti</mark></em>") {
		t.Fatalf("selected passage should preserve inline links and formatting: %s", body)
	}
}

func TestP14PreviewCompletesTheSentenceAroundTheMatch(t *testing.T) {
	const ruling = "Quando sei prono, il movimento è limitato. " +
		"Per raggiungere la casella davanti a te puoi strisciare oppure usare una quantità di movimento pari alla metà della tua velocità per rialzarti e quindi porre fine alla condizione."
	const body = ruling + " Una frase successiva spiega gli attacchi."
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": namesSnapshotReader{items: []catalog.SearchDocument{{
		ResourceType: "conditions", Slug: "prone", Name: "Prono",
		Sections: []catalog.SearchSection{{ID: "definition", Heading: "Descrizione", Text: body}},
	}}}})
	passages := NewDashboardPassageIndex(snapshots, nil)
	results, err := passages.Search(context.Background(), "5.5e", "prono", "")
	if err != nil || len(results.Items) != 1 {
		t.Fatalf("Prono results %v, error %v", results, err)
	}
	hit := results.Items[0]
	if got := hit.Before + hit.Match + hit.After; got != ruling || hit.Match != "prono" {
		t.Errorf("passage cut off the ruling or changed its highlight: %q", got)
	}
	handler := DashboardPreviewHandler(NewDashboardNameIndex(snapshots, nil), passages)
	for _, at := range []string{"", hit.At} {
		request := httptest.NewRequest(http.MethodGet, "/dashboard/preview?ref="+url.QueryEscape(hit.Href)+"&at="+url.QueryEscape(at), nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		var preview DashboardPreview
		if err := json.Unmarshal(response.Body.Bytes(), &preview); err != nil {
			t.Fatal(err)
		}
		if got := preview.Before + preview.Match + preview.After; got != ruling {
			t.Errorf("preview did not show the same complete ruling: %q", got)
		}
	}
}

func TestP15LongUnpunctuatedPassageUsesWholeContextWords(t *testing.T) {
	const before, after = "pericolosità ", " risoluzione"
	body := strings.Repeat(before, 12) + "attacco" + strings.Repeat(after, 32)
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": namesSnapshotReader{items: []catalog.SearchDocument{{
		ResourceType: "conditions", Slug: "prova", Name: "Prova",
		Sections: []catalog.SearchSection{{ID: "definition", Heading: "Descrizione", Text: body}},
	}}}})
	passages := NewDashboardPassageIndex(snapshots, nil)
	results, err := passages.Search(context.Background(), "5.5e", "attacco", "")
	if err != nil || len(results.Items) != 1 {
		t.Fatalf("got %v, error %v", results, err)
	}
	hit := results.Items[0]
	if hit.Before != strings.Repeat(before, 80/len(before)) || hit.Match != "attacco" || hit.After != strings.Repeat(after, 80/len(after)) {
		t.Errorf("excerpt split a word: %q, %q, %q", hit.Before, hit.Match, hit.After)
	}
	_, sections, err := passages.Sections(context.Background(), "5.5e")
	var saved DashboardPreview
	if err != nil || !restorePassage(&saved, sections, hit.Href, hit.At) ||
		saved.Before != hit.Before || saved.Match != hit.Match || saved.After != hit.After {
		t.Errorf("restored a different excerpt: %+v, error %v", saved, err)
	}
}
