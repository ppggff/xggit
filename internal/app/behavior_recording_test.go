package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature"
	"xggit/internal/feature/discussion"

	"xggit/internal/cmdexec"
	"xggit/internal/operation"

	"github.com/egoist/mygo/ui"
)

// The recordings in testdata/behavior hold what a fixed series of commands
// returns, what ui.state then reports and what the workspace saves, including
// the moment a read is still running. Moving code must leave them unchanged.
//
// XGGIT_RECORD=1 writes them; git diff --text shows them. Do that only for an
// intended change, and review the difference like code.

type recordedStep struct{ command, args, during string }

func recordedSteps(text string) []recordedStep {
	var steps []recordedStep
	for line := range strings.Lines(strings.TrimSpace(text)) {
		command, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		end := strings.LastIndex(rest, "}") + 1
		steps = append(steps, recordedStep{command, rest[:end], strings.TrimSpace(rest[end:])})
	}
	return steps
}

func recordingRepository(t testing.TB) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // Git also reads its ignore file
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(parent, "repo")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	tick := 0
	git := func(args ...string) {
		t.Helper()
		tick++
		at := fmt.Sprintf("2026-01-02T03:%02d:%02dZ", tick/60, tick%60)
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+at, "GIT_COMMITTER_DATE="+at)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(args, err, string(out))
		}
	}
	write := func(name, body string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lines := func(n int, changed string) string {
		var b strings.Builder
		for i := 1; i <= n; i++ {
			if i == n/2 {
				fmt.Fprintf(&b, "%s\n", changed)
				continue
			}
			fmt.Fprintf(&b, "line %d\n", i)
		}
		return b.String()
	}
	git("init", "-b", "main")
	git("config", "user.name", "First Author")
	git("config", "user.email", "first@example.test")
	write("README.md", "# Title\n\nSome text.\n\n## Section\n\nMore text.\n")
	write("src/main.go", "package main\n\nfunc main() {}\n")
	write("src/lib/long.txt", lines(60, "before"))
	git("add", ".")
	git("commit", "-m", "Start the project")
	git("tag", "-a", "v1", "-m", "First version")
	for i := range 24 {
		write("notes.txt", fmt.Sprintf("Note %d\n", i+1))
		git("add", ".")
		git("commit", "-m", fmt.Sprintf("Note %d", i+1))
	}
	write("src/lib/long.txt", lines(60, "after"))
	write("src/main.go", "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"needle\") }\n")
	git("commit", "-am", "Print a needle\n\nWith a longer message body.")
	git("switch", "-c", "topic")
	git("config", "user.name", "Second Author")
	write("topic.txt", "topic\n")
	git("add", ".")
	git("commit", "-m", "Add a topic file")
	git("switch", "main")
	git("config", "user.name", "First Author")
	git("mv", "README.md", "docs.md")
	git("commit", "-m", "Rename the readme")
	git("merge", "--no-ff", "-m", "Merge topic", "topic")
	write("src/main.go", "package main\n\nfunc main() { println(\"stashed\") }\n")
	git("stash", "push", "-m", "Work in progress")
	write("docs.md", "# Title\n\nChanged in the worktree.\n")
	write("untracked.txt", "new\n")
	return dir
}

type behaviorRecorder struct {
	t       testing.TB
	out     bytes.Buffer
	last    map[string][]string
	names   map[string]map[string]string // kind, value and its number
	paths   *strings.Replacer
	idLines map[string]string
}

func newBehaviorRecorder(t testing.TB, dir string) *behaviorRecorder {
	r := &behaviorRecorder{t: t, last: map[string][]string{}, names: map[string]map[string]string{}, idLines: map[string]string{}}
	var paths []string
	for name, path := range map[string]string{"REPO": dir, "STATE": os.Getenv("XGGIT_STATE_DIR"), "PROGRAM": filepath.Dir(os.Args[0])} {
		path, err := filepath.Abs(path)
		if err != nil {
			t.Fatal(err)
		}
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, real, name, path, name)
	}
	r.paths = strings.NewReplacer(paths...)
	return r
}

