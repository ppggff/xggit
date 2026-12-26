package app

import (
	"fmt"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/files"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func TestDirectoryDerivedReadRejectsLateSuccessFailureAndUnrelatedExecution(t *testing.T) {
	for _, change := range []string{"configuration", "switch", "close", "revision", "collapse", "cancel"} {
		t.Run(change, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			readRun(t, a, wait, "detail.mode", cmdexec.Args{Mode: "tree"})
			// Applied snapshot expansion is installed as data; no new command is run.
			p.files = p.files.Opening("deep")
			q := fileSelectionQueue(a)
			roots := len(a.commands.order)
			unrelated := &cmdexec.Execution{}
			a.commands.active = unrelated
			a.maintainDirectoryReads()
			if !p.treeJob.Busy || p.treeJob.Command != nil || a.commands.active != unrelated || len(a.commands.order) != roots {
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
				p.Comparison = gitread.Comparison{New: "replaced"}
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
			if p.files.Directory() != model || p.files.Directory().Failure("deep") != expectedFailure || p.treeJob.Err != "" || len(a.commands.order) != roots {
				t.Fatal("late metadata/failure changed old target", p.treeJob.Err)
			}
		})
	}
}
func TestDirectoryBatchExpansionPublishesOneRootAndActualTargets(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "detail.mode", cmdexec.Args{Mode: "tree"})
	readRun(t, a, wait, "tree.expand", cmdexec.Args{Tree: "files", Expanded: cmdexec.Bool(true)})
	before := len(a.commands.order)
	result := readRun(t, a, wait, "tree.expand", cmdexec.Args{Tree: "files", TreeChanges: []cmdexec.DirectoryChange{{Target: "deep", Expanded: false}, {Target: "deep/nested", Expanded: false}}})
	if len(a.commands.order) != before+1 || len(result.Receipts) != 1 || len(result.Receipts[0].Effects) != 2 || p.files.Opened("deep") || p.files.Opened("deep/nested") {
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
	roots := len(a.commands.order)
	bad := a.ExecuteUICommand(a.pageCommandRequest("tree.expand", string(cmdexec.EncodeArgs(cmdexec.Args{Tree: "files", TreeChanges: []cmdexec.DirectoryChange{{Target: "deep", Expanded: true, Recursive: true}, {Target: "deep/nested", Expanded: true}}}))))
	if bad.Status != "rejected" || len(a.commands.order) != roots || cmdkernel.Key(capturePage(p)) != beforeState {
		t.Fatal("overlapping batch partly applied", bad)
	}
}
