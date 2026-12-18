package templates

import (
	"strings"
	"testing"

	"github.com/a-h/templ"
)

func TestSiteLayoutUsesTaskOrientedNavigation(t *testing.T) {
	var rendered strings.Builder
	if err := SiteLayout("", "", "", templ.NopComponent).Render(t.Context(), &rendered); err != nil {
		t.Fatalf("render site layout: %v", err)
	}

	html := rendered.String()
	for _, expected := range []string{
		`href="/giocare"`,
		`href="/preparare"`,
		`href="/" class="site-nav-link">Compendio</a>`,
		`>Giocare</a>`,
		`>Preparare</a>`,
		`>Compendio</a>`,
	} {
		if !strings.Contains(html, expected) {
			t.Errorf("expected task-oriented navigation to contain %q", expected)
		}
	}
	if strings.Contains(html, `hx-boost="true"`) || strings.Contains(html, `hx-history-elt`) {
		t.Error("global shell must not mix body-level boosted swaps with content-only history")
	}
	if !strings.Contains(html, `<noscript><style>`) || !strings.Contains(html, `.site-nav-links`) {
		t.Error("layout must keep primary navigation available without JavaScript")
	}
}

func TestSiteLayoutMarksCurrentTaskHub(t *testing.T) {
	var rendered strings.Builder
	if err := SiteLayout("", "", "giocare", templ.NopComponent).Render(t.Context(), &rendered); err != nil {
		t.Fatalf("render site layout: %v", err)
	}
	if !strings.Contains(rendered.String(), `href="/giocare" class="site-nav-link active" aria-current="page"`) {
		t.Error("Giocare link must expose its current-page state")
	}
}

func TestLoadHTMXOnlyForInteractiveTools(t *testing.T) {
	for _, nav := range []string{"dashboard", "preparare", "giocare", "combattimenti", "mappe", "generatori"} {
		var rendered strings.Builder
		if err := SiteLayout("", "", nav, nil).Render(t.Context(), &rendered); err != nil {
			t.Fatal(err)
		}
		want := nav == "combattimenti" || nav == "mappe" || nav == "generatori"
		if got := strings.Contains(rendered.String(), "htmx.min"); got != want {
			t.Errorf("nav %s: HTMX loaded %t, want %t", nav, got, want)
		}
	}
}
