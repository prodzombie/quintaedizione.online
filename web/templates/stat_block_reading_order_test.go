package templates

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/web/models"
)

func TestEmbeddedClassLeadsWithEssentialsAndLevelGainLinks(t *testing.T) {
	class := models.ClassStatBlock{
		HitDie:            "d6",
		ProficienciesHTML: `<p>Nessuna armatura.</p>`,
		Features: []models.ClassFeature{
			{Anchor: "class-feature-0", Name: "Incantesimi", Level: 1, DescriptionHTML: "<p>Testo completo di Incantesimi.</p>"},
			{Anchor: "class-feature-1", Name: "Recupero Arcano", Level: 1, DescriptionHTML: "<p>Testo completo di Recupero Arcano.</p>"},
		},
		Progression: []models.ClassFeature{
			{Anchor: "class-feature-0", Name: "Incantesimi", Level: 1},
			{Anchor: "class-feature-1", Name: "Recupero Arcano", Level: 1},
		},
		DescriptionHTML: `<p>Un mago ottiene i seguenti privilegi di classe.</p>`,
	}
	var rendered bytes.Buffer
	if err := ClassStatBlock(class).Render(context.Background(), &rendered); err != nil {
		t.Fatalf("render embedded class: %v", err)
	}
	html := rendered.String()
	ordered := []string{
		"Dado vita", "d6", "Competenze", "Nessuna armatura.",
		"Progressione della classe", `href="#class-feature-0">Incantesimi`, `href="#class-feature-1">Recupero Arcano`,
		"Un mago ottiene i seguenti privilegi di classe.",
		`id="class-feature-0"`, "Testo completo di Incantesimi.",
	}
	last := -1
	for _, part := range ordered {
		index := strings.Index(html, part)
		if index <= last {
			t.Fatalf("embedded class section %q is missing or out of order: %s", part, html)
		}
		last = index
	}
	if strings.Count(html, "Testo completo di Incantesimi.") != 1 {
		t.Fatal("feature text should appear once after its level table link")
	}
}
