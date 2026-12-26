package sidebar

import (
	"strings"
)

func EffectiveCursor(rows []Row, requested string) string {
	if index := CursorIndex(rows, requested); index >= 0 {
		return RowKey(rows[index])
	}
	return ""
}

func RowKey(r Row) string {
	return r.Group + ":" + r.Kind + ":" + r.Target + ":" + r.Path
}

// Compare the same key without formatting a temporary string per row.
// Match entire fields so names and paths containing colons remain valid.
func KeyMatches(r Row, key string) bool {
	if len(key) != len(r.Group)+len(r.Kind)+len(r.Target)+len(r.Path)+3 {
		return false
	}
	for _, field := range [...]string{r.Group, r.Kind, r.Target} {
		if !strings.HasPrefix(key, field) || key[len(field)] != ':' {
			return false
		}
		key = key[len(field)+1:]
	}
	return key == r.Path
}

func CursorIndex(rows []Row, key string) int {
	if key == "" || len(rows) == 0 {
		return -1
	}
	for i, row := range rows {
		if KeyMatches(row, key) {
			return i
		}
	}
	return 0
}
