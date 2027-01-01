package domain

import "strings"

const DefaultRunID = "default"

// NormalizeRunID returns DefaultRunID when id is empty or whitespace.
func NormalizeRunID(id string) string {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return DefaultRunID
	}
	return trimmed
}
