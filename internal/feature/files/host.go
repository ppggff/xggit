package files

import (
	"context"
	"errors"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
)

// Host is what the commands need from the application. It is bound to the page a
// command names.
type Host interface {
	feature.ColumnsHost
	// Page is the page as it is now. Its Refused says why its list cannot change.
	Page() Page
	// Token names what is listed, for a client that asks for a row of it.
	Token() string
	List() ListHost
}

// ListHost runs folder reads and installs the resulting list. Column commands
// share the page binding without depending on the folder slot or its reader.
type ListHost interface {
	// Binding is what the folders are read with.
	Binding() (*gitread.Binding, error)
	// Entries reads the revision of the page, for work in the background.
	Entries() Entries
	// Slot runs the reads of folders.
	Slot() *cmdexec.Slot
	Worker(*cmdexec.Execution, *cmdexec.Slot) func(feature.Work)
	// InstallFileList shows another list. The details that are drawn follow it.
	InstallFileList(State)
	// SetFolderRead says which folder is being read, which changes no list.
	SetFolderRead(Reading)
	// ReleaseFileFocus gives the keyboard back to the list.
	ReleaseFileFocus()
}

// Entries reads all paths of a revision, or those in one folder.
type Entries struct {
	Location string
	All      func(context.Context) ([]gitread.File, error)
	Folder   func(ctx context.Context, folder string) ([]gitread.File, error)
}

var (
	errWindow = errors.New("此命令需要应用窗口")
	errRows   = errors.New("目录视图已变化，请重新查询")
	errNoTree = errors.New("请先切换到文件树")
	errNoList = errors.New("当前页面不支持此阅读操作")
)

var (
	ListFact   = cmdkernel.NewFact[filelist.Summary](400, "fileTree")
	FolderFact = cmdkernel.NewFact[FolderSummary](390, "directory")
)

// subject is what a command changes the list of. While it reads, nothing else
// may take over the details of the page.
type subject struct {
	h          Host
	binding    *gitread.Binding
	guard      cmdkernel.Guard
	comparison gitread.Comparison
	mode, side int
	scope      string
	selection  uint64
}

func about(h Host, p Page) subject {
	_, guard := h.Place()
	return subject{h: h, guard: guard, comparison: p.Comparison, mode: p.Mode, side: p.Side, scope: p.Scope, selection: p.Selection}
}

// live is the guard of the page if it still shows the subject.
func (v *subject) live() (Page, cmdkernel.Guard) {
	if v.h == nil {
		return Page{}, cmdkernel.Guard{}
	}
	p := v.h.Page()
	if p.Waiting || v.comparison != p.Comparison || v.mode != p.Mode || v.side != p.Side || v.scope != p.Scope || v.selection != p.Selection {
		return p, cmdkernel.Guard{}
	}
	_, guard := v.h.Place()
	return p, guard
}

func (v *subject) target(facts cmdkernel.Facts) cmdkernel.Target {
	return cmdkernel.Target{Owner: v.guard.Owner, ObjectIDs: []string{v.comparison.Old, v.comparison.New}, Facts: facts}
}

// commit installs a list with what a command says about it, either right away or
// when a read has ended.
type commit func(effects []cmdkernel.Effect, apply func()) error

func (v *subject) now(e *cmdexec.Execution) commit {
	return func(effects []cmdkernel.Effect, apply func()) error {
		_, live := v.live()
		return e.Kernel.CommitGuard(v.guard, live, effects, func() cmdkernel.StateToken {
			apply()
			return v.h.StateToken()
		})
	}
}
