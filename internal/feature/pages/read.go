package pages

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

// Host resolves the requested owner before the feature reads any facts.
// Current is the target of an availability query, which never starts work.
type Host interface {
	feature.Host
	Current() Source
	Read(Request) (feature.Intent[Host], error)
}

type Request struct {
	Command string
	Owner   cmdexec.Address
	Prepare func(Source) (Step, error)
}

// Step is bound to a single execution. The upper layer applies it after
// checking the source and handing off any pending collaboration input.
type Step struct {
	LeavesPage   bool
	SwitchesTree bool
	Apply        func(Destination) error
}

// Source combines observations from the current content with preparations
// that must use other features (artifacts, commit messages and saved queries).
type Source interface {
	Conditions() Conditions
	WorkingTree() gitread.Capability
	RetryBlocked() string
	RetryGuard() error
	Locations() Locations
	CaptureArtifact(target string) error
	CaptureMessage() error
	CaptureRecord(id string) error
}

// Locations resolves versioned inputs against this particular repository.
type Locations interface {
	Worktree(path string) bool
	Stash(name string) string
	File(history bool, revision, path string) (string, string)
	CurrentRevision() string
	Match(path, line string) error
}

type Conditions struct {
	RestoreUnfinished, RestorePending, Reading, Covered bool
	DetailPending, Module                               bool
	CurrentPath, EmptyTree                              string
	Search, History, HistoryRow, Marked, Pair, Regexp   bool
}

// Destination receives only prepared, operation-specific values. It is
// supplied at application time, never to an availability or preparation step.
type Destination interface {
	Working()
	Worktree(path string)
	Reload(retry bool) error
	File(revision, path string, blame bool)
	Code(query string, regexp bool)
	Match(path, line string) error
	Stash(revision string)
	Module(revision, path string)
	Pin()
	Artifact(kind string) error
	Results()
	Replay()
}

func waiting() error            { return fmt.Errorf("请等待读取完成") }
func unavailableVersion() error { return fmt.Errorf("请选择已提交的文件版本") }

func workingUnavailable(h Host, _ feature.Question) string {
	capability := h.Current().WorkingTree()
	if !capability.Available {
		return capability.Reason
	}
	return ""
}
func working(h Host, r cmdexec.Address) (feature.Intent[Host], error) {
	return h.Read(Working(r))
}
func Working(owner cmdexec.Address) Request {
	return Request{Command: "workspace.open", Owner: owner, Prepare: func(s Source) (Step, error) {
		c := s.WorkingTree()
		if !c.Available {
			return Step{}, &gitread.UnsupportedError{Capability: gitread.CapWorkingTree, Reason: c.Reason}
		}
		return Step{LeavesPage: true, Apply: func(d Destination) error { d.Working(); return nil }}, nil
	}}
}

type worktreeRequest struct {
	cmdexec.Address
	Path string `json:"path,omitempty"`
}

func activateWorktree(h Host, r worktreeRequest) (feature.Intent[Host], error) {
	return h.Read(Worktree(r.Address, r.Path))
}
func Worktree(owner cmdexec.Address, path string) Request {
	return Request{Command: "worktree.activate", Owner: owner, Prepare: func(s Source) (Step, error) {
		if s.Conditions().RestoreUnfinished {
			return Step{}, fmt.Errorf("请等待页面恢复完成")
		}
		if !s.Locations().Worktree(path) {
			return Step{}, fmt.Errorf("工作区已不存在：%s", path)
		}
		return Step{SwitchesTree: true, Apply: func(d Destination) error { d.Worktree(path); return nil }}, nil
	}}
}
func refresh(h Host, r cmdexec.Address) (feature.Intent[Host], error) {
	return h.Read(Request{Command: "page.refresh", Owner: r, Prepare: func(Source) (Step, error) {
		return Step{Apply: func(d Destination) error { return d.Reload(false) }}, nil
	}})
}
func retryUnavailable(h Host, _ feature.Question) string {
	if h.Current().Conditions().Covered {
		return "请先关闭当前面板"
	}
	return h.Current().RetryBlocked()
}
func retry(h Host, r cmdexec.Address) (feature.Intent[Host], error) {
	return h.Read(Request{Command: "page.query.retry", Owner: r, Prepare: func(s Source) (Step, error) {
		if err := s.RetryGuard(); err != nil {
			return Step{}, err
		}
		if reason := s.RetryBlocked(); reason != "" {
			return Step{}, fmt.Errorf("%s", reason)
		}
		return Step{Apply: func(d Destination) error { return d.Reload(true) }}, nil
	}})
}

// LeavesOrigin covers explicit, resolved reading routes only. Background
// refresh, discovery and catalog maintenance never acquire this barrier.
func (step Step) LeavesOrigin(activate bool, route, mode string, canMove func(int) bool, awayFromMain func() bool) bool {
	if !activate {
		return false
	}
	if step.LeavesPage {
		return true
	}
	switch route {
	case "todo.open", "history.related.open":
		return true
	case "identity.search":
		return mode == "new"
	case "navigation.back":
		return canMove(-1)
	case "navigation.forward":
		return canMove(1)
	case "history.main":
		return awayFromMain()
	}
	return false
}
