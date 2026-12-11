package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/emiliopalmerini/quintaedizione.online/internal/combattimenti/domain/monster"
	catalogapi "github.com/emiliopalmerini/quintaedizione.online/internal/srd/infrastructure/persistence/catalog"
	"golang.org/x/text/unicode/norm"
)

type MonsterCatalog interface {
	ListMonsters(context.Context) ([]catalogapi.MonsterSummary, error)
	GetMonster(context.Context, string) (*catalogapi.MonsterResource, error)
}

type MonsterReader struct {
	catalogs      map[string]MonsterCatalog
	fallback      monster.Reader
	mu            sync.Mutex
	snapshots     map[string][]monster.Monster
	legacySlugs   map[string]map[string]string
	unresolvedIDs map[string][]string
}

var explicitLegacyMonsterAliases = map[string]map[string]string{
	"5e": {
		"cinghiale-mannaro": "wereboar-human",
		"lupo-mannaro":      "werewolf-human",
		"orso-mannaro":      "werebear-human",
		"tigre-mannara":     "weretiger-human",
		"topo-mannaro":      "wererat-human",
		"vampiro":           "vampire-vampire",
	},
	"5.5e": {
		"cinghiale-mannaro": "wereboar-human",
		"lupo-mannaro":      "werewolf-human",
		"orso-mannaro":      "werebear-human",
		"tigre-mannara":     "weretiger-human",
		"topo-mannaro":      "wererat-human",
		"vampiro":           "vampire-vampire",
	},
}

func NewMonsterReader(catalogs map[string]MonsterCatalog, fallback monster.Reader) *MonsterReader {
	clients := make(map[string]MonsterCatalog, len(catalogs))
	for edition, client := range catalogs {
		clients[edition] = client
	}
	return &MonsterReader{
		catalogs:      clients,
		fallback:      fallback,
		snapshots:     make(map[string][]monster.Monster),
		legacySlugs:   make(map[string]map[string]string),
		unresolvedIDs: make(map[string][]string),
	}
}

func NewEditionAwareMonsterReader(catalogs map[string]MonsterCatalog, fallback monster.Reader) *MonsterReader {
	if !catalogapi.SupportsTypedMonsterCombatStats() {
		return NewMonsterReader(nil, fallback)
	}
	return NewMonsterReader(catalogs, fallback)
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
	if slug := r.legacySlug(source, id); slug != "" {
		for _, item := range items {
			if item.ID == slug {
				item.ID = id
				return item, nil
			}
		}
	}
	if r.fallback != nil {
		return r.fallback.FindByID(ctx, source, id)
	}
	return monster.Monster{}, errors.New("monster: not found")
}

func (r *MonsterReader) CanonicalSlug(ctx context.Context, source, id string) (string, bool, error) {
	if source == "" || id == "" {
		return "", false, errors.New("monster: source and id required")
	}
	client, ok := r.catalogs[source]
	if !ok {
		return "", false, nil
	}
	if _, err := r.snapshot(ctx, source, client); err != nil {
		return "", false, err
	}
	if slug := r.legacySlug(source, id); slug != "" {
		return slug, true, nil
	}
	return "", false, nil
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
		resource, err := client.GetMonster(ctx, summary.Slug)
		if err != nil {
			return nil, fmt.Errorf("get %s monster %q: %w", source, summary.Slug, err)
		}
		if !resource.HasCombatStats {
			if r.fallback == nil {
				return nil, fmt.Errorf("get %s monster %q: typed combat properties unavailable", source, summary.Slug)
			}
			item, found, fallbackErr := r.fallbackBySummary(ctx, source, summary)
			if fallbackErr != nil {
				return nil, fmt.Errorf("get %s monster %q: load embedded fallback: %w", source, summary.Slug, fallbackErr)
			}
			if !found {
				return nil, fmt.Errorf("get %s monster %q: typed combat properties unavailable and embedded record missing", source, summary.Slug)
			}
			items = append(items, item)
			continue
		}
		item := monsterFromTypedResource(source, resource)
		if item.ID == "" {
			item.ID = summary.Slug
		}
		if item.Name == "" {
			item.Name = summary.Name
		}
		items = append(items, item)
	}
	legacySlugs, unresolved, err := r.resolveLegacyIDs(ctx, source, items)
	if err != nil {
		return nil, err
	}
	r.snapshots[source] = items
	r.legacySlugs[source] = legacySlugs
	r.unresolvedIDs[source] = unresolved
	if len(unresolved) > 0 {
		slog.Default().Warn("legacy monster identifiers have no API match; embedded records remain available", "edition", source, "ids", unresolved)
	}
	return items, nil
}

func (r *MonsterReader) fallbackBySummary(ctx context.Context, source string, summary catalogapi.MonsterSummary) (monster.Monster, bool, error) {
	items, err := r.fallback.Search(ctx, monster.SearchQuery{Source: source, Limit: int(^uint(0) >> 1)})
	if err != nil {
		return monster.Monster{}, false, err
	}
	for _, item := range items {
		if item.ID == summary.Slug || normalizeMonsterName(item.Name) == normalizeMonsterName(summary.Name) {
			return item, true, nil
		}
	}
	return monster.Monster{}, false, nil
}

func (r *MonsterReader) resolveLegacyIDs(ctx context.Context, source string, items []monster.Monster) (map[string]string, []string, error) {
	aliases := make(map[string]string)
	if r.fallback == nil {
		return aliases, nil, nil
	}
	legacy, err := r.fallback.Search(ctx, monster.SearchQuery{Source: source, Limit: int(^uint(0) >> 1)})
	if err != nil {
		return nil, nil, fmt.Errorf("load %s legacy monster identities: %w", source, err)
	}
	bySlug := make(map[string]monster.Monster, len(items))
	byName := make(map[string][]string, len(items))
	for _, item := range items {
		bySlug[item.ID] = item
		key := normalizeMonsterName(item.Name)
		byName[key] = append(byName[key], item.ID)
	}
	explicit := explicitLegacyMonsterAliases[source]
	var unresolved []string
	for _, item := range legacy {
		if _, ok := bySlug[item.ID]; ok {
			aliases[item.ID] = item.ID
			continue
		}
		candidates := byName[normalizeMonsterName(item.Name)]
		if len(candidates) == 1 {
			aliases[item.ID] = candidates[0]
			continue
		}
		if slug := explicit[item.ID]; slug != "" {
			if _, ok := bySlug[slug]; ok {
				aliases[item.ID] = slug
				continue
			}
		}
		unresolved = append(unresolved, item.ID)
	}
	sort.Strings(unresolved)
	return aliases, unresolved, nil
}

func (r *MonsterReader) UnresolvedLegacyIDs(source string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.unresolvedIDs[source]...)
}

func (r *MonsterReader) legacySlug(source, id string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.legacySlugs[source][id]
}

func normalizeMonsterName(value string) string {
	var normalized strings.Builder
	for _, char := range norm.NFD.String(strings.ToLower(value)) {
		if unicode.Is(unicode.Mn, char) {
			continue
		}
		if unicode.IsLetter(char) || unicode.IsNumber(char) {
			normalized.WriteRune(char)
		}
	}
	return normalized.String()
}
