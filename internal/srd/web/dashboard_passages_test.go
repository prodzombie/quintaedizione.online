package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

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