// Random identities are numbered in order of appearance, so two recordings
// agree only if the same places hold the same identity.
var volatileText = regexp.MustCompile(`[0-9a-f]{64}|\b[0-9a-f]{32}\b|\b[0-9a-f]{24}\b|\b0x[0-9a-f]{6,}\b|\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
var volatileRevision = regexp.MustCompile(`("run": "[^"]*",\s*"revision": )(\d+)`)
var settledRevision = regexp.MustCompile(`(?m)^( "(before|after)": \{\n  "run": "[^"]*",\n  "revision": )(\d+)$`)
var gitVersion = regexp.MustCompile(`git version [0-9][^"\\]*`)
var volatileSize = regexp.MustCompile(`("fieldCount": \d+,\s*"bytes": )\d+`)           // counts the temporary path
var volatileLoad = regexp.MustCompile(`"inFlight": \d+,[^}]*"invalidations": \d+,\s*`) // depends on which read comes first
var volatileTask = regexp.MustCompile(`("run": "[^"]*",\s*"id": )(\d+)`)               // counts every task of the process
var volatilePage = regexp.MustCompile(`("(?:files|projection|selection|tree):)(\d+)`)  // counts the pages prepared so far
var volatileClock = regexp.MustCompile(`: 1[78]\d{11}\b`)
var volatileTime = regexp.MustCompile(`"20\d\d-\d\d-\d\dT[^"]*"`)

func (r *behaviorRecorder) number(kind, value string) string {
	if r.names[kind] == nil {
		r.names[kind] = map[string]string{}
	}
	seen := r.names[kind]
	if seen[value] == "" {
		seen[value] = fmt.Sprintf("%s%d", kind, len(seen)+1)
	}
	return seen[value]
}

func (r *behaviorRecorder) text(v any) []string {
	r.t.Helper()
	raw, ok := v.([]byte)
	if !ok {
		var err error
		if raw, err = json.Marshal(v); err != nil {
			r.t.Fatal(err)
		}
	}
	var b bytes.Buffer
	if err := json.Indent(&b, raw, "", " "); err != nil {
		r.t.Fatal(err)
	}
	text := r.paths.Replace(b.String())
	text = volatileTime.ReplaceAllStringFunc(text, func(s string) string {
		if strings.HasPrefix(s, `"2026-01-02T03:`) {
			return s
		}
		return `"TIME"`
	})
	text = gitVersion.ReplaceAllString(text, "git version")
	text = volatileSize.ReplaceAllString(text, "${1}SIZE")
	text = volatileLoad.ReplaceAllString(text, "")
	text = volatileClock.ReplaceAllString(text, ": TIME")
	text = volatileTask.ReplaceAllStringFunc(text, func(s string) string {
		part := volatileTask.FindStringSubmatch(s)
		return part[1] + r.number("T", part[2])
	})
	text = volatilePage.ReplaceAllStringFunc(text, func(s string) string {
		part := volatilePage.FindStringSubmatch(s)
		return part[1] + r.number("P", part[2])
	})
	// Reads that finish together may add a revision after the last commit, so
	// the final one only tells whether the command changed anything.
	before := ""
	text = settledRevision.ReplaceAllStringFunc(text, func(s string) string {
		part := settledRevision.FindStringSubmatch(s)
		if part[2] == "before" {
			before = part[3]
		} else if part[3] != before {
			return part[1] + "later"
		}
		return s
	})
	revisions := map[string]string{}
	text = volatileRevision.ReplaceAllStringFunc(text, func(s string) string {
		part := volatileRevision.FindStringSubmatch(s)
		if revisions[part[2]] == "" {
			revisions[part[2]] = fmt.Sprintf("R%d", len(revisions)+1)
		}
		return part[1] + revisions[part[2]]
	})
	// IDs never span lines and their numbers stay fixed within a recording.
	// Reuse identical lines from earlier snapshots, including the command list.
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		normalized, ok := r.idLines[line]
		if !ok {
			line = strings.Clone(line) // keep only this line of the JSON
			normalized = volatileText.ReplaceAllStringFunc(line, func(s string) string {
				return r.number("ID", s)
			})
			r.idLines[line] = normalized
		}
		lines[i] = normalized
	}
	lines = foldDefinitions(lines)
	sortSets(lines)
	return lines
}

// foldDefinitions replaces what ui.state repeats of each command's definition
// by a digest. The command contracts have their own generated document and check.
func foldDefinitions(lines []string) []string {
	var out []string
	for i := 0; i < len(lines); i++ {
		if lines[i] != `   "definition": {` {
			out = append(out, lines[i])
			continue
		}
		end := i + slices.Index(lines[i:], "   },")
		sum := sha256.Sum256([]byte(strings.Join(lines[i:end], "\n")))
		out = append(out, fmt.Sprintf(`   "definition": %x,`, sum[:6]))
		i = end
	}
	return out
}

// sortSets orders the lists that the app fills from a map.
func sortSets(lines []string) {
	for i := 0; i < len(lines); i++ {
		if name := strings.TrimSpace(lines[i]); name != `"OpenDirs": [` && name != `"expandedDirectories": [` && name != `"Selected": [` && name != `"selectedCommits": [` {
			continue
		}
		start := i + 1
		for i++; !strings.HasPrefix(strings.TrimSpace(lines[i]), "]"); i++ {
			lines[i] = strings.TrimSuffix(lines[i], ",")
		}
		slices.Sort(lines[start:i])
	}
}

