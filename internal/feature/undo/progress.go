package undo

// Progress is local to the repository's in-flight undo or redo. Only
// the two stacks are saved. Window callbacks and prepared page references
// remain on the command that owns the execution.
type Progress struct {
	busy       bool
	generation uint64
	notice     string
}

func (p Progress) Busy() bool         { return p.busy }
func (p Progress) Generation() uint64 { return p.generation }
func (p Progress) Notice() string     { return p.notice }
func (p Progress) Begin() Progress {
	p.generation++
	p.busy, p.notice = true, ""
	return p
}

// Moving a stack is a successful publication. Its paired save may still
// fail afterwards, in which case the committed effect must remain visible.
func (p Progress) Moved() Progress {
	p.busy, p.notice = false, ""
	return p
}
func (p Progress) Finished(status string) Progress {
	p.busy = false
	if status != "completed" {
		p.notice = "逆向执行未完成，已发布的实际效果已保留"
	}
	return p
}
func (p Progress) Pushed(accepted bool) Progress {
	p.notice = ""
	if !accepted {
		p.notice = "此操作状态过大，未加入撤销历史"
	}
	return p
}

// Staging a paired checkpoint only needs to know if another push is
// currently allowed. It cannot inherit an execution generation or notice.
func (p Progress) ForCheckpoint() Progress { return Progress{busy: p.busy} }
