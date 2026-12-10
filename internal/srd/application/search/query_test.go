package search

import "testing"

func TestEligibleQueryCountsUnicodeCodePoints(t *testing.T) {
	tests := []struct {
		query string
		want  bool
	}{
		{query: "fu", want: false},
		{query: "fuo", want: true},
		{query: "è", want: false},
		{query: "èa", want: false},
		{query: "èac", want: true},
	}

	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			if got := EligibleQuery(tt.query); got != tt.want {
				t.Errorf("EligibleQuery(%q) = %t, want %t", tt.query, got, tt.want)
			}
		})
	}
}
