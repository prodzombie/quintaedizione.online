package templates

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestLandingPageProvidesSearchWithoutIndex(t *testing.T) {
	var rendered bytes.Buffer
	if err := LandingPage(NativeSearch{}).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render landing page: %v", err)
	}

	html := rendered.String()
	for _, expected := range []string{
		`action="/cerca"`,
		`method="get"`,
		`name="q"`,
		`data-catalog-search`,
		`data-catalog-edition`,
		`minlength="3"`,
		`value="5.5e"`,
		`id="theme-switcher"`,
		`Supporto, crediti e licenze`,
		`Schede fissate`,
	} {
		if !strings.Contains(html, expected) {
			t.Errorf("expected landing page to contain %q", expected)
		}
	}
	for _, removed := range []string{`htmx.min`, `id="page-loading"`, `id="desk-index"`, `id="desk-count"`, `class="desk-tools"`, `href="/srd`, `href="/preparare"`, `href="/giocare"`} {
		if strings.Contains(html, removed) {
			t.Errorf("landing page still contains %q", removed)
		}
	}
}