// record writes the lines that changed since the same part was last recorded.
// Before each run of lines stands the place of the first one, so equal lines of
// two objects are not taken for each other.
func (r *behaviorRecorder) record(part string, v any) {
	r.t.Helper()
	now := r.text(v)
	before := r.last[part]
	r.last[part] = now
	fmt.Fprintf(&r.out, "%s\n", part)
	var placeBefore, placeNow []string
	last := lineEdit{at: -2}
	for _, e := range changedLines(before, now) {
		lines, places, sign := now, &placeNow, "+"
		if e.removed {
			lines, places, sign = before, &placeBefore, "-"
		}
		if e.removed != last.removed || e.at != last.at+1 {
			if *places == nil {
				*places = linePlaces(lines)
			}
			if place := (*places)[e.at]; place != "" {
				fmt.Fprintf(&r.out, "@ %s\n", place)
			}
		}
		fmt.Fprintf(&r.out, "%s %s\n", sign, lines[e.at])
		last = e
	}
}

// linePlaces names the object or list element that holds each line of an
// indented JSON text.
func linePlaces(lines []string) []string {
	type level struct {
		place string
		list  bool
		next  int
	}
	var stack []level
	places := make([]string, len(lines))
	for i, line := range lines {
		text := strings.TrimSpace(line)
		if len(stack) > 0 && (text[0] == '}' || text[0] == ']') {
			stack = stack[:len(stack)-1]
		}
		place := ""
		if len(stack) > 0 {
			top := &stack[len(stack)-1]
			place = top.place
			if top.list && text[0] != '}' && text[0] != ']' {
				place += fmt.Sprintf("[%d]", top.next)
				top.next++
			}
		}
		places[i] = place
		if open := text[len(text)-1]; open == '{' || open == '[' {
			if key, _, ok := strings.Cut(text, `": `); ok {
				place += "." + key[1:]
			}
			stack = append(stack, level{place: place, list: open == '['})
		}
	}
	return places
}

type lineEdit struct {
	removed bool
	at      int // line of the old text if removed, else of the new
}

func changedText(a, b []string) []string {
	var out []string
	for _, e := range changedLines(a, b) {
		if e.removed {
			out = append(out, "- "+a[e.at])
		} else {
			out = append(out, "+ "+b[e.at])
		}
	}
	return out
}

// changedLines finds the edits between two texts by matching equal lines from
// both ends and splitting the rest on its longest common run.
func changedLines(a, b []string) []lineEdit {
	var out []lineEdit
	var compare func(a, b []string, fromA, fromB int)
	compare = func(a, b []string, fromA, fromB int) {
		for len(a) > 0 && len(b) > 0 && a[0] == b[0] {
			a, b, fromA, fromB = a[1:], b[1:], fromA+1, fromB+1
		}
		for len(a) > 0 && len(b) > 0 && a[len(a)-1] == b[len(b)-1] {
			a, b = a[:len(a)-1], b[:len(b)-1]
		}
		at := map[string][]int{}
		for i, line := range a {
			at[line] = append(at[line], i)
		}
		bestA, bestB, size := 0, 0, 0
		run := make([]int, len(a)+1) // length of the common run that ends before a[i]
		for j, line := range b {
			for _, i := range slices.Backward(at[line]) {
				n := 1
				if j > 0 && i > 0 && a[i-1] == b[j-1] {
					n = run[i] + 1
				}
				run[i+1] = n
				if n > size {
					bestA, bestB, size = i-n+1, j-n+1, n
				}
			}
		}
		if size > 0 {
			compare(a[:bestA], b[:bestB], fromA, fromB)
			compare(a[bestA+size:], b[bestB+size:], fromA+bestA+size, fromB+bestB+size)
			return
		}
		for i := range a {
			out = append(out, lineEdit{true, fromA + i})
		}
		for i := range b {
			out = append(out, lineEdit{false, fromB + i})
		}
	}
	compare(a, b, 0, 0)
	return out
}

type behaviorRun struct {
	*behaviorRecorder
	a        *App
	queue    chan func()
	result   cmdexec.Result
	requests int
}

func (r *behaviorRun) frame() {
	r.a.beginWorkspaceFrame()
}

func (r *behaviorRun) busy() bool {
	if r.a.historyWake != nil || r.a.comparisonHistoryRead.job.Busy { // a scan starts after a delay
		return true
	}
	for _, s := range r.a.sessions.All() {
		for _, p := range s.pages.All() {
			if p.scan.task.Busy || p.enrich.task.Busy {
				return true
			}
		}
	}
	return slices.ContainsFunc(r.a.commandJobRefs(), func(j commandJobRef) bool { return j.job.Busy })
}

