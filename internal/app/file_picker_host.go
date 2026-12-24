package app

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
	"unicode/utf8"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/navigationui"
	"xggit/internal/navigationview"
)

type filePickerFrame struct {
	model             navigationview.Snapshot
	owner             *session
	page              *page
	epoch, instance   uint64
	run, scene, token string
}

func (a *App) filePickerScene() string {
	focus := a.navigationFocus()
	return fmt.Sprintf("%s:version-files:%d:%d:%d", a.commandRun(), a.versionFiles.inputSession, focus.repository, focus.page)
}
func (a *App) filePickerExecutionKey() string {
	if owner := a.versionFiles.owner; owner != nil {
		executor, err := a.configuredExecutionForLocation(owner.repo.Location())
		errorKey := ""
		if err != nil {
			errorKey = err.Error()
		}
		return cmdkernel.Key([]any{executor, errorKey})
	}
	return ""
}
func (a *App) filePickerTargetKey() string {
	v := &a.versionFiles
	owner, pageKey := "", ""
	if v.owner != nil {
		owner = fmt.Sprintf("%p:%d", v.owner, v.owner.commandEpoch)
		if p := v.owner.current(); p != nil {
			pageKey = fmt.Sprintf("%p:%d", p, p.commandInstance)
		}
	}
	return cmdkernel.Key([]any{a.commandRun(), a.filePickerScene(), owner, pageKey, v.Common, v.Worktree, v.Source, v.RevisionDraft, v.Query, v.Kind, v.Revision, v.Snapshot, v.readEpoch, a.filePickerExecutionKey()})
}
func (a *App) filePickerProjection(c *ui.Context) filePickerFrame {
	v := &a.versionFiles
	frame := filePickerFrame{owner: v.owner, run: a.commandRun(), scene: a.filePickerScene(), token: a.versionFilesToken()}
	if frame.owner != nil {
		frame.epoch = frame.owner.commandEpoch
		frame.page = frame.owner.current()
		if frame.page != nil {
			frame.instance = frame.page.commandInstance
		}
	}
	f := navigationview.FilePicker{NoRowHover: a.prefs.noListHover("version-files"), Scene: frame.scene, Token: frame.token, TargetKey: a.filePickerTargetKey(), RevisionDraft: v.RevisionDraft, RevisionLifetime: a.textLifetime("version-files/revision"), Query: v.Query, QueryLifetime: a.textLifetime("version-files/query"), Kind: v.Kind, Open: v.Open, Loaded: v.Loaded, Selected: v.Row, Matched: v.Total, PathCount: v.CandidateCount(), ResolvedRevision: v.Revision, CommandsOpen: a.commands.panel.open, FocusQuery: v.focusQuery, FocusRevision: v.focusRevision, FocusSerial: v.focusSerial, Reading: navigationview.Reading{Position: v.position, Version: v.readingVersion}, RevealIndex: v.revealIndex, RevealSerial: v.revealSerial}
	f.Status = localize(c.Locale(), "在版本框按回车，或点击“加载文件”")
	if v.Loaded {
		f.Status = fmt.Sprintf(localize(c.Locale(), "匹配 %d 项，共 %d 个文件"), f.Matched, f.PathCount) + " · " + repoName(v.owner) + " · " + a.short(v.Revision)
	}
	if v.owner != nil {
		f.Loading = v.owner.versionFilesJob.Busy
		f.Error = v.owner.versionFilesJob.Err
		if strings.Contains(f.Error, "Needed a single revision") {
			f.ResolvedRevision = f.Error
			f.Error = fmt.Sprintf(localize(c.Locale(), "找不到版本「%s」，请检查分支、标签或提交号"), v.RevisionDraft)
		}
	}
	if f.Loading {
		f.Status = localize(c.Locale(), "正在读取版本文件…")
	}
	paths := make([]string, len(v.Matches))
	for i, m := range v.Matches {
		paths[i] = m.Item.Path
	}
	hints := distinguishingSuffixes(paths)
	f.Rows = slices.Grow(f.Rows, len(v.Matches))
	for _, m := range v.Matches {
		head, tail := branchNameParts(m.Item.Path)
		row := navigationview.FileRow{Hint: hints[m.Item.Path], Path: m.Item.Path, Key: f.TargetKey + ":" + m.Item.ID, Head: head, Tail: tail}
		split := utf8.RuneCountInString(head)
		for _, i := range m.Highlight {
			if i < split {
				row.HeadMatches = append(row.HeadMatches, i)
			} else {
				row.TailMatches = append(row.TailMatches, i-split)
			}
		}
		f.Rows = append(f.Rows, row)
	}
	presentation := navigationFrame{}
	a.navigationPresentation(c, &presentation, navigationview.Values{FilePicker: f})
	frame.model = presentation.model
	return frame
}
func (a *App) filePickerFrameValid(frame filePickerFrame) bool {
	if a.closing || !a.versionFiles.Open || a.commandRun() != frame.run || a.filePickerScene() != frame.scene || a.versionFiles.owner != frame.owner || a.current() != frame.owner {
		return false
	}
	return frame.owner != nil && frame.owner.commandEpoch == frame.epoch && frame.owner.current() == frame.page && frame.page != nil && frame.page.commandInstance == frame.instance && a.versionFileContext(frame.owner)
}
func (a *App) consumeFilePickerReport(frame filePickerFrame, report navigationui.Report) error {
	v := &a.versionFiles
	f := frame.model.Values().FilePicker
	if !a.filePickerFrameValid(frame) || a.versionFilesToken() != frame.token || report.Scene != frame.scene {
		return fmt.Errorf("版本文件视图已变化")
	}
	if !validNavigationReading(report.Reading, v.readingVersion) {
		return fmt.Errorf("无效版本文件阅读位置")
	}
	for _, input := range report.Inputs {
		if input.Key != "version-files/revision" && input.Key != "version-files/query" {
			return fmt.Errorf("未知版本文件输入")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	if !v.restoreList || v.Loaded {
		v.position = report.Reading.Position
	}
	if report.FocusConsumed != 0 && report.FocusConsumed == v.focusSerial {
		v.focusQuery, v.focusRevision = false, false
	}
	expected := frame.token
	ownPrefix := false
	for _, action := range report.Actions {
		if !a.filePickerFrameValid(frame) || a.versionFilesToken() != expected || action.Scene != frame.scene || action.Token != frame.token {
			return fmt.Errorf("版本文件事件已失效")
		}
		if action.Source != "button" && action.Source != "shortcut" && action.Source != "internal" && action.Source != "menu" {
			return fmt.Errorf("未知版本文件事件来源")
		}
		id := ""
		args := cmdexec.Args{ProjectionToken: expected}
		continued := false
		switch action.Kind {
		case navigationview.Input:
			if action.Name == "revision" {
				id = "navigation.files.configure"
				args.Revision = action.Value
			} else if action.Name == "query" {
				id = "navigation.files.filter"
				args.Query = cmdexec.Text(action.Value)
			} else {
				return fmt.Errorf("未知版本文件字段")
			}
			continued, ownPrefix = true, true
		case navigationview.Category:
			id = "navigation.files.configure"
			args.Kind = action.Value
			continued, ownPrefix = true, true
		case navigationview.Load:
			id = "navigation.files.load"
		case navigationview.Cancel:
			id = "navigation.files.cancel"
		case navigationview.Close:
			id = "navigation.files.close"
		case navigationview.Commands:
			id = "commands.open"
			args = cmdexec.Args{}
		case navigationview.Select:
			id = "navigation.files.select"
			args.Path = action.Target
			if action.Direction != "" {
				delta := 1
				if action.Direction == "previous" {
					delta = -1
				} else if action.Direction != "next" {
					return fmt.Errorf("未知版本文件方向")
				}
				if len(v.Matches) == 0 {
					return nil
				}
				row := (v.Row + delta + len(v.Matches)) % len(v.Matches)
				args.Path = v.Matches[row].Item.Path
			}
			continued, ownPrefix = true, true
		case navigationview.Activate:
			id = "navigation.files.activate"
			args.Path = action.Target
			if args.Path == "" {
				if ownPrefix {
					args.Path = v.Selected
				} else if f.Selected >= 0 && f.Selected < len(f.Rows) {
					args.Path = f.Rows[f.Selected].Path
				}
			}
			if args.Path == "" {
				return nil
			} // valid submission with no effective match is inert

		default:
			return fmt.Errorf("未知版本文件意图")
		}
		// Explicit paths must originate in the frozen frame, except the effective
		// selection produced by this report's own successful query prefix.
		if action.Target != "" {
			found := false
			for _, row := range f.Rows {
				if row.Path == action.Target {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("原版本文件路径已变化")
			}
		}
		raw := cmdexec.EncodeArgs(args)
		if action.Kind == navigationview.Input && action.Name == "revision" {
			raw, _ = json.Marshal(map[string]string{"revision": action.Value, "projectionToken": expected})
		}
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Arguments: raw, Source: action.Source})
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		if !continued || result.Status != "completed" {
			return nil
		}
		expected = a.versionFilesToken()
	}
	return nil
}
func (a *App) captureFilePickerReading() {
	if a.navigationUI == nil {
		return
	}
	v := &a.versionFiles
	reading, ok := a.navigationUI.FilePickerReading(a.filePickerScene())
	if ok && (!v.restoreList || v.Loaded) && validNavigationReading(reading.Reading, v.readingVersion) {
		v.position = reading.Reading.Position
	}
}
func (a *App) versionFilesView(c *ui.Context) {
	if !a.versionFiles.Open {
		return
	}
	if a.navigationUI == nil {
		a.navigationUI = navigationui.New()
	}
	frame := a.filePickerProjection(c)
	report := a.navigationUI.FilePicker(c, frame.model)
	a.navigationFilePickerScene = frame.scene
	if err := a.consumeFilePickerReport(frame, report); err != nil {
		a.error = err.Error()
	}
}
