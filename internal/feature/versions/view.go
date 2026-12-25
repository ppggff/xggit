package versions

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"xggit/internal/cmdkernel"
	"xggit/internal/navigationui"
	"xggit/internal/navigationview"
	"xggit/internal/pathlabel"
)

// Report is the window as callers of the application see it.
type Report struct {
	Token         string `json:"token"`
	Open          bool   `json:"open"`
	Repository    string `json:"repository"`
	Worktree      string `json:"worktree"`
	Source        string `json:"sourceId"`
	RevisionDraft string `json:"revisionDraft"`
	Revision      string `json:"resolvedRevision"`
	Query         string `json:"query"`
	Kind          string `json:"kind"`
	Selected      string `json:"selectedPath"`
	Loaded        bool   `json:"loaded"`
	Loading       bool   `json:"loading"`
	Error         string `json:"error,omitempty"`
	Snapshot      string `json:"snapshotId"`
	Count         int    `json:"pathCount"`
	Matched       int    `json:"matchedCount"`
	Limit         int    `json:"pathLimit"`
	MaxBytes      int    `json:"pathBytesLimit"`
	Candidates    []File `json:"candidates"`
}

type File struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

func (c *Engine) Report(h Host) Report {
	s := c.State
	out := Report{Token: c.Token(h), Open: s.open, Repository: s.source.Common, Worktree: s.source.Worktree, Source: s.source.Catalog, RevisionDraft: s.draft, Revision: s.revision, Query: s.query, Kind: s.kind, Selected: s.selected, Loaded: s.loaded, Snapshot: s.snapshot, Count: len(s.candidates), Matched: s.total, Limit: pathLimit, MaxBytes: pathBytes, Candidates: []File{}}
	if r, ok := c.owner(h); ok {
		out.Loading, out.Error = r.Slot().Busy, r.Slot().Err
	}
	for _, m := range s.matches {
		out.Candidates = append(out.Candidates, File{m.item.id, m.item.path})
	}
	return out
}

func (c *Engine) scene(h Host) string {
	return fmt.Sprintf("%s:version-files:%d:%s", h.Run(), c.State.session, h.Selection())
}

// Scene identifies the drawn window, or is "" while there is none.
func (c *Engine) Scene(h Host) string {
	if !c.State.open {
		return ""
	}
	return c.scene(h)
}

// target identifies what the rows open.
func (c *Engine) target(h Host) string {
	s := c.State
	access, guard := "", cmdkernel.Guard{}
	if r, ok := c.owner(h); ok {
		access, guard = r.Configuration(), r.Guard()
	}
	return cmdkernel.Key([]any{h.Run(), c.scene(h), s.owner, guard, s.source, s.draft, s.query, s.kind, s.revision, s.snapshot, s.readEpoch, access})
}

// Look is how the application draws every list.
type Look struct {
	Short        func(id string) string
	NoRowHover   bool
	CommandsOpen bool // over the window, so that no field takes the focus
}

// Window draws the window.
func (c *Engine) Window(h Host, t func(string) string, look Look) navigationview.FilePicker {
	s, lifetime := c.State, c.State.Lifetime(h.Run())
	f := navigationview.FilePicker{NoRowHover: look.NoRowHover, Scene: c.scene(h), Token: c.Token(h), TargetKey: c.target(h), RevisionDraft: s.draft, RevisionLifetime: lifetime, Query: s.query, QueryLifetime: lifetime, Kind: s.kind, Open: s.open, Loaded: s.loaded, Selected: s.row, Matched: s.total, PathCount: len(s.candidates), ResolvedRevision: s.revision, CommandsOpen: look.CommandsOpen,
		FocusQuery: s.view.focusQuery, FocusRevision: s.view.focusRevision, FocusSerial: s.view.focusSerial, Reading: navigationview.Reading{Position: s.view.position, Version: s.view.version}, RevealIndex: s.view.revealIndex, RevealSerial: s.view.revealSerial}
	f.Status = t("在版本框按回车，或点击“加载文件”")
	if r, ok := c.owner(h); ok {
		if s.loaded {
			f.Status = fmt.Sprintf(t("匹配 %d 项，共 %d 个文件"), f.Matched, f.PathCount) + " · " + r.Name() + " · " + look.Short(s.revision)
		}
		f.Loading, f.Error = r.Slot().Busy, r.Slot().Err
		if strings.Contains(f.Error, "Needed a single revision") {
			f.ResolvedRevision = f.Error
			f.Error = fmt.Sprintf(t("找不到版本「%s」，请检查分支、标签或提交号"), s.draft)
		}
	}
	if f.Loading {
		f.Status = t("正在读取版本文件…")
	}
	hints := pathlabel.Hints(s.Paths())
	f.Rows = make([]navigationview.FileRow, 0, len(s.matches))
	for _, m := range s.matches {
		head, tail := pathlabel.Split(m.item.path)
		row := navigationview.FileRow{Hint: hints[m.item.path], Path: m.item.path, Key: f.TargetKey + ":" + m.item.id, Head: head, Tail: tail}
		split := utf8.RuneCountInString(head)
		for _, i := range m.highlight {
			if i < split {
				row.HeadMatches = append(row.HeadMatches, i)
			} else {
				row.TailMatches = append(row.TailMatches, i-split)
			}
		}
		f.Rows = append(f.Rows, row)
	}
	return f
}

