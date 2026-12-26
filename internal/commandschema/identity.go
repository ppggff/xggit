package commandschema

import (
	"fmt"
	"slices"
	"strings"
)

func ParseChord(s string) (chord string, key string, err error) {
	if s == "" {
		return "", "", nil
	}
	parts := strings.Split(strings.ToLower(strings.TrimSpace(s)), "+")
	if len(parts) != 4 {
		return "", "", fmt.Errorf("快捷键格式为 cmd+alt+shift+字母")
	}
	mods, letter := slices.Clone(parts[:3]), parts[3]
	slices.Sort(mods)
	if strings.Join(mods, "+") != "alt+cmd+shift" || len(letter) != 1 || letter[0] < 'a' || letter[0] > 'z' {
		return "", "", fmt.Errorf("快捷键格式为 cmd+alt+shift+字母")
	}
	if letter == "q" || letter == "v" {
		// The system logs out with Q, and editors paste with V.
		return "", "", fmt.Errorf("此快捷键由系统或编辑器保留")
	}
	return "cmd+alt+shift+" + letter, letter, nil
}

func Identity(s string, max int) bool {
	if s == "" || len(s) > max {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune(".-_:", c)) {
			return false
		}
	}
	return true
}
