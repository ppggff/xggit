package app

import (
	"encoding/json"
	"reflect"
	"strconv"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/operation"
	"xggit/internal/stdreader"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui/editor"
)

func TestDiffReadingPublishesActualTargetAndDetachedFacts(t *testing.T) {
	a, p := dynamicFixture(t, editor.DiffUnified)
	p.installPageState(p.WithPath("sample.txt").WithRevision("fixed-revision"))
	prefsBefore := cmdkernel.Key(a.prefs)
	projection := a.diffUIState(p)
	region := projection.Regions[0]
	r := a.invokeDiffReading(p, "diff.expand", "test", diffInput{Region: strconv.Itoa(region.Start), Direction: "up", Edge: "above"})
	facts := presentationFacts(r, "reading.diff.applied")
	if r.Status != "completed" || r.Target == nil || r.Target.Owner.PageID != p.ID() || len(facts) != 1 || len(r.Tasks) != 0 {
		t.Fatal("missing actual diff execution", r)
	}
	after := feature.PresentationFact.In(facts[0].After)
	if after.Path != p.CurrentPath() || after.Revision != p.SourceRevision() || after.TextKey != cmdkernel.Key(p.fileBody.DiffAt(p.fileBodyReadingValue())) || bodyDiffViewForTest(t, a, p).Regions[0].HiddenLines != region.HiddenLines-20 {
		t.Fatal("receipt differs from applied expansion", after, p.fileBodyReadingValue().Diff)
	}
	if projection.ProjectionToken == a.diffUIState(p).ProjectionToken || projection.Regions[0] != region || cmdkernel.Key(a.prefs) != prefsBefore {
		t.Fatal("projection mutated or page operation saved global preferences")
	}
	after.Value = "corrupted returned result"
	again, _ := a.UICommandResult(r.RequestID)
	if feature.PresentationFact.In(presentationFacts(again, "reading.diff.applied")[0].After).Value == after.Value {
		t.Fatal("result shared mutable receipt")
	}
	projection = a.diffUIState(p)
	projection.Revealed[0][0] = 9999
	projection.Regions[0].HiddenLines = 9999
	if p.fileBodyReadingValue().Diff.Revealed[0][0] == 9999 || bodyDiffViewForTest(t, a, p).Regions[0].HiddenLines == 9999 {
		t.Fatal("diff projection leaked business slices")
	}
}

func TestDiffReadingRejectsStaleExpansionAndReplacedDocument(t *testing.T) {
	a, p := dynamicFixture(t, editor.DiffSplit)
	projection := a.diffUIState(p)
	args := diffInput{Repository: a.repositoryCommandKey(a.current()), Page: p.ID(), ProjectionToken: projection.ProjectionToken, Region: strconv.Itoa(projection.Regions[0].Start), Direction: "down"}
	if r := a.invokeCommand("diff.expand", "test", args); r.Status != "completed" {
		t.Fatal(r)
	}
	reading := p.fileBodyReadingValue().Diff
	if r := a.invokeCommand("diff.expand", "test", args); r.Status != "rejected" || len(r.Receipts) != 0 || !reflect.DeepEqual(reading, p.fileBodyReadingValue().Diff) {
		t.Fatal("old region token changed remaining part of same anchor", r)
	}
	args.ProjectionToken = a.diffReadingToken(p)
	setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{}})
	setBodyFullPatchFixture(p, fullDiffFixture(t))
	a.configurePageDiff(p)
	state := p.fileBody.DiffAt(p.fileBodyReadingValue())
	if r := a.invokeCommand("diff.expand", "test", args); r.Status != "rejected" || len(r.Receipts) != 0 || !reflect.DeepEqual(state, p.fileBody.DiffAt(p.fileBodyReadingValue())) {
		t.Fatal("old document token targeted replacement", r)
	}
}

func TestDiffReadingPreparedExecutionCannotWriteAfterInvalidation(t *testing.T) {
	for _, scenario := range []string{"replacement", "changed-content", "closed-page", "canceled", "shutdown"} {
		t.Run(scenario, func(t *testing.T) {
			a, p := dynamicFixture(t, editor.DiffUnified)
			request := a.pageCommandRequest("diff.context", `{"context":"20"}`)
			d, _ := findCommand(request.ID)
			v, err := formalCommandRoutes[d.handler].prepare(a, request, commandInput{})
			if err != nil {
				t.Fatal(err)
			}
			e, err := v.start(cmdexec.Result{RequestID: operation.Token(), CommandID: "diff.context"})
			if err != nil {
				t.Fatal(err)
			}
			a.commands.active = e
			switch scenario {
			case "replacement":
				setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{}})
				setBodyFullPatchFixture(p, fullDiffFixture(t))
				a.configurePageDiff(p)
			case "changed-content":
				setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer("old text"), New: editor.NewBuffer("replacement text")}})
			case "closed-page":
				a.current().pages = workspacenav.Tabs[*page]{}
			case "canceled":
				e.Kernel.Cancel("canceled", "test cancellation")
			case "shutdown":
				a.closing = true
			}
			before := p.fileBody.DiffAt(p.fileBodyReadingValue())
			if err := v.apply(a, e); err == nil || len(e.Kernel.Snapshot().Receipts) != 0 || !reflect.DeepEqual(before, p.fileBody.DiffAt(p.fileBodyReadingValue())) {
				t.Fatal("invalidated execution published", scenario, err)
			}
		})
	}
}

