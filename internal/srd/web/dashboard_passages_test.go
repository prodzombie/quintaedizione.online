package web

import (
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/datastore"
	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
)

func TestP01PassagesMatchWithinOneCatalogSection(t *testing.T) {
	reader := namesSnapshotReader{items: []catalog.SearchDocument{{
		ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco",
		Sections: []catalog.SearchSection{
			{ID: "higher-level", Heading: "Ai livelli superiori", Text: "I danni aumentano di 1d6 per ogni livello."},
			{ID: "effect", Heading: "Effetto", Text: "Ogni creatura subisce danni."},
		},
	}}}
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": reader})
	handler := DashboardPassagesHandler(snapshots, "5.5e")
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
	data, err := os.ReadFile("../../../output/glossary.json")
	if err != nil {
		t.Fatal(err)
	}
	var records []struct {
		ID         string `json:"id"`
		Term       string `json:"term"`
		Definition string `json:"definition"`
	}
	if err := json.Unmarshal(data, &records); err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	for _, record := range records {
		if record.ID == "concentrazione" {
			document = map[string]any{"_id": record.ID, "_source_short": "5.5e", "title": record.Term, "content": "<p>" + html.EscapeString(record.Definition) + "</p>"}
			break
		}
	}
	if document == nil {
		t.Fatal("actual glossary source has no Concentrazione entry")
	}
	store := datastore.NewStore(map[string][]map[string]any{"glossario": {document}})
	embedded := NewStoreEmbeddedPassages(store)
	snapshots := catalog.NewSearchSnapshots(map[string]catalog.SearchDocumentReader{"5.5e": namesSnapshotReader{items: nil}})
	handler := DashboardPassagesHandler(snapshots, "5.5e", embedded)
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
