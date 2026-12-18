package catalog

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSearchResultUsesStableJSONFieldNames(t *testing.T) {
	data, err := json.Marshal(SearchResult{
		ResourceType: "spells",
		Slug:         "palla-di-fuoco",
		ClassSlug:    "mago",
		Name:         "Palla di fuoco",
		Before:       "una palla di ",
		Match:        "fuoco",
		After:        " brillante",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"resource_type"`, `"slug"`, `"class_slug"`, `"name"`, `"excerpt_before"`, `"excerpt_match"`, `"excerpt_after"`} {
		if !strings.Contains(string(data), key) {
			t.Errorf("JSON %s is missing %s", data, key)
		}
	}
}
