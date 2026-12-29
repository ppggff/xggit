package detail

import (
	"fmt"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/detailview"
	"xggit/internal/gitread"
	"xggit/internal/historyrow"
	"xggit/internal/pagekind"

	"github.com/egoist/mygo/ui"
)

// LiveDetail holds the current controls and the in-flight job. They can
// differ from the content still being displayed during a slow read.
type LiveDetail struct {
	State                                                      State
	Kind                                                       pagekind.Kind
	OID, Subject, QueryKind, Notice, RestorePath, RestoreError string
	Restoring, Unfinished, Pending, Busy, Notes                bool
	Compact, Listed, HasTable, Visiting, Explicit, Metadata    bool
	Comparison                                                 gitread.Comparison
	SwapBlocked                                                func() bool
	Started                                                    time.Time
}
type DisplayedDetail struct {
	State                                                                              State
	Kind                                                                               pagekind.Kind
	Loading, Previous, OnlyFile, Visiting, Explicit, FilesHidden, DetailBusy, FileBusy bool
	FileError, DetailError, Filter, Scope                                              string
	Selected, Files, Mode, RequestedMode                                               int
	Commit                                                                             gitread.Commit
	Comparison                                                                         gitread.Comparison
	Pair                                                                               func() [2]gitread.Commit
	SwapBlocked                                                                        func() bool
	Counts                                                                             map[string]int
}

// Frame holds the inputs to a single synchronous projection. Presenter
// callbacks and command registration are never retained by its snapshot.
type Frame struct {
	Live                    LiveDetail
	Shown                   DisplayedDetail
	Text, Short, ScopeLabel func(string) string
	Worktree                string
	Starred                 bool
	HashLength              int
	Parts                   []string
	MetadataPanel           string
	Icons                   map[string]*ui.SVG
	DiscussionIcon          ui.Color
	TextFormat              CommitText
	Format                  historyrow.Format
}

// Mount is passed separately so registering controls and reporting a delay
// cannot extend the lifetime of the native frame through projected values.
type Mount struct {
	Control          func(label, icon, id string, args ControlInput, disabled bool) detailview.Control
	RegisterComments func()
	Comments         func() (headerOnly, fit bool)
	After            func(time.Duration)
	MainPage         func() string
}

func PanelAvailable[P any](p *P, restoring bool, supports func(*P) bool) bool {
	return !restoring && supports != nil && supports(p)
}