func TestDiffReadingBackgroundOwnerRestoreAndNoop(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	s := a.current()
	q := newPage(p.repo, "unrelated", "history")
	s.pages.Append(q)
	s.pages.SelectAt(1)
	r := a.invokeCommand("diff.context", "test", diffInput{Context: "full", Repository: a.repositoryCommandKey(s), Page: p.ID()})
	if r.Status != "completed" || a.pageDiffContext(p) != "full" || q.fileBody.Context() != "" || s.current() != q {
		t.Fatal("explicit background owner depended on foreground", r)
	}
	if r := a.invokeCommand("diff.context", "test", diffInput{Context: "full", Repository: a.repositoryCommandKey(s), Page: p.ID()}); r.Status != "completed" || len(r.Receipts) != 0 || r.CommittedToken != nil {
		t.Fatal("no-op fabricated a publication", r)
	}
	raw, err := json.Marshal(capturePage(p))
	if err != nil {
		t.Fatal(err)
	}
	var saved savedPage
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	restored := newPage(p.repo, "restored", "history")
	before := a.commands.Count()
	applyPageInputs(restored, saved)
	setBodyDiffFixture(restored, &stdreader.DiffState{DiffState: editor.DiffState{}})
	setBodyFullPatchFixture(restored, fullDiffFixture(t))
	a.configurePageDiff(restored)
	restoreReadingPreview(restored)
	if a.pageDiffContext(restored) != "full" || !restored.fileBodyReadingValue().Diff.ExpandUnchanged || a.commands.Count() != before {
		t.Fatal("snapshot install replayed a command or lost reading")
	}
}

func TestDiffReadingExpansionReceiptsMatchNativeState(t *testing.T) {
	for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
		for _, context := range []string{"0", "3", "20", "full"} {
			a, p := dynamicFixture(t, layout)
			if r := a.invokeDiffReading(p, "diff.context", "test", diffInput{Context: context}); r.Status != "completed" {
				t.Fatal(r)
			}
			for _, direction := range []string{"up", "down", "all", "collapse", "all", "collapse"} {
				args := diffInput{Direction: direction}
				if regions := bodyDiffViewForTest(t, a, p).Regions; len(regions) > 0 && direction != "collapse" {
					args.Region, args.Edge = strconv.Itoa(regions[len(regions)/2].Start), "below"
				} else if direction == "up" || direction == "down" {
					continue
				}
				r := a.invokeDiffReading(p, "diff.expand", "test", args)
				if r.Status != "completed" {
					t.Fatal(layout, context, direction, r)
				}
				for _, fact := range presentationFacts(r, "reading.diff.applied") {
					actual := a.bodyDescription(p).DiffSummary(p.fileBody.DiffAt(p.fileBodyReadingValue()))
					if feature.PresentationFact.In(fact.After) == nil || *feature.PresentationFact.In(fact.After) != actual || actual.Visible != p.fileBodyReadingValue().Diff.ExpandUnchanged {
						t.Fatal("prepared receipt disagrees with installed native state", layout, context, direction, feature.PresentationFact.In(fact.After), actual)
					}
				}
			}
		}
	}
}

func TestDiffReadingReceiptIncludesInheritedFullContext(t *testing.T) {
	a, p := dynamicFixture(t, editor.DiffSplit)
	a.prefs.DiffContext = "full"
	p.fileBody = p.fileBody.WithContext("", false)
	a.configurePageDiff(p)
	r := a.invokeDiffReading(p, "diff.expand", "test", diffInput{Direction: "collapse"})
	facts := presentationFacts(r, "reading.diff.applied")
	if r.Status != "completed" || len(facts) != 1 || !feature.PresentationFact.In(facts[0].Before).Visible || feature.PresentationFact.In(facts[0].After).Visible || a.pageDiffContext(p) != "3" || p.fileBodyReadingValue().Diff.ExpandUnchanged || a.prefs.DiffContext != "full" {
		t.Fatal("inherited full context disagrees with actual receipt or changed the default", r)
	}
}
