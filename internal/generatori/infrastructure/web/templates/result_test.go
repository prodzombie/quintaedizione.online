package templates

import (
	"bytes"
	"strings"
	"testing"

	generatoriData "github.com/emiliopalmerini/quintaedizione-data-ita/data/generatori"
	"github.com/emiliopalmerini/quintaedizione.online/internal/generatori/application"

	"github.com/emiliopalmerini/quintaedizione.online/internal/generatori/domain"
)

func TestResultDoesNotEmitInlineHandlers(t *testing.T) {
	var buf bytes.Buffer
	result := domain.RollResult{
		Entries: []domain.RollEntry{{Value: "Risultato", Link: "/srd/mostri/5.5e/risultato"}},
	}

	if err := Result(result).Render(t.Context(), &buf); err != nil {
		t.Fatalf("render result: %v", err)
	}
	body := buf.String()
	if strings.Contains(body, "onclick=") {
		t.Fatalf("result contains an inline handler: %s", body)
	}
}

func TestGeneratorRendersNativeRollFormAndLiveResult(t *testing.T) {
	var buf bytes.Buffer
	table := domain.Table{ID: "patroni", Name: "Patroni", Die: "1D2", Items: []domain.Item{{Text: "Uno"}, {Text: "Due"}}}

	if err := Generator(table, nil, nil, nil).Render(t.Context(), &buf); err != nil {
		t.Fatalf("render generator: %v", err)
	}
	body := buf.String()
	for _, expected := range []string{
		`action="/generatori/patroni/roll"`,
		`method="post"`,
		`hx-post="/generatori/patroni/roll"`,
		`type="submit"`,
		`id="roll-result"`,
		`role="status"`,
		`aria-live="polite"`,
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("expected generator page to contain %q, got:\n%s", expected, body)
		}
	}
}

func TestMultiColumnTableIsCompleteAndAccessible(t *testing.T) {
	var buf bytes.Buffer
	table := domain.Table{
		ID: "multi", Name: "Tabella multipla",
		Columns: []domain.Column{
			{Name: "Colore", Items: []domain.Item{{Text: "Rosso"}}},
			{Name: "Forma", Items: []domain.Item{{Text: "Cerchio"}, {Text: "Quadrato"}}},
		},
	}

	if err := multiColumnTable(table).Render(t.Context(), &buf); err != nil {
		t.Fatalf("render table: %v", err)
	}
	body := buf.String()
	for _, expected := range []string{
		`class="generator-table-scroll"`,
		`role="region"`,
		`tabindex="0"`,
		`<caption class="sr-only">Tabella multipla</caption>`,
		`<th scope="col">Tiro</th>`,
		`<th scope="row">2</th>`,
		`Quadrato`,
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("expected complete accessible table to contain %q, got:\n%s", expected, body)
		}
	}
}

func TestGeneratorItemsUseCatalogLinksAndArticleFragments(t *testing.T) {
	for old, want := range map[string]string{
		"/srd/mostri/goblin":                           "/catalog/monsters/5e/goblin",
		"/srd/animali/scorpione-gigante":               "/catalog/monsters/5.5e/giant-scorpion",
		"/srd/armi/pugnale":                            "/catalog/equipment/5.5e/dagger",
		"/srd/armature/armatura-di-cuoio":              "/catalog/equipment/5.5e/leather-armor",
		"/srd/oggetti_magici/5e/pozione-di-guarigione": "/catalog/magic-items/5e/potion-of-healing",
		"/srd/oggetti_magici?tipo_oggetto=Arma":        "",
	} {
		var buf bytes.Buffer
		item := domain.Item{Text: "Risultato", Link: old}
		if err := itemContent(item).Render(t.Context(), &buf); err != nil {
			t.Fatal(err)
		}
		if err := Result(domain.RollResult{Entries: []domain.RollEntry{{Value: item.Text, Link: old}}}).Render(t.Context(), &buf); err != nil {
			t.Fatal(err)
		}
		body := buf.String()
		if strings.Contains(body, "/srd") || strings.Contains(body, "roll-result-copy-btn") || strings.Count(body, "Risultato") != 2 {
			t.Errorf("stale generator entry for %s: %s", old, body)
		} else if want != "" && (strings.Count(body, `href="`+want+`"`) != 2 || !strings.Contains(body, `hx-get="/dashboard/entry?ref=`)) {
			t.Errorf("missing link or preview for %s: %s", old, body)
		} else if want == "" && strings.Contains(body, "href=") {
			t.Errorf("retired filter should be text: %s", body)
		}
	}
}

func TestAllGeneratorDetailsAreMapped(t *testing.T) {
	service, err := application.NewService(generatoriData.Files)
	if err != nil {
		t.Fatal(err)
	}
	linked := 0
	for _, table := range service.List() {
		columns := append([]domain.Column{{Items: table.Items}}, table.Columns...)
		for _, column := range columns {
			for _, item := range column.Items {
				if !strings.HasPrefix(item.Link, "/srd/") || strings.Contains(item.Link, "?") {
					continue
				}
				var rendered bytes.Buffer
				if err := itemContent(item).Render(t.Context(), &rendered); err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(rendered.String(), `href="/catalog/`) {
					t.Fatalf("missing destination for %s", item.Link)
				}
				linked++
			}
		}
	}
	if linked == 0 {
		t.Fatal("no generator links checked")
	}
	t.Logf("verified generator details=%d", linked)
}