// settle delivers results until no work is left. It draws no frame while work
// is running: otherwise the frames, and what they start, depend on its speed.
func (r *behaviorRun) settle() {
	r.t.Helper()
	r.settleAfter(0)
}

func (r *behaviorRun) settleAfter(pending int) {
	r.t.Helper()
	deadline := time.After(30 * time.Second)
	for quiet := 0; quiet < 3; quiet++ {
		r.frame()
		// A read normally stays busy until this goroutine applies its result.
		// Cancellation can release its slot before the worker posts back.
		for pending > 0 || r.busy() || len(r.queue) != 0 {
			select {
			case fn := <-r.queue:
				fn()
				if pending > 0 {
					pending--
				}
				quiet = 0
			case <-deadline:
				r.t.Fatalf("work did not finish (%d outstanding deliveries)", pending)
			}
		}
	}
}

func (r *behaviorRun) observe() {
	r.t.Helper()
	state := r.a.UIState()
	r.record("state", state)
	saved, err := r.a.workspaceSnapshot()
	if err != nil {
		r.t.Fatal(err)
	}
	r.record("saved", saved)
}

func (r *behaviorRun) step(s recordedStep) {
	r.t.Helper()
	fmt.Fprintf(&r.out, "\n== %s %s\n", s.command, s.args)
	request := r.a.pageCommandRequest(s.command, r.arguments(s.args))
	if slices.Contains(discussion.WriteIDs(), s.command) || s.command == "todo.open" || s.command == "todo.list" || s.command == "thread.list" {
		var args map[string]any
		if err := json.Unmarshal(request.Arguments, &args); err != nil {
			r.t.Fatal(err)
		}
		// Replay the same recorded user input. Inject only the context the
		// command accepts. A management action is independent of the front tab.
		def, ok := findCommand(s.command)
		if !ok {
			r.t.Fatal(s.command)
		}
		if name := def.target.IntentKey; name != "" {
			r.requests++
			args[name] = fmt.Sprintf("recorded-%d", r.requests)
		}
		repository, page := feature.AddressFields(def.Parameters)
		if repository {
			args["repository"] = r.a.repositoryCommandKey(r.a.current())
		}
		if page {
			args["page"] = r.a.current().current().ID()
		}
		request.Arguments, _ = json.Marshal(args)
	}
	result := r.a.ExecuteUICommand(request)
	pending := 0
	if s.during != "" {
		r.record("receipt", result)
		for _, j := range r.a.commandJobRefs() {
			if j.job.Busy && s.during != "observe" {
				pending++
			}
			j.job.Started = j.job.Started.Add(-time.Second) // progress appears after a delay
		}
		r.observe()
		if s.during != "observe" {
			fmt.Fprintf(&r.out, "-- %s\n", s.during)
			r.record("receipt", r.a.ExecuteUICommand(r.a.pageCommandRequest(s.during, `{}`)))
		}
	}
	r.settleAfter(pending)
	if latest, ok := r.a.UICommandResult(result.RequestID); ok {
		result = latest
	}
	r.result = result
	r.record("receipt", result)
	r.observe()
}

func (r *behaviorRun) compare(name string) {
	r.t.Helper()
	compareText(r.t, filepath.Join("testdata/behavior", name+".txt"), r.out.String())
}

func compareText(t testing.TB, path, got string) {
	t.Helper()
	if os.Getenv("XGGIT_RECORD") == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != got {
		diff := changedText(strings.Split(string(want), "\n"), strings.Split(got, "\n"))
		t.Errorf("behavior changed in %d lines:\n%s", len(diff), strings.Join(diff[:min(len(diff), 60)], "\n"))
	}
}

func startBehaviorRun(t testing.TB, recorder *behaviorRecorder, paths ...string) *behaviorRun {
	t.Helper()
	r := &behaviorRun{behaviorRecorder: recorder, queue: make(chan func(), 1000)}
	r.a = &App{commands: uiCommandRuntime{run: operation.Token()}, actions: operation.New(), uiPost: func(fn func()) { r.queue <- fn }}
	r.a.load()
	r.a.loadWorkspace()
	r.a.loadCatalog()
	r.a.loadCollaboration()
	r.a.loadCommandDefinitions()
	if r.a.resume == nil || r.a.resume.blocked || r.a.resume.store == nil {
		t.Fatal("workspace storage unavailable", r.a.error)
	}
	r.a.refreshTheme()
	r.a.queueWorkspaceStartup(paths)
	r.a.nextOpen()
	r.settle()
	return r
}

