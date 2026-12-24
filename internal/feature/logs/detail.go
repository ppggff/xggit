package logs

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"xggit/internal/diagnostic"
)

func commandLine(d *diagnostic.Detail) string {
	if d == nil {
		return ""
	}
	args := append([]string{d.Executable}, d.Args...)
	for i, arg := range args {
		args[i] = "'" + strings.ReplaceAll(arg, "'", "'\\''") + "'"
	}
	return strings.Join(args, " ")
}
func payload(b []byte) string {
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
func sectionText(e diagnostic.Entry, section string) string {
	if section == "command" {
		return commandLine(e.Detail)
	}
	return payload(sectionBytes(e, section))
}

// sectionNote says how much of a section was kept.
func sectionNote(e diagnostic.Entry, section string, t func(string) string) string {
	d := e.Detail
	if d == nil {
		return t("此记录没有详细输出（未采集或已清理）")
	}
	note := ""
	if section == "command" {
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

// note is kept with the record: finding out how a text is encoded reads up to a
// MiB, which is too much for every frame.
func (l *Engine) note(locale string, t func(string) string) string {
	key := locale + "/" + l.State.section()
	if v, ok := l.record.notes[key]; ok {
		return v
	}
	if l.record.notes == nil {
		l.record.notes = map[string]string{}
	}
	v := sectionNote(l.record.entry, l.State.section(), t)
	l.record.notes[key] = v
	return v
}

func sectionBytes(e diagnostic.Entry, section string) []byte {
	if e.Detail == nil {
		return nil
	}
	d := e.Detail
	switch section {
	case "command":
		return []byte(commandLine(d))
	case "stdin":
		return d.Stdin
	case "stderr":
		return d.Stderr
	default:
		return d.Stdout
	}
}
