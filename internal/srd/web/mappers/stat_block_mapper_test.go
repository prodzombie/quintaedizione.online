package mappers

import (
	"testing"

	"github.com/emiliopalmerini/quintaedizione.online/internal/srd/domain"
)

func TestClassProgressionFeaturesAreOrderedByLevel(t *testing.T) {
	doc := &domain.Document{Fields: map[string]any{"features": []map[string]any{
		{"name": "Privilegio di secondo livello", "level": 2},
		{"name": "Privilegio di primo livello", "level": 1},
		{"name": "Altro privilegio di primo livello", "level": 1},
	}}}
	class := buildClassStatBlock(doc)
	want := []string{"Privilegio di primo livello", "Altro privilegio di primo livello", "Privilegio di secondo livello"}
	if len(class.Progression) != len(want) {
		t.Fatalf("progression has %d features, want %d", len(class.Progression), len(want))
	}
	for index, name := range want {
		if class.Progression[index].Name != name {
			t.Fatalf("progression feature %d = %q, want %q", index, class.Progression[index].Name, name)
		}
	}
}
