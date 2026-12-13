// Package themeedit computes detached theme drafts and persistence candidates.
// It has no UI, filesystem, command runtime, or execution capabilities.
package themeedit

import (
	"fmt"
	"maps"
	"strings"
)

type Definition struct {
	Version int               `json:"version"`
	ID      string            `json:"id,omitempty"`
	Name    string            `json:"name"`
	Base    string            `json:"base"`
	Colors  map[string]string `json:"colors"`
}

type State struct {
	Query          string     `json:"query"`
	ModifiedOnly   bool       `json:"modifiedOnly"`
	ReturnSettings bool       `json:"returnSettings"`
	Open           bool       `json:"open"`
	Preview        bool       `json:"preview"`
	Draft          Definition `json:"draft"`
	Role           string     `json:"role"`
	Hex            string     `json:"hex"`
	Group          string     `json:"group"`
	Error          string     `json:"error,omitempty"`
}

type Role struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Group string `json:"group"`
}

type Palette struct {
	Name     string
	Defaults map[string]string
	Roles    []Role
	Search   map[string]string
}

func Clone(t Definition) Definition {
	t.Colors = maps.Clone(t.Colors)
	if t.Colors == nil {
		t.Colors = map[string]string{}
	}
	return t
}

func CloneState(s State) State { s.Draft = Clone(s.Draft); return s }

func ValidateColor(s string) error {
	if (len(s) != 7 && len(s) != 9) || !strings.HasPrefix(s, "#") {
		return fmt.Errorf("颜色格式须为 #RRGGBB 或 #RRGGBBAA")
	}
	// Six or eight hex digits always fit in 32 bits. Check the exact
	// byte alphabet once without converting the value to a number.
	for i := 1; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return fmt.Errorf("颜色格式须为 #RRGGBB 或 #RRGGBBAA")
		}
	}
	return nil
}

func ColorsDiffer(value, baseline string) bool {
	if ValidateColor(value) != nil || ValidateColor(baseline) != nil {
		return false
	}
	canonical := func(s string) string {
		s = strings.ToLower(s)
		if len(s) == 7 {
			s += "ff"
		}
		return s
	}
	return canonical(value) != canonical(baseline)
}

func Validate(t Definition, palette Palette) error {
	if t.Version != 1 {
		return fmt.Errorf("不支持的主题版本")
	}
	if strings.TrimSpace(t.Name) == "" || len(t.Name) > 120 {
		return fmt.Errorf("主题名称不能为空，最多 120 字节")
	}
	if palette.Defaults == nil {
		return fmt.Errorf("主题基础不存在")
	}
	if len(t.Colors) > len(palette.Defaults) {
		return fmt.Errorf("主题颜色过多")
	}
	for k, value := range t.Colors {
		if _, ok := palette.Defaults[k]; !ok {
			return fmt.Errorf("未知主题颜色：%s", k)
		}
		if err := ValidateColor(value); err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
	}
	return nil
}

func Visible(s State, palette Palette) []Role {
	words := strings.Fields(strings.ToLower(s.Query))
	out := []Role{}
	for _, role := range palette.Roles {
		if len(words) == 0 && role.Group != s.Group {
			continue
		}
		if s.ModifiedOnly && !ColorsDiffer(s.Draft.Colors[role.ID], palette.Defaults[role.ID]) {
			continue
		}
		text := strings.ToLower(role.ID + " " + role.Label + " " + role.Group + " " + palette.Search[role.ID])
		match := true
		for _, word := range words {
			hex := "#" + strings.TrimPrefix(word, "#")
			if (len(hex) == 7 || len(hex) == 9) && ValidateColor(hex) == nil {
				value := s.Draft.Colors[role.ID]
				if strings.EqualFold(value, hex) || ValidateColor(value) == nil && !ColorsDiffer(value, hex) {
					continue
				}
			}
			if !strings.Contains(text, word) {
				match = false
				break
			}
		}
		if match {
			out = append(out, role)
		}
	}
	return out
}
