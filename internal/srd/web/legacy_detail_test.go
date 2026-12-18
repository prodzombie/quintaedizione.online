package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRedirectHistoricalDetails(t *testing.T) {
	for path, want := range map[string]string{
		"/srd/glossario/5.5e/concentrazione":                   "/catalog/rules/5.5e/glossary-concentration",
		"/srd/glossario/5.5e/competenza":                       "/catalog/rules/5.5e/glossary-proficiency",
		"/srd/regole/5.5e/competenza":                          "/catalog/rules/5.5e/proficiency",
		"/srd/regole/5e/tiri-salvezza":                         "/catalog/rules/5e/saving-throws",
		"/srd/mostri/5.5e/piovra":                              "/catalog/monsters/5.5e/octopus",
		"/srd/mostri/5e/lupo-mannaro?via=encounter":            "/catalog/monsters/5e/werewolf-human?via=encounter",
		"/srd/oggetti_magici/5e/armastura-demoniaca":           "/catalog/magic-items/5e/demon-armor",
		"/srd/equipaggiamenti/5e/armature-leggere":             "/catalog/equipment-categories/5e/light-armor",
		"/srd/servizi/5.5e/agiato-2-mo-al-giorno":              "/catalog/equipment/5.5e/comfortable",
		"/srd/mostri/5.5e/inesistente":                         "",
		"/srd/regole/5e/inesistente?next=https://example.com/": "",
	} {
		w := httptest.NewRecorder()
		LegacyDetailHandler(w, httptest.NewRequest(http.MethodGet, path, nil))
		status := http.StatusMovedPermanently
		if want == "" {
			status = http.StatusNotFound
		}
		if w.Code != status || w.Header().Get("Location") != want {
			t.Errorf("%s got %d %q, want %d %q", path, w.Code, w.Header().Get("Location"), status, want)
		}
	}
}
