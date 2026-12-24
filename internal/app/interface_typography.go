package app

import (
	"maps"
	"strconv"
	"strings"
	"unicode"

	"xggit/internal/cmdexec"
	"xggit/internal/workspacesnapshot"
)

var interfaceFontRegions = []struct{ key, label string }{
	{"chrome", "标题栏与标签"},
	{"sidebar", "左侧栏"},
	{"history", "提交列表"},
	{"files", "文件列表"},
	{"detail", "提交详情"},
	{"diff", "Diff 正文"},
	{"source", "源码正文"},
	{"blame", "Blame 正文"},
}

func interfaceFontFields() []string {
	fields := make([]string, 0, 2*len(interfaceFontRegions))
	for _, region := range interfaceFontRegions {
		fields = append(fields, "typeface."+region.key+".family", "typeface."+region.key+".size")
	}
	return fields
}

func (p prefs) regionFont(region, fallback string, size float32) (string, float32) {
	font := p.Typefaces[region]
	if font.Family != "" {
		fallback = font.Family
	}
	if font.Size != 0 {
		size = float32(font.Size)
	}
	return fallback, size
}

func validFontFamily(name string) bool {
	return len(name) <= 128 && strings.IndexFunc(name, unicode.IsControl) == -1
}

func validRegionFontSize(size int) bool { return size == 0 || size >= 9 && size <= 30 }

func normalizeInterfaceFonts(values map[string]workspacesnapshot.AppTypeface) map[string]workspacesnapshot.AppTypeface {
	out := make(map[string]workspacesnapshot.AppTypeface)
	for _, region := range interfaceFontRegions {
		font := values[region.key]
		font.Family = strings.TrimSpace(font.Family)
		if !validFontFamily(font.Family) {
			font.Family = ""
		}
		if !validRegionFontSize(font.Size) {
			font.Size = 0
		}
		if font != (workspacesnapshot.AppTypeface{}) {
			out[region.key] = font
		}
	}
	return out
}

func editInterfaceFont(d *readingPrefs, field cmdexec.FormField) bool {
	region, parameter, ok := strings.Cut(strings.TrimPrefix(field.Name, "typeface."), ".")
	if !ok {
		return false
	}
	value := d.Typefaces[region]
	switch parameter {
	case "family":
		value.Family = strings.TrimSpace(field.Value)
		if !validFontFamily(value.Family) {
			return false
		}
	case "size":
		size, err := strconv.Atoi(field.Value)
		if err != nil || !validRegionFontSize(size) {
			return false
		}
		value.Size = size
	default:
		return false
	}
	if d.Typefaces == nil {
		d.Typefaces = make(map[string]workspacesnapshot.AppTypeface)
	}
	if value == (workspacesnapshot.AppTypeface{}) {
		delete(d.Typefaces, region)
	} else {
		d.Typefaces[region] = value
	}
	return true
}

func cloneInterfaceFonts(values map[string]workspacesnapshot.AppTypeface) map[string]workspacesnapshot.AppTypeface {
	return maps.Clone(values)
}
