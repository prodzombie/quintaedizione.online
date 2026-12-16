package web

import "testing"

func TestS05EmbeddedGlossaryHrefUsesExistingDestination(t *testing.T) {
	href := embeddedHref("glossario", "5.5e", "concentrazione")
	if href != "/srd/glossario/5.5e/concentrazione" {
		t.Fatalf("embedded href = %q", href)
	}
}

func TestS08UnverifiedSameTitleNamesKeepSeparateHrefs(t *testing.T) {
	first := catalogHref("5.5e", "spells", "unresolved-one", "")
	second := catalogHref("5.5e", "spells", "unresolved-two", "")
	if first == "" || second == "" || first == second {
		t.Fatalf("unverified references collapsed: %q and %q", first, second)
	}
}

func TestS04SubclassHrefKeepsItsParentClass(t *testing.T) {
	href := catalogHref("5.5e", "subclasses", "path-of-the-berserker", "barbarian")
	if href != "/catalog/subclasses/5.5e/path-of-the-berserker?class_slug=barbarian" {
		t.Fatalf("subclass href = %q", href)
	}
}
