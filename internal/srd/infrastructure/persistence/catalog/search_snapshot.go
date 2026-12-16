package catalog

import (
	"context"
	"fmt"
	"sync"
)

type SearchDocumentReader interface {
	ListSearchDocuments(context.Context) ([]SearchDocument, string, error)
}

type SearchDocumentSnapshot struct {
	Revision string
	Items    []SearchDocument
}

type SearchSnapshots struct {
	mu      sync.Mutex
	readers map[string]SearchDocumentReader
	ready   map[string]SearchDocumentSnapshot
}

func NewSearchSnapshots(readers map[string]SearchDocumentReader) *SearchSnapshots {
	return &SearchSnapshots{readers: readers, ready: make(map[string]SearchDocumentSnapshot)}
}

func (s *SearchSnapshots) Read(ctx context.Context, edition string) (SearchDocumentSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if snapshot, ok := s.ready[edition]; ok {
		return cloneSearchSnapshot(snapshot), nil
	}
	reader, ok := s.readers[edition]
	if !ok || reader == nil {
		return SearchDocumentSnapshot{}, fmt.Errorf("catalog edition %q is unavailable", edition)
	}
	items, revision, err := reader.ListSearchDocuments(ctx)
	if err != nil {
		return SearchDocumentSnapshot{}, err
	}
	if revision == "" {
		return SearchDocumentSnapshot{}, fmt.Errorf("catalog edition %q returned an empty revision", edition)
	}
	snapshot := SearchDocumentSnapshot{Revision: revision, Items: items}
	s.ready[edition] = cloneSearchSnapshot(snapshot)
	return cloneSearchSnapshot(snapshot), nil
}

func cloneSearchSnapshot(snapshot SearchDocumentSnapshot) SearchDocumentSnapshot {
	snapshot.Items = append([]SearchDocument(nil), snapshot.Items...)
	return snapshot
}
