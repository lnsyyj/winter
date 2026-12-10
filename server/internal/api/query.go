package api

import (
	"strconv"
	"strings"
)

// buildFilter turns optional filters into a parameterized WHERE clause.
// It returns the clause ("" when no filters) and the ordered argument values.
// Callers append their own limit/offset placeholders after these args.
//
// Keeping this pure makes the index-friendly query construction testable
// without a database, and guarantees no user text is concatenated into SQL.
func buildFilter(filters []filterValue) (string, []any) {
	parts := make([]string, 0, len(filters))
	args := make([]any, 0, len(filters))
	for _, f := range filters {
		if f.value == "" {
			continue
		}
		parts = append(parts, f.column+" = $"+strconv.Itoa(len(args)+1)+f.cast)
		args = append(args, f.value)
	}
	if len(parts) == 0 {
		return "", args
	}
	return "where " + strings.Join(parts, " and "), args
}

type filterValue struct {
	column string // trusted, hardcoded column name
	value  string // untrusted query parameter
	cast   string // optional cast, e.g. "::uuid"
}
