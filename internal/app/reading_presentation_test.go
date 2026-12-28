package app

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"xggit/internal/feature/body"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func presentationFacts(r cmdexec.Result, kind string) []cmdkernel.Effect {
	var out []cmdkernel.Effect
	for _, rec := range r.Receipts {
		for _, f := range rec.Effects {
			if f.Kind == kind {
				out = append(out, f)
			}
		}
	}
	return out
}
func TestReadingPresentationPreferencesPersistAtomicallyAndDetach(t *testing.T) {
	a, p, wait := readingFixture(t)
	r := readRun(t, a, wait, "editor.configure", displayExample{Scope: "defaults", Columns: "1", Wrap: cmdexec.Bool(true), Whitespace: cmdexec.Bool(true), TabWidth: "7"})
	facts := presentationFacts(r, "reading.presentation.applied")
	if len(facts) != 1 || feature.PresentationFact.In(facts[0].After).Columns != 1 || !feature.PresentationFact.In(facts[0].After).Wrap || a.prefs.Layout != 1 || !a.prefs.Wrap || a.prefs.TabSize != 7 {
		t.Fatal("display settings", r)
	}
	raw, err := os.ReadFile(prefPath())
	if err != nil {
		t.Fatal(err)
	}
	var saved prefs
	if json.Unmarshal(raw, &saved) != nil || saved.Layout != 1 || saved.TabSize != 7 || !saved.Wrap {
		t.Fatal("prefs not saved")
	}
	feature.PresentationFact.In(facts[0].After).Columns = 9
	again, _ := a.UICommandResult(r.RequestID)
	if feature.PresentationFact.In(presentationFacts(again, "reading.presentation.applied")[0].After).Columns != 1 {
		t.Fatal("receipt aliases")
	}
	// The preference is application-owned and does not require an active repo.
	a.sessions = workspacenav.Tabs[*session]{}
	r = a.ExecuteUICommand(a.pageCommandRequest("editor.configure", `{"scope":"defaults","wrap":false}`))
	if r.Status != "completed" || a.prefs.Wrap {
		t.Fatal(r)
	}
	a.sessions = workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})
	blocked := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocked, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XGGIT_STATE_DIR", blocked)
	r = a.ExecuteUICommand(a.pageCommandRequest("editor.configure", `{"scope":"defaults","columns":"2","wrap":true}`))
	if r.Status != "failed" || a.prefs.Layout != 1 || a.prefs.Wrap || len(r.Receipts) != 0 {
		t.Fatal("failed persistence changed model", r.Status, r.Error)
	}
}
func TestReadingPresentationPagePanelsInputsAndExplicitOwner(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	applied := p.timeline.Query().Clone()
	readRun(t, a, wait, "search.input", historyMenuInput{Query: cmdexec.Text("unsubmitted"), Kind: "author", Regexp: cmdexec.Bool(true)})
	readRun(t, a, wait, "search.input", historyMenuInput{Target: "path", Query: cmdexec.Text("draft/path")})
	readRun(t, a, wait, "layout.panel", panelExample{Panel: "filters", Visible: cmdexec.Bool(true)})
	readRun(t, a, wait, "layout.panel", panelExample{Panel: "conditions", Visible: cmdexec.Bool(false)})
	readRun(t, a, wait, "layout.panel", panelExample{Panel: "commit-info", Visible: cmdexec.Bool(true)})
	if !p.info.Info() || !p.timeline.FiltersOpen() || p.timeline.Draft().Filter().Path != "draft/path" || !reflect.DeepEqual(p.timeline.Query(), applied) || p.primaryJob.Busy {
		t.Fatal("light controls executed a query")
	}
	saved := capturePage(p)
	fresh := newPage(p.repo, p.Title(), p.Kind())
	applyPageInputs(fresh, saved)
	if !fresh.info.Info() || !fresh.timeline.FiltersOpen() || !fresh.timeline.ConditionsHidden() || fresh.timeline.Draft().Text() != "unsubmitted" || fresh.timeline.Draft().Filter().Path != "draft/path" || !fresh.timeline.Draft().Regexp() {
		t.Fatal("page controls not restored")
	}
	other := newPage(p.repo, "foreground", "tag")
	s.pages.Append(other)
	s.pages.SelectAt(1)
	r := a.ExecuteUICommand(a.pageCommandRequest("layout.panel", string(cmdexec.EncodeArgs(panelExample{Panel: "filters", Visible: cmdexec.Bool(false), Page: p.ID()}))))
	if r.Status != "completed" || p.timeline.FiltersOpen() || !p.timeline.ConditionsHidden() || other.timeline.ConditionsHidden() || s.current() != other {
		t.Fatal("background panel stole focus", r)
	}
	before := a.UIState().Token
	r = a.ExecuteUICommand(a.pageCommandRequest("layout.panel", `{"panel":"files","visible":true,"page":"closed"}`))
	if r.Status != "rejected" || a.UIState().Token != before {
		t.Fatal("closed target mutated")
	}
}
func previewReadingFixture(t *testing.T) (*App, *page, func(cmdexec.Result) cmdexec.Result) {
	a, p, wait := readingFixture(t)
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.repo.Path, "pixel.png"), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.repo.Path, "README.md"), []byte("# Start\n\nbody\n\n## Last\n\nend\n"), 0600); err != nil {
		t.Fatal(err)
	}
	creationGit(t, p.repo.Path, "add", ".")
	creationGit(t, p.repo.Path, "commit", "-m", "Previews")
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	readRun(t, a, wait, "history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("Previews")})
	return a, p, wait
}
func restorePresentationPage(t *testing.T, p *page) *page {
	t.Helper()
	raw, _ := json.Marshal(capturePage(p))
	var saved savedPage
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: defaults()}
	q := newPage(p.repo, "restored", p.Kind())
	s := &session{repo: p.repo, pages: workspacenav.Of(q)}
	b.sessions = workspacenav.Of(s)
	queue := fileSelectionQueue(b)
	q.awaitRestore(&saved)
	b.readRestoredPage(s, q)
	for q.primaryJob.Busy || q.detailJob.Busy || q.fileJob.Busy || q.treeJob.Busy {
		fileSelectionApply(t, queue)
	}
	if b.commands.Count() != 0 {
		t.Fatal("restoration replayed command")
	}
	s.stop()
	if b.bindingFactory != nil {
		b.bindingFactory.Close()
	}
	return q
}
func TestReadingPresentationImageAndMarkdownRestoreActualState(t *testing.T) {
	a, p, wait := previewReadingFixture(t)
	before := viewerFingerprint(t, p.repo.Path)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "pixel.png"})
	readRun(t, a, wait, "file.view", displayExample{Mode: "preview"})
	r := readRun(t, a, wait, "image.zoom", displayExample{Direction: "set", Value: "1.6"})
	if p.fileBody.Zoom() != 1.6 || feature.PresentationFact.In(presentationFacts(r, "reading.presentation.applied")[0].After).Zoom != 1.6 {
		t.Fatal("zoom")
	}
	fresh := restorePresentationPage(t, p)
	if fresh.Preview() != 2 || !fresh.hasImage() || fresh.fileBody.Zoom() != 1.6 {
		t.Fatal("image restore", fresh.Preview(), fresh.fileBody.Zoom())
	}
	for _, v := range []string{"NaN", "Inf", "0", "4.1"} {
		r := a.ExecuteUICommand(a.pageCommandRequest("image.zoom", string(cmdexec.EncodeArgs(displayExample{Direction: "set", Value: v}))))
		if r.Status != "rejected" || p.fileBody.Zoom() != 1.6 {
			t.Fatal("invalid zoom", r)
		}
	}
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "README.md"})
	readRun(t, a, wait, "file.view", displayExample{Mode: "preview"})
	readRun(t, a, wait, "markdown.toc", markdownInput{Visible: cmdexec.Bool(true), Query: cmdexec.Text("Last")})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted preview draft"))
	fresh = restorePresentationPage(t, p)
	if fresh.Preview() != 2 || fresh.fileBody.Outline() == nil || !fresh.fileBody.Outline().Open() || fresh.fileBody.Outline().Filter() != "Last" || fresh.timeline.Draft().Text() != p.timeline.Draft().Text() {
		t.Fatal("Markdown restore")
	}
	target := strconv.Itoa(p.fileBody.Outline().Headings()[1].Start)
	r = readRun(t, a, wait, "markdown.toc", markdownInput{Target: target})
	if len(presentationFacts(r, "reading.navigation.requested")) != 1 || p.fileBody.Outline().Open() || p.fileBody.Outline().Target() != p.fileBody.Outline().Headings()[1].Start {
		t.Fatal("heading request")
	}
	fresh = restorePresentationPage(t, p)
	if fresh.fileBody.Outline().Target() != -1 || fresh.fileBody.Outline().Open() {
		t.Fatal("restored pending heading operation")
	}
	if !reflect.DeepEqual(before, viewerFingerprint(t, p.repo.Path)) {
		t.Fatal("reading wrote repo")
	}
	state := markdownUIState(p)
	state.Headings[0].Title = "external"
	if p.fileBody.Outline().Headings()[0].Title == "external" {
		t.Fatal("heading query alias")
	}
}
func TestFileHistoryReadingOptionsKeepAppliedQueryAndDrafts(t *testing.T) {
	a, source, wait := readingFixture(t)
	readRun(t, a, wait, "file.history", tabExample{Path: "README.md", Revision: source.Comparison().New})
	p := a.current().current()
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted history").WithFilter(gitread.HistoryFilter{Path: "unsubmitted/path"}))
	oldQuery := p.timeline.Query().Clone()
	r := readRun(t, a, wait, "file.history.configure", historyExample{OnlyFile: cmdexec.Bool(false)})
	if p.OnlyFile() || p.timeline.Draft().Text() != "unsubmitted history" || p.timeline.Draft().Filter().Path != "unsubmitted/path" || !reflect.DeepEqual(oldQuery, p.timeline.Query()) || len(presentationFacts(r, "reading.options.applied")) != 1 {
		t.Fatal("only-file changed query/drafts")
	}
	follow := !p.timeline.Follow()
	r = readRun(t, a, wait, "file.history.configure", historyExample{Follow: cmdexec.Bool(follow)})
	if p.timeline.Follow() != follow || p.timeline.Query().Follow != follow || p.timeline.Query().Text != oldQuery.Text || p.timeline.Draft().Text() != "unsubmitted history" || p.timeline.Draft().Filter().Path != "unsubmitted/path" {
		t.Fatal("follow submitted draft", p.timeline.Query())
	}
	fresh := restorePresentationPage(t, p)
	if fresh.OnlyFile() || fresh.timeline.Follow() != follow || fresh.timeline.Draft().Text() != p.timeline.Draft().Text() {
		t.Fatal("file options restore")
	}
	q := fileSelectionQueue(a)
	r = a.ExecuteUICommand(a.pageCommandRequest("file.history.configure", string(cmdexec.EncodeArgs(historyExample{Follow: cmdexec.Bool(!follow)}))))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	a.current().commandEpoch++
	fileSelectionApply(t, q)
	done, _ := a.UICommandResult(r.RequestID)
	if done.Status != "canceled" {
		t.Fatal("late history options", done.Status)
	}
}
func TestReadingPresentationFileLoadCommandUsesOriginalSizeLimit(t *testing.T) {
	a, p, wait := readingFixture(t)
	body := strings.Repeat("large line\n", 1400000)
	if err := os.WriteFile(filepath.Join(p.repo.Path, "large.txt"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	p = a.current().current()
	readRun(t, a, wait, "comparison.configure", compareExample{Scope: "untracked"})
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "large.txt"})
	if !p.fileBody.Large() {
		t.Fatal("fixture not deferred")
	}
	r := readRun(t, a, wait, "file.load", cmdexec.Empty{})
	if p.fileBody.Large() || len(p.fileBody.Text()) != len(body) || len(r.Tasks) == 0 {
		t.Fatal("explicit large load", r.Status, len(p.fileBody.Text()))
	}
	p.fileBody = p.fileBody.WithNotice(p.fileBody.Module(), true, p.fileBody.Size(), p.fileBody.DiffSize())
	p.fileBody = p.fileBody.WithNotice(p.fileBody.Module(), p.fileBody.Large(), (32<<20)+1, p.fileBody.DiffSize())
	r = a.ExecuteUICommand(a.pageCommandRequest("file.load", `{}`))
	if r.Status != "rejected" {
		t.Fatal("32MiB bypass")
	}
}
func TestReadingPresentationFormsAndMarkdownBudget(t *testing.T) {
	a, p, _ := readingFixture(t)
	p.fileBody = p.fileBody.WithOutline(parsedMarkdownTOC(strings.Repeat("# heading\n\n", 180)))
	state := markdownUIState(p)
	if state.Count != 180 || len(state.Headings) != 128 || state.Omitted != 52 {
		t.Fatal("heading budget", state)
	}
	a.selectPanelCommand("image.zoom")
	spec, _ := findCommand("image.zoom")
	a.commandPanel.State = a.commandPanel.WithField("direction", "in")
	a.commandPanel.State = a.commandPanel.WithField("value", "invalid hidden")
	args, err := parseCommandArguments(spec, a.panelCommandArguments(spec.UICommandSpec))
	if err != nil {
		t.Fatal(err)
	}
	zoom, err := feature.Decode[body.ZoomRequest](args.DomainRaw)
	if err != nil || zoom.Value != "" {
		t.Fatal("hidden zoom value leaked", err)
	}
}

