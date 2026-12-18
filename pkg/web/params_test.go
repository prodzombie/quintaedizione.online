package web

import (
	"net/http/httptest"
	"testing"
)

func TestParseIntParam(t *testing.T) {
	tests := []struct {
		name       string
		url        string
		key        string
		defaultVal int
		want       int
	}{
		{"present valid", "/test?max_xp=500", "max_xp", 1000, 500},
		{"missing", "/test", "max_xp", 1000, 1000},
		{"empty", "/test?max_xp=", "max_xp", 1000, 1000},
		{"invalid", "/test?max_xp=abc", "max_xp", 1000, 1000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", tt.url, nil)
			got := ParseIntParam(r, tt.key, tt.defaultVal)
			if got != tt.want {
				t.Errorf("ParseIntParam(%q, %d) = %d, want %d", tt.key, tt.defaultVal, got, tt.want)
			}
		})
	}
}

func TestParseTags(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want []string
	}{
		{"empty", "", nil},
		{"single", "dungeon", []string{"dungeon"}},
		{"multiple", "dungeon,forest,cave", []string{"dungeon", "forest", "cave"}},
		{"with spaces", " dungeon , forest ", []string{"dungeon", "forest"}},
		{"trailing comma", "dungeon,", []string{"dungeon"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseTags(tt.raw)
			if len(got) != len(tt.want) {
				t.Errorf("ParseTags(%q) = %v, want %v", tt.raw, got, tt.want)
				return
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("ParseTags(%q)[%d] = %q, want %q", tt.raw, i, got[i], tt.want[i])
				}
			}
		})
	}
}