func (r *behaviorRun) stop() {
	r.t.Helper()
	if err := r.a.checkpoint(true); err != nil {
		r.t.Fatal(err)
	}
	for _, s := range r.a.sessions.All() {
		s.stop()
	}
	r.a.openJob.Stop()
	r.a.collaboration.store.Close()
	r.a.commandBook.store.Close()
	r.a.catalog.Store().Close()
	r.a.resume.store.Close()
}

var stepValue = regexp.MustCompile(`"<([^>]+)>"`)

// arguments replaces "<path>" by a value of the state shown to a client: of
// the active page or repository, or of the result named last.
func (r *behaviorRun) arguments(text string) string {
	r.t.Helper()
	return stepValue.ReplaceAllStringFunc(text, func(place string) string {
		path := strings.Split(stepValue.FindStringSubmatch(place)[1], ".")
		var v any
		state := r.a.UIState()
		switch path[0] {
		case "commit":
			out, err := exec.Command("git", "-C", r.a.current().repo.Location(), "rev-parse", path[1]).Output()
			if err != nil {
				r.t.Fatal(place, err)
			}
			return strconv.Quote(strings.TrimSpace(string(out)))
		case "draft":
			return strconv.Quote(r.a.current().current().ID() + "/todo:new")
		case "last":
			v = r.result.Data
		case "state":
			v = state
		default:
			for _, repo := range state.Repositories {
				if !repo.Active {
					continue
				}
				v = repo
				for _, page := range repo.Pages {
					if path[0] == "page" && page.ID == state.ActivePage {
						v = page
					}
				}
			}
		}
		b, err := json.Marshal(v)
		if err != nil {
			r.t.Fatal(err)
		}
		if err := json.Unmarshal(b, &v); err != nil {
			r.t.Fatal(err)
		}
		for _, name := range path[1:] {
			if list, ok := v.([]any); ok {
				i, err := strconv.Atoi(name)
				if err != nil || i >= len(list) {
					r.t.Fatal("no list item", place)
				}
				v = list[i]
				continue
			}
			object, _ := v.(map[string]any)
			if v = object[name]; v == nil {
				r.t.Fatalf("no %s: %v %+v", place, slices.Sorted(maps.Keys(object)), r.result.Error)
			}
		}
		if b, err = json.Marshal(v); err != nil {
			r.t.Fatal(err)
		}
		return string(b)
	})
}

func TestRecordedHistory(t *testing.T)    { compareRecording(t, "history") }
func TestRecordedReading(t *testing.T)    { compareRecording(t, "reading") }
func TestRecordedFiles(t *testing.T)      { compareRecording(t, "files") }
func TestRecordedWorkspace(t *testing.T)  { compareRecording(t, "workspace") }
func TestRecordedDiscussion(t *testing.T) { compareRecording(t, "discussion") }

// inOwnProcess runs the calling test alone in a new process, where the
// counters that all pages share start from zero. It reports whether this is it.
func inOwnProcess(t *testing.T) bool {
	t.Helper()
	if os.Getenv("XGGIT_RECORDING") == t.Name() {
		return true
	}
	t.Parallel()
	// The test cache only knows what this process reads.
	_ = os.Getenv("XGGIT_RECORD")
	for _, pattern := range []string{"testdata/behavior/*.txt", "testdata/behavior/old/*.json"} {
		names, _ := filepath.Glob(pattern)
		for _, name := range names {
			if _, err := os.ReadFile(name); err != nil {
				t.Fatal(err)
			}
		}
	}
	cmd := exec.Command(os.Args[0], "-test.run", "^"+t.Name()+"$", "-test.timeout", "3m")
	// The parent collects the counter files for this same test binary at
	// exit. Its coverage must include the work done in the isolated run.
	if dir := flag.Lookup("test.gocoverdir").Value.String(); dir != "" {
		cmd.Args = append(cmd.Args, "-test.gocoverdir="+dir)
	}
	cmd.Env = append(os.Environ(), "XGGIT_RECORDING="+t.Name())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
	return false
}

func compareRecording(t *testing.T, name string) {
	if !inOwnProcess(t) {
		return
	}
	if name == "workspace" {
		// The navigator scores the absolute Git path *before* the recorder
		// substitutes REPO. Fix the letters in the path for the "long"
		// query, while keeping each run private with a random numeric suffix.
		// Changing the prefix can change the order of the 29 matches.
		root, err := os.MkdirTemp("/tmp", "xggit-workspace-folder-reading-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.RemoveAll(root); err != nil {
				t.Error(err)
			}
		})
		t.Setenv("TMPDIR", root)
	}
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	dir := recordingRepository(t)
	recorder := newBehaviorRecorder(t, dir)
	r := startBehaviorRun(t, recorder, dir)
	r.observe()
	if name != "history" {
		recorder.out.Reset() // the history recording has the initial state
	}
	for _, step := range recordedSteps(recordedScenarios[name]) {
		r.step(step)
	}
	r.stop()
	fmt.Fprint(&recorder.out, "\n== restart\n")
	r = startBehaviorRun(t, recorder)
	r.observe()
	r.stop()
	r.compare(name)
}

