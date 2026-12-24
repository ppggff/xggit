package app

import "xggit/internal/cmdexec"

import "xggit/internal/cmdkernel"

import "fmt"

type workspaceFocusIntent struct {
	before, after presentationSummary
	key, identity string
	stored        *prefs
}

// This is a mounted native target, independent of layout and caret geometry.
// A pending request for an old document cannot focus a replacement on a later frame.
func (a *App) workspaceFocusIdentity(target, key string) string {
	s := a.current()
	if s == nil || s.repo == nil {
		return ""
	}
	p := s.current()
	value := struct {
		Key, Source, Page, Document string
		Epoch, Incarnation          uint64
	}{Key: key, Source: s.repo.Identity(), Epoch: s.commandEpoch}
	if target != "sidebar" && target != "sidebar-filter" {
		if p == nil {
			return ""
		}
		value.Page, value.Incarnation = p.id, p.commandInstance
		if target == "content" {
			doc := struct {
				Document     string
				File, Detail uint64
				Preview      int
			}{Document: a.fileBodyDocumentIdentity(p), File: p.fileJob.Seq, Detail: p.detailJob.Seq, Preview: p.preview}
			value.Document = cmdkernel.Key(doc)
		}
		if target == "search-context" {
			value.Document = cmdkernel.Key(struct {
				Row, File string
				Seq       uint64
			}{fmt.Sprint(p.matchRow), p.currentPath, p.searchReading.job.Seq})
		}
	}
	return cmdkernel.Key(value)
}

func (a *App) prepareWorkspaceFocus(v *readLifecycleIntent) (*workspaceFocusIntent, error) {
	if v == nil || v.owner == nil || v.origin == nil || v.owner != a.current() || v.origin != v.owner.current() {
		return nil, fmt.Errorf("焦点目标不是当前可见页面")
	}
	key, err := a.workspaceFocusKey(v.args.Target)
	if err != nil {
		return nil, err
	}
	p := v.origin
	before := presentationSummary{Kind: "focus-request", Field: a.keyboard.pending, Value: a.keyboard.pendingTarget, Serial: a.keyboard.serial, Visible: !a.sidebarHidden(), DetailsVisible: !p.detailsHidden, FilesVisible: !p.filesHidden, Focused: p.detailFocus}
	after := before
	after.Field, after.Value, after.Serial = key, v.args.Target, before.Serial+1
	plan := &workspaceFocusIntent{before: before, key: key, identity: a.workspaceFocusIdentity(v.args.Target, key)}
	switch v.args.Target {
	case "sidebar", "sidebar-filter":
		after.Visible, after.Focused = true, false
		if a.prefs.SidebarHidden {
			candidate := a.prefs
			candidate.SidebarHidden = false
			plan.stored = &candidate
		}
	case "history", "history-search":
		after.Focused = false
		after.Visible = !a.prefs.SidebarHidden
	case "files", "file-filter", "content":
		after.DetailsVisible = true
		if v.args.Target != "content" {
			after.FilesVisible = true
		}
	}
	plan.after = after
	return plan, nil
}

func (a *App) applyWorkspaceFocus(e *cmdexec.Execution, v *readLifecycleIntent) error {
	if e == nil || e.Kernel == nil || lifecycleOf(e) != v || a.commands.active != e || !e.Kernel.Running() {
		return fmt.Errorf("焦点请求缺少原执行")
	}
	plan, p := v.focusRequest, v.origin
	if plan == nil || a.closing || v.owner != a.current() || p == nil || p != v.owner.current() || !v.guard.Matches(a.liveOpenPageGuard(v.owner, p)) {
		return fmt.Errorf("焦点目标已变化，请重新选择")
	}
	key, err := a.workspaceFocusKey(v.args.Target)
	if err != nil || key != plan.key || a.workspaceFocusIdentity(v.args.Target, key) != plan.identity {
		return fmt.Errorf("焦点目标已变化，请重新选择")
	}
	if plan.stored != nil {
		if err := a.persistPrefs(*plan.stored); err != nil {
			return fmt.Errorf("保存设置失败：%w", err)
		}
	}
	if !a.publishReadModel(e, "focus.requested", cmdkernel.Target{Facts: cmdkernel.Facts{presentationFact.Of(&plan.before)}}, cmdkernel.Target{Facts: cmdkernel.Facts{presentationFact.Of(&plan.after)}}, func() {
		if plan.stored != nil {
			a.prefs = *plan.stored
		}
		p.detailsHidden, p.filesHidden, p.detailFocus = !plan.after.DetailsVisible, !plan.after.FilesVisible, plan.after.Focused
		a.keyboard.pending, a.keyboard.pendingTarget, a.keyboard.pendingIdentity = plan.key, v.args.Target, plan.identity
		a.keyboard.serial, a.keyboard.err = plan.after.Serial, ""
		if a.resume != nil {
			a.resume.restoreFocus = ""
		}
	}) {
		return fmt.Errorf("焦点请求已失效")
	}
	a.coordinatePanelClose(e, "commands")
	return nil
}
