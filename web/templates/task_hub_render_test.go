package templates

import (
	"bytes"
	"strings"
	"testing"

	"github.com/a-h/templ"
)

func TestTaskHubsExposeCanonicalDestinations(t *testing.T) {
	tests := []struct {
		name      string
		component templ.Component
		expected  []string
	}{
		{"giocare", GiocarePage(), []string{"Giocare", "/catalog/rules/5.5e/create-your-character", "/catalog/rules/5.5e/combat", "/catalog/rules/5.5e/actions"}},
		{"preparare", PrepararePage(), []string{"Preparare", "/combattimenti", "/mappe", "/generatori"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var rendered bytes.Buffer
			if err := tt.component.Render(t.Context(), &rendered); err != nil {
				t.Fatalf("render hub: %v", err)
			}
			if strings.Contains(rendered.String(), `href="/srd`) {
				t.Error("hub still exposes retired SRD navigation")
			}
			for _, expected := range tt.expected {
				if !strings.Contains(rendered.String(), expected) {
					t.Errorf("expected hub to contain %q", expected)
				}
			}
		})
	}
}
