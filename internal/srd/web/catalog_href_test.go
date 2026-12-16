package web

import "testing"

func TestS04SubclassHrefKeepsItsParentClass(t *testing.T) {
	href := catalogHref("5.5e", "subclasses", "path-of-the-berserker", "barbarian")
	if href != "/catalog/subclasses/5.5e/path-of-the-berserker?class_slug=barbarian" {
		t.Fatalf("subclass href = %q", href)
	}
}
