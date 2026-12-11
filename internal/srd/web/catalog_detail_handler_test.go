package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
)

type catalogDetailStub struct {
	detail catalog.Detail
}

func (s catalogDetailStub) GetDetail(context.Context, string, string, string) (catalog.Detail, error) {
	return s.detail, nil
}

func TestCatalogDetailRouteRendersAvailableFieldsWithoutFullExports(t *testing.T) {
	stub := catalogDetailStub{detail: catalog.Detail{
		ResourceType: "spells",
		Slug:         "fireball",
		Name:         "Palla di fuoco",
		Fields:       map[string]any{"slug": "fireball", "name": "Palla di fuoco", "range": "45 m", "schoolSlug": "evocation"},
		Complete:     false,
	}}
	mux := http.NewServeMux()
	mux.Handle("GET /catalog/{resource}/{edition}/{slug}", CatalogDetailByEditionHandler(map[string]CatalogDetailReader{"5.5e": stub}, "5.5e"))
	request := httptest.NewRequest(http.MethodGet, "/catalog/spells/5.5e/fireball", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("detail route returned %d: %s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, expected := range []string{"Palla di fuoco", "45 m", "dettaglio completo non è disponibile"} {
		if !strings.Contains(body, expected) {
			t.Errorf("detail page is missing %q", expected)
		}
	}
	if strings.Contains(body, "Copia Markdown") || strings.Contains(body, "Copia JSON") {
		t.Fatal("partial detail advertised full-entry exports")
	}
}
