package catalog

import (
	"context"
	"testing"
)

type snapshotSource struct {
	calls    int
	revision string
	items    []SearchDocument
}

func (s *snapshotSource) ListSearchDocuments(context.Context) ([]SearchDocument, string, error) {
	s.calls++
	return s.items, s.revision, nil
}

func TestS03SnapshotIsReadOncePerEdition(t *testing.T) {
	oldEdition := &snapshotSource{revision: "rev-2014", items: []SearchDocument{{Slug: "fireball", Name: "Palla di fuoco"}}}
	newEdition := &snapshotSource{revision: "rev-2024", items: []SearchDocument{{Slug: "fireball", Name: "Palla di fuoco"}}}
	snapshots := NewSearchSnapshots(map[string]SearchDocumentReader{"5e": oldEdition, "5.5e": newEdition})

	first, err := snapshots.Read(context.Background(), "5.5e")
	if err != nil {
		t.Fatal(err)
	}
	second, err := snapshots.Read(context.Background(), "5.5e")
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := snapshots.Read(context.Background(), "5e")
	if err != nil {
		t.Fatal(err)
	}
	if oldEdition.calls != 1 || newEdition.calls != 1 || first.Revision != second.Revision || first.Revision != "rev-2024" || legacy.Revision != "rev-2014" {
		t.Fatalf("calls 5e=%d 5.5e=%d revisions=%q/%q/%q", oldEdition.calls, newEdition.calls, first.Revision, second.Revision, legacy.Revision)
	}
}
