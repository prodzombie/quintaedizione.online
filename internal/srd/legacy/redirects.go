// Package legacy preserves published detail URLs and saved references after
// retirement of the embedded SRD. No title lookup or live API call is needed.
package legacy

import (
	_ "embed"
	"iter"
	"maps"
	"strings"
)

// Each row contains an old path, its verified destination and, only when it
// differs from the current title, the original searchable name.
//
//go:embed redirects.tsv
var table string

var destinations, titles = load()

func load() (map[string]string, map[string]string) {
	targets, aliases := map[string]string{}, map[string]string{}
	for row := range strings.SplitSeq(strings.TrimSpace(table), "\n") {
		from, rest, ok := strings.Cut(row, "\t")
		to, title, _ := strings.Cut(rest, "\t")
		if !ok || !strings.HasPrefix(from, "/srd/") || !strings.HasPrefix(to, "/catalog/") || targets[from] != "" {
			panic("invalid or duplicate historical path: " + from)
		}
		targets[from] = to
		if title != "" {
			aliases[to] = title
		}
	}
	return targets, aliases
}

func Target(oldPath string) string { return destinations[oldPath] }

func Paths() iter.Seq[string] { return maps.Keys(destinations) }

func Title(catalogPath string) string { return titles[catalogPath] }

// MonsterSlug accepts both old encounter IDs and current API slugs.
func MonsterSlug(edition, id string) string {
	path := Target("/srd/mostri/" + edition + "/" + id)
	if slug, ok := strings.CutPrefix(path, "/catalog/monsters/"+edition+"/"); ok {
		return slug
	}
	return id
}
