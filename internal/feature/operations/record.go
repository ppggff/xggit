package operations

import (
	"encoding/json"
	"strconv"
	"strings"

	"xggit/internal/gitread"
	"xggit/internal/operation"
	"xggit/internal/pagekind"
)

// Snapshot is what a record keeps about the application before and after a
// command: inputs and identities, never content. P describes the page.
type Snapshot[P any] struct {
	Version              int
	Repository, Worktree string
	RepositoryOpen       bool
	ActivePage           int
	PageID               string
	Page                 *P `json:",omitempty"`
	AppliedQuery         gitread.Query
	Included, Hidden     []string
	Stars                []Favorite
	Complete             bool
}

// Favorite is a commit, a reference or a file that the user has marked.
type Favorite struct{ Kind, Target, Label, Path string }

// Name is how the history shows it.
func (f Favorite) Name() string {
	if f.Label != "" {
		return f.Label
	}
	return f.place()
}

func (f Favorite) place() string { return strings.TrimSpace(f.Target + " " + f.Path) }

// page is the part of a recorded page that the history shows.
type page struct {
	Title       string
	Kind        pagekind.Kind
	Query       gitread.Query
	Commit      string
	Comparison  gitread.Comparison
	CurrentPath string
}

type snapshot = Snapshot[page]

// TaskKey names a task of a record. Runs of the application count their own.
func TaskKey(t operation.Task) string { return t.Run + "/" + strconv.FormatUint(t.ID, 10) }

// target is what the operation was about. A snapshot also holds favorites,
// conditions and drafts that have nothing to do with it.
func target(r operation.Record) string {
	if r.Command != nil && r.Command.ID == "favorite.set" {
		var args struct{ Name, Target, Path string }
		if json.Unmarshal(r.Command.Arguments, &args) == nil {
			if name := (Favorite{Label: args.Name, Target: args.Target, Path: args.Path}).Name(); name != "" {
				return name
			}
		}
	}
	if r.Target == "" && len(r.After) > 0 {
		var s snapshot
		if json.Unmarshal(r.After, &s) == nil && s.Page != nil {
			if s.Page.Commit != "" {
				return s.Page.Commit
			}
			return s.Page.Title
		}
	}
	return r.Target
}

func searched(r operation.Record, text Text) string {
	return strings.ToLower(strings.Join([]string{Kind(r.Kind, text), target(r), r.Repository, Status(r.Status, text)}, "\n"))
}

// Describe lists what a snapshot says, one thing on a line.
func Describe(data json.RawMessage, text Text) string {
	if len(data) == 0 {
		return text("没有状态快照")
	}
	var state snapshot
	if json.Unmarshal(data, &state) != nil {
		return text("状态快照不可读")
	}
	var lines []string
	add := func(line string) { lines = append(lines, line) }
	if state.Worktree != "" && !state.RepositoryOpen {
		add(text("仓库已关闭"))
	}
	if state.Worktree != "" {
		add(state.Worktree)
	}
	if v := state.Page; v != nil {
		title, kind := v.Kind.Title(v.Title, text), text(v.Kind.Traits().Name)
		if title != kind {
			title = kind + " · " + title
		}
		add(title)
		if v.Comparison.New != "" && v.Comparison.Old != "" {
			add(gitread.Short(v.Comparison.Old) + " → " + gitread.Short(v.Comparison.New))
		} else if v.Commit != "" {
			add(gitread.Short(v.Commit))
		}
		if v.CurrentPath != "" {
			add(v.CurrentPath)
		}
		if v.Query.Text != "" {
			add(text(gitread.SearchKindLabel(v.Query.Kind)) + ": " + v.Query.RecordedLabel())
		}
		for _, f := range v.Query.Filters {
			add(f.Label(text))
		}
	}
	if len(state.Included) > 0 {
		add(text("显示引用：") + strings.Join(state.Included, ", "))
	}
	if len(state.Hidden) > 0 {
		add(text("隐藏引用：") + strings.Join(state.Hidden, ", "))
	}
	if !state.Complete {
		add(text("此状态仅保存了部分参数"))
	}
	return strings.Join(lines, "\n")
}

// Before and After describe the state around an operation. What a command did
// to a favorite is taken from its receipts, because the snapshot may leave
// favorites out.
func Before(r operation.Record, text Text) string { return around(r, true, text) }
func After(r operation.Record, text Text) string  { return around(r, false, text) }

func around(r operation.Record, before bool, text Text) string {
	data := r.After
	if before {
		data = r.Before
	}
	mark := map[bool]string{true: "已收藏", false: "未收藏"}
	if r.Command != nil && r.Command.ID == "favorite.set" {
		if present, ok := favoriteReceipt(r.Receipts, before); ok {
			return text(mark[present])
		}
	}
	if r.Command == nil && strings.HasPrefix(r.Kind, "favorite") {
		var state snapshot
		if json.Unmarshal(data, &state) == nil {
			for _, f := range state.Stars {
				if f.place() == strings.TrimSpace(r.Target) {
					return text(mark[true])
				}
			}
			if state.Complete {
				return text(mark[false])
			}
			return text("收藏状态未完整保留")
		}
	}
	return Describe(data, text)
}

// favoriteReceipt is whether the favorite was there before the first effect, or
// after the last one.
func favoriteReceipt(h *operation.ReceiptHistory, before bool) (present, ok bool) {
	if h == nil {
		return false, false
	}
	for _, receipt := range h.Items {
		for _, effect := range receipt.Effects {
			if effect.Kind != "favorite.applied" {
				continue
			}
			payload := effect.After
			if before {
				payload = effect.Before
			}
			var target struct {
				Favorite *struct {
					Present bool `json:"present"`
				} `json:"favorite"`
			}
			if json.Unmarshal(payload, &target) == nil && target.Favorite != nil && (!ok || !before) {
				present, ok = target.Favorite.Present, true
			}
		}
	}
	return present, ok
}
