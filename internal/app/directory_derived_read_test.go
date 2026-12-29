package app

import (
	"fmt"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/files"
	"xggit/internal/feature/sidebar"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func TestDirectoryDerivedReadRejectsLateSuccessFailureAndUnrelatedExecution(t *testing.T) {
	for _, change := range []string{"configuration", "switch", "close", "revision", "collapse", "cancel"} {
		t.Run(change, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
			// Applied snapshot expansion is installed as data; no new command is run.
			p.files = p.files.Opening("deep")
			q := fileSelectionQueue(a)
			roots := a.commands.Len()
			unrelated := &cmdexec.Execution{}
			a.commands.active = unrelated
			a.maintainDirectoryReads()
			if !p.treeJob.Busy || p.treeJob.Command != nil || a.commands.active != unrelated || a.commands.Len() != roots {
				t.Fatal("derived read borrowed ambient command")
			}
			read, model := p.directoryRead, p.files.Directory()
			a.commands.active = nil
			switch change {
			case "configuration":
				a.prefs.GitExecutable = "/missing/replaced-git"
			case "switch":
				a.current().pages.Append(newPage(p.repo, "other", "history"))
				a.current().pages.SelectAt(1)
			case "close":
				a.sessions = workspacenav.Tabs[*session]{}
			case "revision":
				p.installPageState(p.WithComparison(gitread.Comparison{New: "replaced"}))
			case "collapse":
				p.files = p.files.Closing("deep")
			case "cancel":
				cancelDirectoryRead(p)
			}
			expectedFailure := p.files.Directory().Failure("deep")
			model = p.files.Directory()
			// Exercise both ports explicitly: even a late failure cannot write errors.
			a.installDirectoryDerivedRead(read, []gitread.File{{Path: "deep/late"}}, nil)
			a.installDirectoryDerivedRead(read, nil, fmt.Errorf("late failure"))
			fileSelectionApply(t, q)
			if p.files.Directory() != model || p.files.Directory().Failure("deep") != expectedFailure || p.treeJob.Err != "" || a.commands.Len() != roots {
				t.Fatal("late metadata/failure changed old target", p.treeJob.Err)
			}
		})
	}
}
func TestDirectoryBatchExpansionPublishesOneRootAndActualTargets(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Expanded: cmdexec.Bool(true)})
	before := a.commands.Len()
	result := readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", TreeChanges: []cmdexec.DirectoryChange{{Target: "deep", Expanded: false}, {Target: "deep/nested", Expanded: false}}})
	if a.commands.Len() != before+1 || len(result.Receipts) != 1 || len(result.Receipts[0].Effects) != 2 || p.files.Opened("deep") || p.files.Opened("deep/nested") {
		t.Fatal("batch did not retain one root/real effects", result)
	}
	for i, path := range []string{"deep", "deep/nested"} {
		effect := result.Receipts[0].Effects[i]
		if effect.After.Path != path || files.FolderFact.In(effect.After).Expanded {
			t.Fatal("batch fact lost actual target", effect)
		}
	}
	// Overlapping recursive targets reject atomically, before any publication.
	beforeState := cmdkernel.Key(capturePage(p))
	roots := a.commands.Len()
	bad := a.ExecuteUICommand(a.pageCommandRequest("tree.expand", string(cmdexec.EncodeArgs(treeExample{Tree: "files", TreeChanges: []cmdexec.DirectoryChange{{Target: "deep", Expanded: true, Recursive: true}, {Target: "deep/nested", Expanded: true}}}))))
	if bad.Status != "rejected" || a.commands.Len() != roots || cmdkernel.Key(capturePage(p)) != beforeState {
		t.Fatal("overlapping batch partly applied", bad)
	}
}

// Navigation may be followed immediately by a second job in the same
// slot. Retire the obsolete pointer without canceling that newer reader.
func TestDirectoryReadWithoutForegroundCannotSettleReplacementJob(t *testing.T) {
	a, s, p := selectionFixture(t, 2, 40)
	second := newPage(s.repo, "other", "history")
	if a.directoryDerivedCurrent(nil) {
		t.Fatal("absent read is current")
	}
	a.installDirectoryDerivedRead(nil, nil, nil)
	a.sessions.Append(&session{})
	if key, _, err := a.sidebarReferenceKey(a.sessions.At(1)); err == nil || key != "" {
		t.Fatal("empty session acquired a reference key")
	}
	roots := a.commands.Len()
	gen := p.treeJob.Start(p.repo.Location(), "rebuild-directory")
	read := &directoryDerivedRead{owner: s, page: p, focus: a.navigationFocus(), generation: gen, run: a.commandRun()}
	p.directoryRead = read
	p.files = p.files.WithRead("opened")
	ref := p.referenceJob.Start(p.repo.Location(), "references")
	p.membership = sidebar.StartMembership("old", ref)
	side := &sidebarReferenceRead{owner: s, page: p, generation: ref, key: "old"}
	s.pages.Append(second)
	s.pages.SelectAt(1)
	a.maintainDirectoryReads()
	a.maintainSidebarReferenceReads()
	if p.directoryRead != nil || p.treeJob.Busy || p.files.Reading().Folder != "" || p.referenceJob.Busy || p.membership.Key() != "" {
		t.Fatal("background page kept requests")
	}
	p.directoryRead = read
	next := p.treeJob.Start(p.repo.Location(), "new directory")
	p.files = p.files.WithRead("replacement")
	newer := p.referenceJob.Start(p.repo.Location(), "new references")
	p.membership = sidebar.StartMembership("new", newer)
	a.maintainDirectoryReads()
	a.installDirectoryDerivedRead(read, []gitread.File{{Path: "opened/late"}}, fmt.Errorf("late"))
	a.installSidebarReferenceRead(side, map[string]bool{"old": true}, fmt.Errorf("late"))
	if p.directoryRead != nil || !p.treeJob.Busy || p.treeJob.Seq != next || p.treeJob.Err != "" || p.files.Reading().Folder != "replacement" || !p.membership.Reading("new", newer) || p.referenceJob.Err != "" || a.commands.Len() != roots {
		t.Fatal("stale report changed newer ownership")
	}
}