// The two inputs of the window.
const (
	revisionInput = "version-files/revision"
	queryInput    = "version-files/query"
)

// Check refuses a report about a window that is not there any more.
func (c *Engine) Check(h Host, frame navigationview.FilePicker, report navigationui.Report) error {
	if !c.drawn(h, frame, frame.Token) || report.Scene != frame.Scene {
		return fmt.Errorf("版本文件视图已变化")
	}
	if !report.Reading.Valid(c.State.view.version) {
		return fmt.Errorf("无效版本文件阅读位置")
	}
	for _, input := range report.Inputs {
		if input.Key != revisionInput && input.Key != queryInput {
			return fmt.Errorf("未知版本文件输入")
		}
	}
	return nil
}

// drawn reports whether the frame is of the window as it is, which has the
// token now.
func (c *Engine) drawn(h Host, frame navigationview.FilePicker, token string) bool {
	_, ok := c.current(h)
	return ok && !h.Closing() && c.State.open && c.scene(h) == frame.Scene && c.Token(h) == token
}

// Install takes over where the user is in a frame that has been checked.
func (c *Engine) Install(report navigationui.Report) {
	c.State = c.State.at(report.Reading).focused(report.FocusConsumed)
}

// Order is a command that a control asks for.
type Order struct {
	Command   string
	Arguments Arguments
	// Continues says that what was asked for next in the same frame is meant for
	// the window as this command leaves it.
	Continues bool
}

// Arguments are what a control gives with its command. None of them names a page
// or a repository; the window is of one already.
type Arguments struct {
	Revision *string `json:"revision,omitempty"`
	Query    *string `json:"query,omitempty"`
	Kind     *string `json:"kind,omitempty"`
	Path     *string `json:"path,omitempty"`
	Token    string  `json:"projectionToken,omitempty"`
}

// Order says what a control of the frame asks for. The token is the one that
// the orders before it have left. Without a command there is nothing to do.
func (c *Engine) Order(h Host, frame navigationview.FilePicker, token string, action navigationui.Action) (Order, error) {
	if !c.drawn(h, frame, token) || action.Scene != frame.Scene || action.Token != frame.Token {
		return Order{}, fmt.Errorf("版本文件事件已失效")
	}
	if action.Target != "" && !frameHas(frame, action.Target) {
		return Order{}, fmt.Errorf("原版本文件路径已变化")
	}
	switch action.Kind {
	case navigationview.Input:
		switch action.Name {
		case "revision":
			return Order{configureCommand, Arguments{Revision: &action.Value, Token: token}, true}, nil
		case "query":
			return Order{filterCommand, Arguments{Query: &action.Value, Token: token}, true}, nil
		}
		return Order{}, fmt.Errorf("未知版本文件字段")
	case navigationview.Category:
		return Order{configureCommand, Arguments{Kind: &action.Value, Token: token}, true}, nil
	case navigationview.Load:
		return Order{Command: loadCommand, Arguments: Arguments{Token: token}}, nil
	case navigationview.Cancel:
		return Order{Command: cancelCommand, Arguments: Arguments{Token: token}}, nil
	case navigationview.Close:
		return Order{Command: closeCommand, Arguments: Arguments{Token: token}}, nil
	case navigationview.Commands:
		return Order{Command: "commands.open"}, nil
	case navigationview.Select:
		path, err := c.beside(action)
		if path == "" || err != nil {
			return Order{}, err
		}
		return Order{selectCommand, Arguments{Path: &path, Token: token}, true}, nil
	case navigationview.Activate:
		path := action.Target
		if path == "" && token != frame.Token {
			path = c.State.selected // by the orders before it
		} else if path == "" && frame.Selected >= 0 && frame.Selected < len(frame.Rows) {
			path = frame.Rows[frame.Selected].Path
		}
		if path == "" {
			return Order{}, nil
		}
		return Order{Command: ActivateCommand, Arguments: Arguments{Path: &path, Token: token}}, nil
	}
	return Order{}, fmt.Errorf("未知版本文件意图")
}

func frameHas(frame navigationview.FilePicker, path string) bool {
	for _, row := range frame.Rows {
		if row.Path == path {
			return true
		}
	}
	return false
}

// beside is the file that was pointed at, or the one next to the selected one.
func (c *Engine) beside(action navigationui.Action) (string, error) {
	step := 0
	switch action.Direction {
	case "":
		return action.Target, nil
	case "next":
		step = 1
	case "previous":
		step = -1
	default:
		return "", fmt.Errorf("未知版本文件方向")
	}
	s := c.State
	if len(s.matches) == 0 {
		return "", nil
	}
	return s.matches[(s.row+step+len(s.matches))%len(s.matches)].item.path, nil
}
