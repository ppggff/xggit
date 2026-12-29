package app

// Cross-feature coordination. Bind a file selection to the displayed rows, hand off editing
// and start its guarded read.

import (
	"context"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/body"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
)

// File selection coordinates the file list, reading page, collaboration input
// and the active task. The document feature owns admission and source checks.
func fileChoice(p *page, f readingSelectionFence) body.Choice {
	return body.Choice{ReadingTarget: p.ReadingTarget(), Mode: p.Mode(), Full: p.fileBody.Full(), Selection: f.Revision, Result: f.Result}
}
func (h bodyHost) FilePage(path string) body.FilePage {
	a, s, p := h.a, h.owner, h.page
	if s == nil || !readingPage(p) {
		return body.ClosedFilePage()
	}
	f := a.captureReadingSelection(s, p)
	v := body.FilePage{Choice: fileChoice(p, f), Repo: p.repo, Guard: a.liveOpenPageGuard(s, p), Document: p.bodyDocumentVersion, Expansion: p.files.OpenRevision(), Current: p.CurrentPath(), Busy: p.fileJob.Busy, Tree: p.files.Directory() != nil}
	if path != "" {
		_, v.Known = p.files.Known(path)
	}
	return v.WithAvailability(s.unavailable.Present(), p.fileJob.Err, p.fileJob.Result, func() string { return detailConditions(p).Disabled("file.select") })
}
func (h bodyHost) HandoffFileInput() error { return h.a.handoffCollaborationInput(h.owner, h.page) }
func (h bodyHost) BindFile() (*gitread.Binding, error) {
	return h.a.bindingForTask(h.a.executionForLocation(h.page.repo.Location()))
}
func (h bodyHost) BeginFile(e *cmdexec.Execution, v *body.Selection) error {
	a, s, p := h.a, h.owner, h.page
	if a.current() == s && s.current() == p {
		a.cancelKeyboardTransfer()
	}
	read := v.PrepareRead(func(path string) body.SelectionInput {
		chosen, _ := p.files.Known(path)
		input := body.SelectionInput{Reader: a.fileReader(), File: chosen, Blobs: s.mergeChanges.BlobHint(p.repo, p.Comparison(), chosen)}
		if d := p.files.Directory(); d != nil {
			input.Tree = true
			input.Folders = d.Folders()
		}

		return input
	})
	if read == nil {
		return h.commitFileSelection(e, nil)
	}
	p.installPendingDetail(p.detail.DropReading())
	binding := e.Kernel.Binding
	resources := taskResources{binding: binding, executor: binding.Executor(), sourceID: e.Kernel.Guard.Owner.SourceID}
	a.runTask(e, a.commands.activeTask, &p.fileJob, p.repo.Location(), "select-file", resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		result, err := read(ctx)
		if err != nil {
			return nil, err
		}
		return func() {
			if err := h.commitFileSelection(e, &result); err != nil {
				e.Fail("publication_failed", err.Error())
			}
		}, nil
	})
	return nil
}
func (h bodyHost) commitFileSelection(e *cmdexec.Execution, result *filecontent.Selected) error {
	a, p := h.a, h.page
	if e == nil || cmdexec.ValueOf[body.Selection](e) == nil || a.commands.active != e {
		return fmt.Errorf("文件选择缺少原执行")
	}
	task := a.commands.activeTask
	valid := task != nil && task.Execution == e && task.Slot == &p.fileJob && task.Generation == p.fileJob.Seq && a.taskBinding == e.Kernel.Binding
	tree := p.files.Directory()
	publication, err := cmdexec.ValueOf[body.Selection](e).CheckSelection(e.Kernel.Result.Target, e.Kernel.Binding, p.CurrentPath(), result, task != nil, valid, tree != nil && tree.Key() == treeKey(p))
	if err != nil {
		return err
	}
	if result != nil && !a.allowCommentPublication(h.owner, p) {
		return nil
	}
	swap := func() cmdkernel.StateToken {
		if result != nil {
			p.installFilesState(p.files.WithSelectedFolders(result.Selection.Dirs, p.Mode() == 1, p.listedFiles))
			if !publication.KeepExpansion(p.files.OpenRevision()) {
				setFileIdentity(p, result.Selection.File)
			} else {
				p.captureFilesComponentPose()
				installFileIdentity(p, result.Selection.File)
			}
			a.installFileContent(p, result.Content)
			rememberDetail(p)
		}
		p.installDetailState(p.info.WithHidden(false))
		return a.uiStateToken()
	}
	if task != nil {
		return task.Kernel.Commit(a.typedTaskGuard(e, task.Slot, task.Generation), publication.Effects, swap)
	}
	return e.Kernel.Commit(publication.Guard, publication.Effects, swap)
}

type UIFileRequest = body.UIFileRequest

func (a *App) fileRequestState(s *session, p *page) *UIFileRequest {
	if s == nil || p == nil {
		return nil
	}
	return body.LatestSelection(a.commands.Len(), func(i int) (*body.Selection, string, string) {
		e := a.commands.Execution(a.commands.RequestID(i))
		if e == nil {
			return nil, "", ""
		}
		v := cmdexec.ValueOf[body.Selection](e)
		if v == nil {
			return nil, "", ""
		}
		return v, e.Result.RequestID, e.Kernel.Result.Status
	}, func() (body.Choice, cmdkernel.Guard) {
		f := a.captureReadingSelection(s, p)
		return fileChoice(p, f), f.Guard
	})
}
