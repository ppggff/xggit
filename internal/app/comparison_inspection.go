package app

import (
	"fmt"

	"xggit/internal/gitread"
	"xggit/internal/workspacesnapshot"
)

// Inspecting a row takes over the detail pane. The list and workspace
// checkpoint continue to use the original comparison.
type comparisonInspection struct {
	saved     savedPage
	commit    gitread.Commit
	endpoints [2]gitread.Commit
	oldPath   string
}

func (p *page) comparisonListPair() (gitread.Comparison, [2]gitread.Commit, bool) {
	if view := p.comparisonInspection; view != nil {
		return p.persistentTarget().comparison, view.endpoints, true
	}
	return p.comparison, p.comparisonCommitPair(), p.explicitCommitComparison()
}

func (p *page) comparisonListFile() (string, string) {
	if view := p.comparisonInspection; view != nil {
		return view.saved.CurrentPath, view.oldPath
	}
	return p.currentPath, p.file.OldPath
}

func prepareComparisonInspection(p *page, target string) (gitread.Commit, error) {
	_, _, paired := p.comparisonListPair()
	if !paired || p.kind != "compare" && !p.comparisonOnly || p.restore != nil || p.restoreIdentity != nil || p.restoreDetail != nil {
		return gitread.Commit{}, fmt.Errorf("当前页面没有可查看的比较提交")
	}
	if target == "" {
		if p.comparisonInspection == nil {
			return gitread.Commit{}, fmt.Errorf("当前已在比较视图")
		}
		return gitread.Commit{}, nil
	}
	commit := p.comparisonListCommit(target)
	if commit.OID == "" {
		return gitread.Commit{}, fmt.Errorf("提交不在当前比较列表中")
	}
	return commit, nil
}

func (a *App) applyComparisonInspection(e *uiCommandExecution) error {
	v := e.lifecycle
	s, p := v.owner, v.origin
	if !a.foregroundPage(s, p) || !v.originGuard.matches(a.liveOpenPageGuard(s, p)) {
		return fmt.Errorf("原比较页面已变化")
	}
	chosen, err := prepareComparisonInspection(p, v.args.Target)
	if err != nil || chosen.OID != v.inspected.OID {
		return fmt.Errorf("原比较提交已变化")
	}
	if p.comparisonInspection != nil && chosen.OID != "" && chosen.OID == p.commit.OID && !detailTargetPending(p) && p.detailJob.err == "" {
		return nil
	}
	view := p.comparisonInspection
	if view == nil {
		view = &comparisonInspection{saved: capturePage(p), commit: p.commit, endpoints: p.comparisonCommitPair(), oldPath: p.file.OldPath}
	}
	before := a.lifecycleValue(s, p, p.repo, "reading")
	after := a.lifecycleValue(s, p, p.repo, "selected")
	after.Revision, after.Path = chosen.OID, ""
	if chosen.OID == "" {
		after.Revision, after.Path = view.saved.Comparison.New, view.saved.CurrentPath
	}
	if published := a.publishReadLifecycle(e, "reading.configuration.applied", before, after, func() {
		p.detailsHidden = false
		p.pendingDetailMode, p.pendingFileSide = nil, nil
		p.restoreFile, p.restoreReading = "", nil
		p.openDirs.Clear()
		p.fileOptions = p.fileOptions.WithView("", workspacesnapshot.AppFilesLayout{})
		p.filterTreeOpen, p.filterTreeActive, p.treeCollapsed = nil, false, false
		p.otherFilesMode = nil
		if chosen.OID != "" {
			a.applySelectedCommitState(p, chosen)
			p.selected.replace([]string{chosen.OID})
			p.inspectComparison(view)
		} else {
			saved := &view.saved
			p.comparisonInspection = nil
			p.selected.replace(saved.Selected)
			p.installTarget(saved.target())
			p.commit, p.comparisonEndpoints = view.commit, view.endpoints
			p.mode, p.parent = saved.Mode, saved.Parent
			p.infoOpen, p.fullContext, p.diffContext = saved.InfoOpen, saved.FullContext, saved.DiffContext
			p.fileOptions, p.treeCollapsed = p.fileOptions.WithView(saved.FileFilter, saved.AppFilesLayout), saved.TreeCollapsed
			for _, dir := range saved.OpenDirs {
				p.openDirs.Add(dir)
			}
			if saved.OtherFilesMode != nil {
				p.otherFilesMode = &otherFilesModeReading{comparison: saved.Comparison, value: *cloneFilesModeReading(saved.OtherFilesMode)}
			}
			p.restoreFile = saved.CurrentPath
			if p.restoreFile != "" {
				p.restoreReading = saved
			}
		}
		p.selectionPending = true
	}); !published {
		return nil
	}
	a.readCommandDetail(e, p)
	return nil
}
