package body

import (
	"context"
	"xggit/internal/cmdkernel"
	"xggit/internal/filecontent"
)

type UIFileRequest struct {
	RequestID string `json:"requestId"`
	Path      string `json:"path"`
	Status    string `json:"status"`
}

// LatestSelection scans newest first. Capture the displayed version once,
// and only if this bounded log contains a file command.
func LatestSelection(n int, at func(int) (*Selection, string, string), current func() (Choice, cmdkernel.Guard)) *UIFileRequest {
	var k Choice
	var g cmdkernel.Guard
	captured := false
	for i := n - 1; i >= 0; i-- {
		v, id, status := at(i)
		if v == nil {
			continue
		}
		if !captured {
			k, g = current()
			captured = true
		}
		if path, ok := v.Requested(k, g); ok {
			return &UIFileRequest{RequestID: id, Path: path, Status: status}
		}
	}
	return nil
}

// PrepareRead only snapshots services and rows if the accepted request
// needs a worker. A nil read commits the existing document.
func (v *Selection) PrepareRead(input func(string) SelectionInput) func(context.Context) (filecontent.Selected, error) {
	if v.ready {
		return nil
	}
	return v.SelectionRead(input(v.path))
}

func ClosedFilePage() FilePage {
	return FilePage{Blocked: "目标页面已关闭或不支持此阅读操作"}
}

func (p FilePage) WithAvailability(unavailable bool, err, result string, disabled func() string) FilePage {
	p.Failed = err != "" || result == "input_blocked"
	if unavailable {
		p.Blocked = "仓库暂不可用，请重试"
	} else {
		p.Blocked = disabled()
	}
	return p
}

// KeepExpansion detects an intervening change to the directory view.
func (p Publication) KeepExpansion(current uint64) bool { return p.Expansion != current }
