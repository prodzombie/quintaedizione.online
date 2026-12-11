package catalog

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/emiliopalmerini/quintaedizione.online/internal/combattimenti/domain/monster"
	catalogapi "github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
)

type MonsterCatalog interface {
	ListMonsters(context.Context) ([]catalogapi.MonsterSummary, error)
	GetDetail(context.Context, string, string, string) (catalogapi.Detail, error)
}

type MonsterReader struct {
	catalogs  map[string]MonsterCatalog
	fallback  monster.Reader
	mu        sync.Mutex
	snapshots map[string][]monster.Monster
}

func NewMonsterReader(catalogs map[string]MonsterCatalog, fallback monster.Reader) *MonsterReader {
	clients := make(map[string]MonsterCatalog, len(catalogs))
	for edition, client := range catalogs {
		clients[edition] = client
	}
	return &MonsterReader{catalogs: clients, fallback: fallback, snapshots: make(map[string][]monster.Monster)}
}

func (r *MonsterReader) Search(ctx context.Context, query monster.SearchQuery) ([]monster.Monster, error) {
	if query.Source == "" {
		return nil, nil
	}
	client, ok := r.catalogs[query.Source]
	if !ok {
		if r.fallback == nil {
			return nil, nil
		}
		return r.fallback.Search(ctx, query)
	}
	items, err := r.snapshot(ctx, query.Source, client)
	if err != nil {
		return nil, err
	}
	needle := strings.ToLower(strings.TrimSpace(query.Query))
	typeFilter := strings.TrimSpace(query.Type)
	filtered := make([]monster.Monster, 0, len(items))
	for _, item := range items {
		if needle != "" && !strings.Contains(strings.ToLower(item.Name), needle) {
			continue
		}
		if typeFilter != "" && !strings.EqualFold(strings.TrimSpace(item.Type), typeFilter) {
			continue
		}
		if query.MinCR > 0 || query.MaxCR > 0 {
			cr, err := monster.ParseCR(item.CR)
			if err != nil || query.MinCR > 0 && cr < query.MinCR || query.MaxCR > 0 && cr > query.MaxCR {
				continue
			}
		}
		filtered = append(filtered, item)
	}
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].XP != filtered[j].XP {
			return filtered[i].XP < filtered[j].XP
		}
		return filtered[i].Name < filtered[j].Name
	})
	limit := query.Limit
	if limit <= 0 {
		limit = 100
	}
	if len(filtered) > limit {
		filtered = filtered[:limit]
	}
	return filtered, nil
}

func (r *MonsterReader) FindByID(ctx context.Context, source, id string) (monster.Monster, error) {
	if source == "" || id == "" {
		return monster.Monster{}, errors.New("monster: source and id required")
	}
	client, ok := r.catalogs[source]
	if !ok {
		if r.fallback == nil {
			return monster.Monster{}, errors.New("monster: not found")
		}
		return r.fallback.FindByID(ctx, source, id)
	}
	items, err := r.snapshot(ctx, source, client)
	if err != nil {
		return monster.Monster{}, err
	}
	for _, item := range items {
		if item.ID == id {
			return item, nil
		}
	}
	if r.fallback != nil {
		return r.fallback.FindByID(ctx, source, id)
	}
	return monster.Monster{}, errors.New("monster: not found")
}

func (r *MonsterReader) Facets(ctx context.Context, source string) (monster.FacetSet, error) {
	if source == "" {
		return monster.FacetSet{}, nil
	}
	items, err := r.Search(ctx, monster.SearchQuery{Source: source, Limit: int(^uint(0) >> 1)})
	if err != nil {
		return monster.FacetSet{}, err
	}
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		if item.Type != "" {
			seen[item.Type] = struct{}{}
		}
	}
	types := make([]string, 0, len(seen))
	for itemType := range seen {
		types = append(types, itemType)
	}
	sort.Strings(types)
	return monster.FacetSet{Types: types}, nil
}

func (r *MonsterReader) snapshot(ctx context.Context, source string, client MonsterCatalog) ([]monster.Monster, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if items, ok := r.snapshots[source]; ok {
		return items, nil
	}
	summaries, err := client.ListMonsters(ctx)
	if err != nil {
		return nil, fmt.Errorf("list %s monsters: %w", source, err)
	}
	items := make([]monster.Monster, 0, len(summaries))
	for _, summary := range summaries {
		detail, err := client.GetDetail(ctx, "monsters", summary.Slug, "")
		if err != nil {
			return nil, fmt.Errorf("get %s monster %q: %w", source, summary.Slug, err)
		}
		item, err := monsterFromDetail(source, summary.Slug, detail)
		if err != nil {
			return nil, fmt.Errorf("map %s monster %q: %w", source, summary.Slug, err)
		}
		if item.Name == "" {
			item.Name = summary.Name
		}
		items = append(items, item)
	}
	r.snapshots[source] = items
	return items, nil
}
