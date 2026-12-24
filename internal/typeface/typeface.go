// Package typeface is the font that the user chooses for each part of the
// window.
package typeface

import (
	"strconv"
	"strings"
	"unicode"

	"xggit/internal/workspacesnapshot"
)

// Set is the chosen fonts by region. A region that is missing, or an empty
// family or size in it, follows the font of the application.
type Set = map[string]workspacesnapshot.AppTypeface

// Regions are the parts of the window, in the order of the settings.
var Regions = []struct{ Key, Label string }{
	{"chrome", "标题栏与标签"},
	{"sidebar", "左侧栏"},
	{"history", "提交列表"},
	{"files", "文件列表"},
	{"detail", "提交详情"},
	{"diff", "Diff 正文"},
	{"source", "源码正文"},
	{"blame", "Blame 正文"},
}

// Fields are the names under which the settings form edits the fonts.
func Fields() []string {
	fields := make([]string, 0, 2*len(Regions))
	for _, region := range Regions {
		fields = append(fields, "typeface."+region.Key+".family", "typeface."+region.Key+".size")
	}
	return fields
}

// Of is the font of a region.
func Of(set Set, region, family string, size float32) (string, float32) {
	font := set[region]
	if font.Family != "" {
		family = font.Family
	}
	if font.Size != 0 {
		size = float32(font.Size)
	}
	return family, size
}

func validFamily(name string) bool {
	return len(name) <= 128 && strings.IndexFunc(name, unicode.IsControl) == -1
}

func validSize(size int) bool { return size == 0 || size >= 9 && size <= 30 }

// Normalize is a copy without what no region can use.
func Normalize(set Set) Set {
	out := Set{}
	for _, region := range Regions {
		font := set[region.Key]
		font.Family = strings.TrimSpace(font.Family)
		if !validFamily(font.Family) {
			font.Family = ""
		}
		if !validSize(font.Size) {
			font.Size = 0
		}
		if font != (workspacesnapshot.AppTypeface{}) {
			out[region.Key] = font
		}
	}
	return out
}

// Edit writes one field into the set, and reports whether it could.
func Edit(set Set, name, value string) bool {
	region, parameter, _ := strings.Cut(strings.TrimPrefix(name, "typeface."), ".")
	font := set[region]
	switch parameter {
	case "family":
		font.Family = strings.TrimSpace(value)
		if !validFamily(font.Family) {
			return false
		}
	case "size":
		size, err := strconv.Atoi(value)
		if err != nil || !validSize(size) {
			return false
		}
		font.Size = size
	default:
		return false
	}
	if font == (workspacesnapshot.AppTypeface{}) {
		delete(set, region)
	} else {
		set[region] = font
	}
	return true
}