func (b *Frame) Project(mount Mount, w detailview.Workspace, v detailview.Values, includeCommitInfo bool) (detailview.Workspace, detailview.Snapshot) {
	b.workspace(&w)
	v.HasHistory = w.HasHistory
	b.describe(mount, &v)
	b.compare(mount, &v, includeCommitInfo)
	choices := b.choices(mount, v.Working, v.Disabled)
	menus, parents := b.controls(mount, &v, includeCommitInfo)
	w.CommentsOpen = v.CommentsOpen
	icons, labels := b.labels()
	return w, detailview.New(v, choices, menus, parents, icons, labels)
}
func (b *Frame) workspace(w *detailview.Workspace) {
	p := &b.Live
	w.HasHistory = p.Kind.Traits().List == pagekind.Commits || p.Kind == pagekind.Compare && (p.Visiting || p.Explicit)
	w.DetailsHidden, w.DetailFocus = p.State.Hidden(), p.State.Focused()
	w.CompactHistory = p.Kind == pagekind.Compare && p.Compact && !p.Listed && p.HasTable
	if p.Notice != "" && !(p.Kind == pagekind.Revision && p.Notice == "此页显示目标提交及其祖先；原历史筛选条件已保留。") {
		w.Notice = b.Text(p.Notice)
	}
	if p.Restoring {
		w.Restoring, w.RestorePath, w.RestoreError = true, b.Text("恢复页面：")+p.RestorePath, p.RestoreError
	}
}
func (b *Frame) describe(mount Mount, v *detailview.Values) {
	p, d := &b.Live, &b.Shown
	disabled := p.Pending || d.Loading || p.Unfinished
	co := d.Commit
	v.Disabled, v.Working, v.InfoOpen = disabled, d.Kind == pagekind.Working, p.State.Info()
	v.Empty = d.Kind.Traits().List == pagekind.Commits && co.OID == ""
	v.OID, v.Subject, v.Message = co.OID, co.Subject(), co.Message
	v.Author, v.AuthorEmail = co.Author, co.Identity().Email
	v.AuthorTooltip = b.Format.Person(co)
	v.Date = time.Unix(co.Time, 0).Format("2006-01-02")
	v.DateTooltip = b.Format.Date(co, time.Now())
	if p.Pending && !d.Previous && !p.Busy {
		v.BodyPlaceholder = b.Text("当前目标尚未载入")
	}
	v.Frozen = d.Previous && d.Loading
	// A missing start time is not evidence that the delay has elapsed.
	if v.Frozen && p.Pending && p.Busy && !p.Started.IsZero() {
		if delay := 250*time.Millisecond - time.Since(p.Started); delay > 0 {
			mount.After(delay)
		} else {
			target := p.Subject
			if p.Explicit {
				target = b.Short(p.Comparison.Old) + " → " + b.Short(p.Comparison.New)
			}
			if target == "" {
				target = b.Short(p.OID)
			}
			if target != "" {
				v.PendingLabel = fmt.Sprintf(b.Text("暂显上次内容 · 正在读取 %s"), target)
			}
		}
	}
	if !disabled && !v.Working && d.Commit.OID != "" && d.Mode == 0 && d.RequestedMode == 0 && d.Files == 0 && d.Filter == "" && !d.FilesHidden && !d.State.Hidden() && d.State.Notice() == "此范围没有文件改动" && d.DetailError == "" && !d.DetailBusy && !d.FileBusy && d.FileError == "" {
		v.EmptyChanges = b.Text(d.State.Notice())
		if d.Kind.Traits().List == pagekind.Commits && d.Selected == 1 && len(d.Commit.Parents) <= 1 && !(d.Kind == pagekind.File && d.OnlyFile) && len(d.State.parts) == 0 {
			v.EmptyChanges = b.Text("此提交没有文件变更")
		}
	}
	v.ListOnly = !v.HasHistory && p.State.Hidden() && p.Kind.Traits().Reading
	if v.ListOnly {
		v.InfoOpen = false
	}
	if d.Selected == 2 || d.Kind == pagekind.Compare && !d.Visiting {
		v.Subject = b.Text("版本比较")
	}
}
func (b *Frame) compare(mount Mount, v *detailview.Values, includeCommitInfo bool) {
	p, d := &b.Live, &b.Shown
	control, disabled := mount.Control, v.Disabled
	if d.Explicit {
		v.OID = d.Comparison.New
		commits := d.Pair()
		for i, id := range [2]string{d.Comparison.Old, d.Comparison.New} {
			commit := commits[i]
			side := b.Text([2]string{"旧侧", "新侧"}[i])
			row := detailview.ComparisonRow{Side: side, Hash: b.Short(id), OID: id, Subject: commit.Subject()}
			if commit.OID == "" {
				row.Subject = b.Text("提交信息暂不可用")
			}
			v.Compared[i] = row
			if includeCommitInfo && v.InfoOpen {
				info := b.TextFormat.Info(commit, id)
				if info.Combined && len(info.Author) > 0 {
					if p.QueryKind == "提交者" {
						info.Author = info.Committer
					}
					info.Author[0].Text = b.Text("作者及提交者") + "  "
					info.Committer = nil
				}
				v.ComparedInfo[i] = detailview.ComparisonInfo{Author: commit.Author, Date: time.Unix(commit.Time, 0).Format("2006-01-02"), Title: side + " · " + row.Subject, Parents: commit.Parents, Info: info}
			}
		}
		v.Swap = control("交换比较方向", "", "comparison.swap", ControlInput{}, disabled || p.SwapBlocked())
		v.Swap.Label = "↔"
		if includeCommitInfo && v.InfoOpen {
			label := "展开完整记录"
			if p.Metadata {
				label = "收起完整记录"
			}
			v.Metadata = control(label, "", "layout.panel", ControlInput{Panel: b.MetadataPanel, Visible: cmdexec.Bool(!p.Metadata)}, disabled)
			v.Metadata.Selected = p.Metadata
		}

	} else if includeCommitInfo && v.InfoOpen && v.OID != "" {
		v.CommitInfo = b.TextFormat.Info(d.Commit, d.Commit.OID)
	}
}
