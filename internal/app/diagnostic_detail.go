package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
	"xggit/internal/diagnostic"
	"xggit/internal/readingcontrol"
)

func diagnosticCommand(d *diagnostic.Detail) string {
	if d == nil {
		return ""
	}
	args := append([]string{d.Executable}, d.Args...)
	for i, arg := range args {
		args[i] = "'" + strings.ReplaceAll(arg, "'", "'\\''") + "'"
	}
	return strings.Join(args, " ")
}
func diagnosticPayload(b []byte) string {
	if utf8.Valid(b) {
		var out strings.Builder
		for _, ch := range string(b) {
			if ch < 32 && ch != '\n' && ch != '\r' && ch != '\t' {
				out.WriteString(strconv.QuoteRune(ch))
			} else {
				out.WriteRune(ch)
			}
		}
		return out.String()
	}
	return "[base64]\n" + base64.StdEncoding.EncodeToString(b)
}
func diagnosticDetailText(e diagnostic.Entry) string {
	d := e.Detail
	if d == nil {
		return ""
	}
	var text strings.Builder
	fmt.Fprintf(&text, "%s\n\n#%d @%s · %s · exit=%d\n", diagnosticCommand(d), e.ID, e.Run, e.Result, e.ExitCode)
	if d.Omitted != "" {
		fmt.Fprintf(&text, "Capture omitted: %s\n", d.Omitted)
	}
	fmt.Fprintf(&text, "Command truncated: %t · execution incomplete: %t\n", d.CommandTruncated, d.Incomplete)
	for _, stream := range []struct {
		name string
		data []byte
		seen int64
		cut  bool
	}{{"stdin", d.Stdin, d.InputBytes, d.InputTruncated}, {"stdout", d.Stdout, d.OutputBytes, d.OutputTruncated}, {"stderr", d.Stderr, d.ErrorBytes, d.ErrorTruncated}} {
		fmt.Fprintf(&text, "\n--- %s: captured=%d observed=%d truncated=%t ---\n%s\n", stream.name, len(stream.data), stream.seen, stream.cut, diagnosticPayload(stream.data))
	}
	return text.String()
}
func (a *App) resolveDiagnosticDetail() {
	d := &a.diagnostic
	if !d.detailOpen || d.detailLoaded {
		return
	}
	for _, e := range d.entries {
		if diagnosticKey(e) == diagnosticKey(d.detail) {
			d.detail = diagnostic.CloneEntry(e)
			d.detailTexts = nil
			d.detailNotes = nil
			d.detailLoaded = true
			return
		}
	}
}
func diagnosticSection(e diagnostic.Entry, section string, locale ...string) (text, note string) {
	if section == "命令" {
		return diagnosticCommand(e.Detail), diagnosticSectionNote(e, section, locale...)
	}
	return diagnosticPayload(diagnosticSectionBytes(e, section)), diagnosticSectionNote(e, section, locale...)
}

func diagnosticSectionNote(e diagnostic.Entry, section string, locale ...string) string {
	lang := ""
	if len(locale) > 0 {
		lang = locale[0]
	}
	t := func(s string) string { return localize(lang, s) }
	d := e.Detail
	if d == nil {
		return t("此记录没有详细输出（未采集或已清理）")
	}
	note := ""
	if section == "命令" {
		note = d.Omitted
		if d.CommandTruncated {
			if note != "" {
				note += " · "
			}
			note += t("命令参数已截断")
		}
		if d.Incomplete {
			note += " · " + t("执行未完成，输出可能不完整")
		}
		return strings.Trim(note, " ·")
	}
	var data []byte
	var seen int64
	var cut bool
	switch section {
	case "stdin":
		data, seen, cut = d.Stdin, d.InputBytes, d.InputTruncated
	case "stderr":
		data, seen, cut = d.Stderr, d.ErrorBytes, d.ErrorTruncated
	default:
		data, seen, cut = d.Stdout, d.OutputBytes, d.OutputTruncated
	}
	if len(data) == 0 && seen == 0 && !cut && !d.Incomplete && d.Omitted == "" {
		switch section {
		case "stdin":
			return t("本次命令没有标准输入 · 0 字节")
		case "stdout":
			return t("本次命令没有标准输出 · 0 字节")
		case "stderr":
			return t("本次命令没有标准错误输出 · 0 字节")
		}
	}
	note = fmt.Sprintf(t("已采集 %d / 共观察到 %d 字节"), len(data), seen)
	if cut {
		note += " · " + t("截断")
	}
	if d.Incomplete {
		note += " · " + t("执行未完成，输出可能不完整")
	}
	if d.Omitted != "" {
		note += " · " + d.Omitted
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		note += " · " + t("转义 / Base64")
	}
	return note
}

// The opened record is a fixed snapshot. Cache even the encoding note: checking
// UTF-8/NUL otherwise rescans up to a MiB on every mouse move or scroll frame.
func (a *App) diagnosticNote(locale string) string {
	d := &a.diagnostic
	if d.detailNotes == nil {
		d.detailNotes = map[string]string{}
	}
	key := locale + "/" + d.detailSection
	if note, ok := d.detailNotes[key]; ok {
		return note
	}
	note := diagnosticSectionNote(d.detail, d.detailSection, locale)
	d.detailNotes[key] = note
	return note
}
func diagnosticSectionBytes(e diagnostic.Entry, section string) []byte {
	if e.Detail == nil {
		return nil
	}
	d := e.Detail
	switch section {
	case "命令":
		return []byte(diagnosticCommand(d))
	case "stdin":
		return d.Stdin
	case "stderr":
		return d.Stderr
	default:
		return d.Stdout
	}
}
func diagnosticSectionKey(section string) string {
	if section == "" {
		return "命令"
	}
	return section
}
func (a *App) diagnosticText() *readingcontrol.Text {
	d := &a.diagnostic
	section := diagnosticSectionKey(d.detailSection)
	if d.detailTexts == nil {
		d.detailTexts = map[string]*readingcontrol.Text{}
	}
	if text := d.detailTexts[section]; text != nil {
		return text
	}
	value, _ := diagnosticSection(d.detail, section)
	text := readingcontrol.NewText(value)
	d.detailTexts[section] = text
	return text
}
