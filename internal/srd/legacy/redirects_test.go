package legacy

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestAllHistoricalDetailsHaveOneDestination(t *testing.T) {
	// Hash the sorted original paths, including their final newline. This
	// inventory was captured from the embedded data before removing it.
	const inventory = "e23ad7fbe0129a73b18076a26a3e7341de482ace4d482bdc197ddd8125dc8aae"
	paths := slices.Sorted(maps.Keys(destinations))
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(paths, "\n")+"\n")))
	if len(paths) != 2099 || sum != inventory {
		t.Fatalf("old detail inventory changed, paths %d, digest %s", len(paths), sum)
	}
	seen := map[string]string{}
	for _, path := range paths {
		to := Target(path)
		src, dst := strings.Split(path, "/"), strings.Split(to, "/")
		if len(dst) != 5 || dst[1] != "catalog" || dst[3] != src[3] || dst[4] == "" || strings.ContainsAny(to, "?#") {
			t.Errorf("%s has invalid redirect %q", path, to)
		}
		if first, used := seen[to]; used {
			t.Errorf("%s and %s both lead to %s", first, path, to)
		}
		seen[to] = path
	}
}