// The saved workspace was written before the app package was split. Opening it
// must reach the same pages, positions and selections without a command.
func TestRecordedOldWorkspace(t *testing.T) {
	if !inOwnProcess(t) {
		return
	}
	state := t.TempDir()
	t.Setenv("XGGIT_STATE_DIR", state)
	dir := recordingRepository(t)
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	recorder := newBehaviorRecorder(t, dir)
	files := map[string]string{"workspace.json": filepath.Join(workspacePath(), "session.json"), "sources.json": filepath.Join(state, "catalog.json")}
	if os.Getenv("XGGIT_RECORD") == "workspace" {
		r := startBehaviorRun(t, recorder, dir)
		for _, step := range recordedSteps(oldWorkspace) {
			r.step(step)
			if r.result.Error != nil {
				t.Fatal(step, r.result.Error)
			}
		}
		// Scroll every list and body, so that positions are restored too.
		window := ui.NewTester(r.a.view, 1000, 420)
		for i := range r.a.current().pages.Len() {
			r.step(recordedStep{command: "page.activate", args: fmt.Sprintf(`{"page":%q}`, r.a.current().pages.At(i).ID())})
			for range 3 {
				window.Frame()
				r.settle()
			}
			for x := float32(50); x < 1000; x += 100 {
				for y := float32(90); y < 420; y += 40 {
					window.Scroll(x, y, 0, 15)
					window.Frame()
				}
			}
			r.settle()
			window.Frame()
		}
		r.step(recordedStep{command: "page.activate", args: fmt.Sprintf(`{"page":%q}`, r.a.current().pages.At(0).ID())})
		r.stop()
		for name, file := range files {
			saved, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			saved = []byte(strings.NewReplacer(real, "REPO", dir, "REPO").Replace(string(saved)))
			if err := os.WriteFile(filepath.Join("testdata/behavior/old", name), saved, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	var workspace struct {
		Sessions []struct{ Pages []struct{ PageID string } }
	}
	for name, file := range files {
		saved, err := os.ReadFile(filepath.Join("testdata/behavior/old", name))
		if err != nil {
			t.Fatal(err)
		}
		if name == "workspace.json" {
			if err := json.Unmarshal(saved, &workspace); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, bytes.ReplaceAll(saved, []byte("REPO"), []byte(real)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r := startBehaviorRun(t, recorder)
	r.observe()
	if n := r.a.commands.Len(); n != 0 {
		t.Errorf("restore ran %d commands", n)
	}
	for _, page := range workspace.Sessions[0].Pages {
		r.step(recordedStep{command: "page.activate", args: fmt.Sprintf(`{"page":%q}`, page.PageID)})
		if r.result.Error != nil {
			t.Error(page.PageID, r.result.Error)
		}
	}
	r.stop()
	r.compare("old-workspace")
}

// oldWorkspace leaves one page of each kind open.
const oldWorkspace = `
history.search {"mode":"expression","query":"/message needle OR /author First"}
history.locate {"target":"HEAD~2"}
file.select {"path":"src/lib/long.txt"}
diff.context {"context":"20"}
file.side {"side":"old"}
tag.open {"target":"refs/tags/v1"}
history.main {}
file.history {"path":"src/lib/long.txt"}
history.main {}
file.blame {"path":"src/lib/long.txt"}
blame.select {"line":"30"}
history.main {}
code.search {"query":"line"}
search.open {"path":"src/lib/long.txt","line":"3"}
history.main {}
workspace.open {}
file.select {"path":"docs.md"}
stash.open {"target":"<commit.stash@{0}>"}
history.main {}
history.select {"mode":"range","operation":"replace","first":"<commit.HEAD>","last":"<commit.HEAD~1>","projectionToken":"<page.selectionState.projectionToken>"}
comparison.pin {}
history.main {}
todo.open {}
history.main {}
detail.mode {"mode":"tree"}
sidebar.configure {"query":"top"}
search.input {"query":"unfinished","kind":"committer"}
`

// Each line is a command, its arguments and, after them, what to do while its
// read is running: observe, or a command to run then.
var recordedScenarios = map[string]string{
	"history": `
history.search {"query":"needle","kind":"message"} observe
history.filter.add {"path":"src/main.go"}
history.undo {}
history.redo {}
history.undo {} page.cancel
history.filter.add {"path":"src/lib/long.txt"} page.cancel
page.query.retry {}
history.search {"mode":"expression","query":"/message First OR /message needle"}
history.search {"mode":"append","query":"/author Second"}
history.search {"mode":"exclude","target":"0"}
history.search {"mode":"join","target":"1","join":"and","scope":"effective"} page.cancel
page.query.retry {}
history.undo {}
history.redo {}
history.condition.remove {"target":"all"}
history.filters.clear {}
history.search {"query":"[","kind":"message","regexp":true}
history.search {"mode":"expression","query":"/author First"}
history.filters.clear {}
history.filter.add {"since":"2026-01-01","until":"2026-01-04"}
history.filters.clear {}
search.input {"query":"unfinished","kind":"committer"}
history.order {"sort":"topo"}
history.select {"mode":"range","operation":"replace","first":"<commit.HEAD>","last":"<commit.HEAD~2>","projectionToken":"<page.selectionState.projectionToken>"}
history.select {"mode":"all","projectionToken":"<page.selectionState.projectionToken>"}
history.select {"mode":"clear"}
history.fold {"mode":"collapse-all"}
history.fold {"mode":"expand-all"}
history.scope {"mode":"only","target":"refs/heads/topic"} observe
history.scope {"mode":"all"}
history.locate {"target":"v1"}
history.locate {"target":"HEAD"} page.cancel
history.find {"mode":"locate","query":"topic","kind":"message"}
history.find {"mode":"step","direction":"next"}
history.find {"mode":"clear"}
history.columns {"columnOrder":["subject","graph","author","date","id"]}
history.columns {"reset":true}
history.latest {}
history.load {"mode":"all"}
history.scope {"mode":"include","target":"refs/heads/topic"}
history.condition.remove {"target":"include:refs/heads/topic"}
ui.focus {"target":"history"}
page.refresh {} observe
`,
	"reading": `
history.locate {"target":"HEAD~1"}
detail.mode {"mode":"tree"} observe
files.layout {"mode":"list"}
files.layout {"mode":"tree"}
files.sort {"sort":"name-desc","foldersFirst":true}
files.filter {"query":"long"}
files.filter {"query":""}
tree.expand {"tree":"files","mode":"all","expanded":true}
file.select {"path":"src/lib/long.txt"} observe
file.view {"mode":"source"}
content.find {"target":"source","query":"line 4"}
content.find.move {"target":"source","direction":"next"}
content.find.close {"target":"source"}
content.goto {"target":"source","line":"12"}
content.goto.apply {"target":"source"}
content.goto {"target":"source"}
content.goto.close {"target":"source"}
editor.configure {"scope":"page","wrap":true,"wrapEditor":"source","whitespace":true}
file.select {"path":"docs.md"} page.cancel
file.select {"path":"docs.md"}
file.view {"mode":"preview"}
markdown.toc {"visible":true}
detail.mode {"mode":"changes"}
history.locate {"target":"HEAD~2"}
file.select {"path":"src/main.go"}
file.view {"mode":"source"}
file.view {"mode":"diff"}
file.side {"side":"old"}
layout.detail {"expanded":true}
layout.detail {"expanded":false}
tag.open {"target":"refs/tags/v1"} observe
page.refresh {} page.cancel
page.refresh {}
history.main {}
workspace.open {} observe
file.select {"path":"docs.md"}
comparison.configure {"scope":"untracked"}
comparison.configure {"scope":"all","ignoreSpace":true}
file.history {"path":"src/main.go","revision":"<repo.head>"}
navigation.back {}
navigation.forward {}
`,
	"files": `
file.history {"path":"src/lib/long.txt"} observe
file.history.configure {"onlyFile":false,"follow":false}
file.select {"path":"src/lib/long.txt"}
diff.context {"context":"20"}
diff.context {"context":"full"}
diff.navigate {"direction":"next"}
file.side {"side":"old"}
file.blame {"path":"src/lib/long.txt"} observe
blame.move {"direction":"next"}
blame.select {"line":"30"}
blame.columns {"reset":true}
page.refresh {} page.cancel
page.refresh {}
blame.open {"line":"30"}
page.close {}
code.search {"query":"line"} observe
search.navigate {"direction":"next"}
search.select {"mode":"range","operation":"replace","first":"1","last":"3","projectionToken":"<page.resultNavigation.projectionToken>"}
results.open {}
search.open {"path":"src/lib/long.txt","line":"3"} observe
navigation.back {}
code.search {"query":"nothing matches this"} page.cancel
page.query.retry {}
page.close {}
history.main {}
history.select {"mode":"range","operation":"replace","first":"<commit.HEAD>","last":"<commit.HEAD~1>","projectionToken":"<page.selectionState.projectionToken>"}
comparison.swap {}
comparison.pin {}
comparison.inspect {"target":"<commit.HEAD>"}
comparison.inspect {}
page.close {}
history.main {}
stash.open {"target":"<commit.stash@{0}>"} observe
identity.search {"kind":"author","query":"First","mode":"new"}
search.record.manage {"mode":"clear-recent"}
history.main {}
page.top {}
page.close {"mode":"others"}
navigation.recent.open {"target":"<repo.recentPages.0.id>"}
navigation.files.open {"revision":"HEAD"}
navigation.files.load {}
navigation.files.filter {"query":"main"}
navigation.files.select {"path":"src/main.go"}
navigation.files.activate {"path":"src/main.go","kind":"history"}
`,
	"workspace": `
sidebar.configure {"query":"top"}
sidebar.configure {"query":"","sort":"recent","mode":"references"}
sidebar.configure {"query":"","sort":"recent","mode":"references"}
sidebar.configure {"mode":"all"}
sidebar.configure {"group":"branches","sort":"recent","foldersFirst":true,"starredFirst":true}
sidebar.configure {"group":"branches","reset":true}
sidebar.configure {"group":"tags","sort":"name"}
tree.expand {"tree":"sidebar","mode":"all","expanded":true}
sidebar.configure {"mode":"references"}
favorite.set {"kind":"branch","target":"refs/heads/topic","enabled":true}
favorite.set {"kind":"file","target":"HEAD","path":"src/main.go","enabled":true}
favorite.move {"kind":"branch","target":"refs/heads/topic","direction":"first"}
sidebar.navigate {"direction":"next"}
sidebar.navigate {"direction":"activate"}
tree.expand {"tree":"sidebar","mode":"all","expanded":false}
layout.panel {"panel":"sidebar","visible":false}
layout.resize {"panel":"files","value":"300"}
layout.reset {"repository":"<repo.id>"}
interface.zoom {"direction":"in"}
history.graph.spacing {"value":"24"}
navigation.open {}
navigation.input {"query":"long"}
navigation.select {"direction":"next"}
panel.close {"panel":"navigator"}
settings.open {"target":"settings"}
settings.edit {"category":"reading"}
settings.edit {"fields":[{"name":"fontSize","value":"15"}]}
settings.apply {}
history.undo {}
panel.close {"panel":"settings"}
theme.editor {}
theme.duplicate {}
theme.filter {"query":"diff"}
theme.edit {"name":"Recorded"}
theme.cancel {}
theme.editor {}
theme.duplicate {}
theme.save {}
commands.open {"target":"history.search"}
commands.form {"mode":"edit","target":"history.search","fields":[{"name":"query","value":"draft"}]}
panel.close {"panel":"commands"}
commands.library.open {}
commands.library.filter {"query":"page","kind":"action"}
commands.definition.new {"kind":"preset"}
panel.close {"panel":"command-library"}
operations.open {}
operations.filter {"query":"page"}
panel.close {"panel":"operations"}
app.about {}
panel.close {"panel":"about"}
activity.panel {"visible":true}
activity.configure {"enabled":false}
panel.close {"panel":"activity"}
app.updates {}
panel.close {"panel":"updates"}
catalog.open {"visible":true}
catalog.filter {"query":"none"}
catalog.section {"mode":"connections"}
catalog.select {"repository":"<repo.entryId>"}
panel.close {"panel":"catalog"}
repo.ssh.dialog {}
repo.draft {"target":"ssh","fields":[{"name":"host","value":"draft.test"}]}
panel.close {"panel":"ssh"}
message.open {"target":"<repo.head>"}
panel.close {"panel":"message"}
toolbar.configure {"count":"3"}
repo.activate {"repository":"<repo.id>"}
repo.close {}
`,
	"discussion": `
todo.create {"title":"Write it down","body":"First body"}
todo.update {"target":"<last.id>","title":"Write it all down","body":"Second body","expectedRevision":"<last.revision>"}
todo.status {"target":"<last.id>","status":"done","expectedRevision":"<last.revision>"}
todo.archive {"target":"<last.id>","expectedRevision":"<last.revision>"}
todo.restore {"target":"<last.id>","expectedRevision":"<last.revision>"}
todo.open {"target":"<last.id>"}
collaboration.view {"kind":"filter","status":"open"}
collaboration.view {"kind":"edit","target":"todo:new"}
collaboration.draft {"kind":"todo:new","draftId":"<draft>","title":"Unsent","body":"Unsent text"}
history.main {}
todo.list {}
thread.create {"kind":"commit","oid":"<repo.head>","body":"A remark"}
thread.list {}
settings.open {"target":"drafts"}
collaboration.management {"kind":"drafts"}
`,
}
