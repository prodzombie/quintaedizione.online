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

// Target resolves both published edition-specific links and the earlier
// unversioned paths still present in generator tables. Some of those entries
// exist only in 2014. An explicit edition is never changed.
func Target(oldPath string) string {
	if to := destinations[oldPath]; to != "" {
		return to
	}
	relative, ok := strings.CutPrefix(oldPath, "/srd/")
	if !ok {
		return ""
	}
	group, slug, ok := strings.Cut(relative, "/")
	if !ok || strings.Contains(slug, "/") {
		return ""
	}
	switch group {
	case "animali":
		group = "mostri"
	case "armi", "armature":
		group = "equipaggiamenti"
	}
	if to := destinations["/srd/"+group+"/5.5e/"+slug]; to != "" {
		return to
	}
	return destinations["/srd/"+group+"/5e/"+slug]
}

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
