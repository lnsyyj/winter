package task

import "fmt"

// AllowedTypes lists only templates with an end-to-end path implemented.
// This is a security boundary, not a convenience list: submitting a type with
// no handler or Agent template would create a task that can never execute.
// DB CHECK in 0002 keeps the wider 7-type set as a deep-defense backstop;
// the API layer is deliberately stricter. Adding a type requires BOTH a handler
// here and an Agent implementation, plus code review and versioned release.
var AllowedTypes = map[string]bool{
	"cluster.create": true,
}

// ValidStatuses mirrors the SQL CHECK in 0001_business.sql and ADR-25.
var ValidStatuses = map[string]bool{
	"PENDING": true, "RUNNING": true, "RETRYING": true,
	"SUCCEEDED": true, "FAILED": true, "CANCELED": true, "DEAD_LETTER": true,
}

// IsValidStatus reports whether s is a valid task status filter value.
func IsValidStatus(s string) bool {
	return ValidStatuses[s]
}

// ValidateType rejects types outside the implemented whitelist.
func ValidateType(taskType string) error {
	if !AllowedTypes[taskType] {
		return fmt.Errorf("unknown task type %q: no end-to-end implementation; must be a whitelisted template", taskType)
	}
	return nil
}