func TestReadingPresentationDiffNavigationReportsRequestAndKeepsActualReading(t *testing.T) {
	a, p, wait := readingFixture(t)
	if !p.hasDiff() {
		t.Fatal("fixture has no Diff")
	}
	current := bodyDiffViewForTest(t, a, p).Current
	r := readRun(t, a, wait, "diff.navigate", diffInput{Direction: "next"})
	facts := presentationFacts(r, "reading.navigation.requested")
	if len(facts) != 1 || feature.PresentationFact.In(facts[0].Before).Target != current || feature.PresentationFact.In(facts[0].After).Target != current+1 || len(presentationFacts(r, "reading.presentation.applied")) != 0 {
		t.Fatal("navigation claimed rendered position", r)
	}
	view := bodyDiffViewForTest(t, a, p)
	actual, inside := view.Current, view.Inside
	state := a.diffUIState(p)
	if state.CurrentHunk != actual+1 || state.InsideHunk != inside {
		t.Fatal("query does not describe actual caret")
	}
	saved := capturePage(p)
	fresh := restorePresentationPage(t, p)
	if !reflect.DeepEqual(saved.Reading.Diff, capturePage(fresh).Reading.Diff) {
		t.Fatal("restored a navigation request instead of actual reading")
	}
	readRun(t, a, wait, "file.view", displayExample{Mode: "source"})
	r = a.ExecuteUICommand(a.pageCommandRequest("diff.navigate", `{"direction":"next"}`))
	if r.Status != "rejected" || len(r.Receipts) != 0 {
		t.Fatal("navigation accepted outside Diff", r)
	}
}

