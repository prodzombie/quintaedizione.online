package web

import (
	"context"
	"strings"
	"testing"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
	"github.com/emiliopalmerini/quintaedizione.online/web/templates"
)

// Inspect the article a DM can read, excluding the two hidden copies for export.
func visibleArticle(t *testing.T, kind string, fields map[string]any) string {
	t.Helper()
	data := catalogDetailPageData(catalog.Detail{
		ResourceType: kind, Name: "Prova", Slug: "prova", Complete: true, Fields: fields,
	}, "5.5e")
	var article strings.Builder
	if err := templates.CatalogArticle(data).Render(context.Background(), &article); err != nil {
		t.Fatal(err)
	}
	visible, _, _ := strings.Cut(article.String(), "<pre ")
	return visible
}

func TestMonsterCombatKeepsAlternateArmorAndMovementBesideTheNumbers(t *testing.T) {
	article := visibleArticle(t, "monsters", map[string]any{
		"type": "fey", "size": "Small", "subtype": "goblinoide", "alignment": "neutrale",
		"armorClass": []any{
			map[string]any{"value": 15, "type": "natural"},
			map[string]any{"value": 11, "condition": map[string]any{"name": "Prono", "slug": "prone"}},
		},
		"hitPoints": map[string]any{"value": 10, "dice": "3d6"},
		"speed":     map[string]any{"walk": "9 m", "swim": "12 m"}, "challengeRating": 0.25,
		"actions": []any{map[string]any{"name": "Morso"}},
	})
	assertReadingOrder(t, article, []string{
		"Fatato", "goblinoide", "Piccola", "neutrale", "catalog-stats",
		">15<", ">10<", ">9 m<", ">1/4<", "CA 11", "/catalog/conditions/5.5e/prone", "3d6", "Nuotare", "12 m", "Morso",
	})
	for _, value := range []string{"Fatato", "Piccola", "Prono", "12 m"} {
		if strings.Count(article, value) != 1 {
			t.Errorf("expected %q exactly once in %s", value, article)
		}
	}
}
