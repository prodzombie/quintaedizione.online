package search

func EligibleQuery(query string) bool {
	return len([]rune(query)) >= 3
}