func TestReadingPresentationClearReferenceCancelsOnlyItsOwnPendingLocate(t *testing.T) {
	for _, own := range []bool{true, false} {
		t.Run(strconv.FormatBool(own), func(t *testing.T) {
			a, p, _ := readingFixture(t)
			s := a.current()
			source := p
			if !own {
				source = newPage(p.repo, "background", "revision")
				{
					nextQuery := source.timeline.Query()
					nextQuery.Tips = []string{p.repo.Head}
					source.timeline = source.timeline.WithQuery(nextQuery)
				}
				s.pages.Append(source)
				p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithKind("提交 ID / 引用").WithText("local draft"))
			}
			q := fileSelectionQueue(a)
			req := a.pageCommandRequest("history.search", `{"kind":"ref","query":"HEAD~1"}`)
			if !own {
				req = commandRequest("history.locate", string(cmdexec.EncodeArgs(displayExample{Page: source.ID(), Target: "HEAD~1"})))
			}
			opening := a.ExecuteUICommand(req)
			if opening.Status != "accepted" {
				t.Fatal("fixture not pending", opening.Status, opening.Error)
			}
			cleared := a.ExecuteUICommand(a.pageCommandRequest("search.input", string(cmdexec.EncodeArgs(termExample{Page: p.ID(), Query: cmdexec.Text("")}))))
			if cleared.Status != "completed" || p.timeline.Draft().Text() != "" {
				t.Fatal("clear", cleared.Status, cleared.Error)
			}
			old, _ := a.UICommandResult(opening.RequestID)
			if own && old.Status != "canceled" || !own && old.Status != "accepted" {
				t.Fatal("wrong locate canceled", own, old.Status)
			}
			if !own {
				s.locateJob.Stop()
			}
			fileSelectionApply(t, q)
			if s.current() != p || p.timeline.Draft().Text() != "" {
				t.Fatal("late reference stole focus")
			}
		})
	}
}
