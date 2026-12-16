// Package patchread interprets the patches Git emits for one selected change.
package patchread

import (
	"bytes"
	"errors"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui/editor"
)

// Parse preserves the original line records, including missing-newline
// markers. Only the reading model joins Git's two halves of a type change.
// The CLI and mutable-reading fingerprints keep the original Git bytes.
func Parse(data []byte, path, status string) (editor.FilePatch, error) {
	parts, err := editor.ParsePatch(string(data))
	if err != nil {
		return editor.FilePatch{}, err
	}
	if len(parts) == 1 && status != "T" {
		return parts[0], nil
	}
	if len(parts) != 2 || status != "T" || path == "" {
		return editor.FilePatch{}, errors.New("补丁与所选文件不一致")
	}
	del, add := parts[0], parts[1]
	// The editor trims unquoted ---/+++ labels at their trailing tab.
	// Recover spaces only when both original Git headers agree exactly.
	if trimmed := strings.TrimRightFunc(path, unicode.IsSpace); trimmed != path && del.OldName == trimmed && add.NewName == trimmed {
		header := []byte("diff --git a/" + path + " b/" + path + "\n")
		if bytes.HasPrefix(data, header) && bytes.Contains(data, append([]byte{'\n'}, header...)) {
			del.OldName, add.NewName = path, path
		}
	}
	if del.OldName != path || del.NewName != "" || add.OldName != "" || add.NewName != path ||
		len(del.OldMode) != 6 || del.NewMode != "" || add.OldMode != "" || len(add.NewMode) != 6 || del.OldMode[:3] == add.NewMode[:3] {
		return editor.FilePatch{}, errors.New("文件类型变更的路径或模式不一致")
	}
	out := editor.FilePatch{OldName: path, NewName: path, OldMode: del.OldMode, NewMode: add.NewMode, Binary: del.Binary || add.Binary}
	if out.Binary {
		return out, nil
	}
	// Deleted and added files have at most one whole-file hunk each.
	// An empty side has no hunk and its range starts at zero.
	var h editor.PatchHunk
	if len(del.Hunks) > 0 {
		old := del.Hunks[0]
		if len(del.Hunks) != 1 || old.OldStart != 1 || old.NewLines != 0 || old.NewStart != 0 {
			return editor.FilePatch{}, errors.New("文件类型变更的删除段不完整")
		}
		h.OldStart, h.OldLines, h.Lines = old.OldStart, old.OldLines, old.Lines
	}
	if len(add.Hunks) > 0 {
		next := add.Hunks[0]
		if len(add.Hunks) != 1 || next.NewStart != 1 || next.OldLines != 0 || next.OldStart != 0 {
			return editor.FilePatch{}, errors.New("文件类型变更的新增段不完整")
		}
		h.NewStart, h.NewLines = next.NewStart, next.NewLines
		h.Lines = append(h.Lines, next.Lines...)
	}
	if len(h.Lines) > 0 {
		out.Hunks = []editor.PatchHunk{h}
	}
	return out, nil
}
