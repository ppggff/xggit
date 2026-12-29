package tasks

import (
	"strconv"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
)

// Input captures a task generation at the time a control is built.
type Input struct {
	cmdexec.Empty
	Job        string `json:"job,omitempty"`
	Generation string `json:"generation,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}

func Arguments(name string, generation uint64, repository, page string) Input {
	return Input{Job: name, Generation: strconv.FormatUint(generation, 10), Repository: repository, Page: page}
}

// A stale or unmounted slot cannot inherit a newer request fence. Only
// obtain the owner guard after both the generation and the slot match.
func CancelGuard(generation, live uint64, busy bool, registered func() bool, owner func() cmdkernel.Guard) cmdkernel.Guard {
	if !busy || live != generation || !registered() {
		return cmdkernel.Guard{}
	}
	g := owner()
	g.Requests = []cmdkernel.RequestFence{{Lane: "cancel-job", Generation: generation}}
	return g
}

func Fact(name string, generation uint64, execution string, page string, pageScope bool, repository func() string) feature.TaskSummary {
	task := feature.TaskSummary{Name: name, Generation: generation, ExecutionID: execution}
	if pageScope {
		task.Owner = page
	} else if repository != nil {
		task.Owner = repository()
	}
	return task
}

type StopAction uint8

const (
	StopJob StopAction = iota
	StopHistory
	StopHistoryAndFiles
	StopPage
	StopTree
	StopFile
	StopOpening
)

func Cancellation(name string, cascade, page bool) StopAction {
	if cascade && page && (name == "detail" || name == "file" || name == "tree") {
		return StopPage
	}
	switch name {
	case "history":
		if cascade {
			return StopHistoryAndFiles
		}
		return StopHistory
	case "tree":
		return StopTree
	case "detail":
		return StopPage
	case "file":
		return StopFile
	case "open-repository":
		return StopOpening
	default:
		return StopJob
	}
}

// Native component identities are per run. Preserve the shape and field
// order of the previous opaque key. The address text is never a target.
func Identity(run, slot, name, execution string, epoch, page, generation uint64) string {
	return run + ":" + cmdkernel.Key(struct {
		Slot, Name, Execution   string
		Epoch, Page, Generation uint64
	}{slot, name, execution, epoch, page, generation})
}
func Named[T any](name string, refs []T, inspect func(T) (string, bool)) (T, bool) {
	for _, ref := range refs {
		if key, busy := inspect(ref); key == name && busy {
			return ref, true
		}
	}
	var zero T
	return zero, false
}

const RetryNotice = "读取已取消，请刷新重试"
const ReselectNotice = "读取已取消，请重新选择"
const DirectoryNotice = "读取已取消"

type PageStop struct {
	DropMode, Directory, File, KeepIdentity bool
	Notice                                  string
}
type PageJobs struct {
	Kind                     pagekind.Kind
	Mode, Tree, Detail, File bool
}

func FileNotice(kind pagekind.Kind) string {
	if kind == pagekind.Artifact {
		return RetryNotice
	}
	return ""
}
func HistoryNotice(restoring, waiting bool) string {
	if restoring || waiting {
		return RetryNotice
	}
	return ""
}
func (v PageJobs) Stop() PageStop {
	if v.Mode {
		return PageStop{DropMode: true}
	}
	if v.Tree && !v.Detail && !v.File {
		return PageStop{Directory: true}
	}
	if notice := FileNotice(v.Kind); notice != "" || v.File && !v.Detail {
		return PageStop{File: true, Notice: notice}
	}
	if v.Kind.Traits().StandaloneDetail() {
		return PageStop{KeepIdentity: true, Notice: RetryNotice}
	}
	return PageStop{}
}

// A result open owns the file read only on its code search page. Do not
// stop an unrelated file read on the page being left.
func CancelSearchFile(kind pagekind.Kind, busy bool) bool { return busy && kind == pagekind.Search }
