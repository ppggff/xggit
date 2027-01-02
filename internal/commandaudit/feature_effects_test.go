package commandaudit

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"xggit/internal/appsource"
)

func TestFeaturesHaveTheirHostActOnlyInListedSteps(t *testing.T) {
	refused := []string{
		`h.Settle()`,
		`f := h.Settle; f()`,
		`defer h.Settle()`,
		`x := h; func() { x.Settle() }()`,
		`Host.Settle(h)`,
		`type other Host; var x other = h; x.Settle()`,
		`var x interface{ Settle() error } = h; x.Settle()`,
		`settle(h)`,
		`h.Unlisted()`,
		`h.Port().Show()`,
		`h.Worker().Start(nil)`,
		`wrapped{h}.Settle()`,
		`f := wrapped{h}.Settle; f()`,
		`wrapped.Settle(wrapped{h})`,
		`var p colors.Painter = h; p.Settle()`,
		`colors.Kick(h)`,
		`_ = colors.Painter(h)`,
		`_ = fmt.Sprint(h)`,
	}
	allowed := []string{
		`_ = h.Count()`,
		`h.Publish(nil)`,
		`h.Answer(nil).Commit(nil)`,
		`_ = h.Port()`,
	}
	source := &strings.Builder{}
	source.WriteString(`package favorites
import ("fmt"; "xggit/internal/cmdexec"; "xggit/internal/colors"; "xggit/internal/feature")
type wrapped struct{ Host }
type Host interface {
	Settle() error
	Unlisted()
	Count() int
	Publish(*cmdexec.Execution) error
	Answer(*cmdexec.Execution) feature.Answer
	Port() Port
	Worker() feature.Worker
}
type Port interface { Show() }
type change struct{}
func (v *change) Apply(h Host) error { return h.Settle() }
func (v *change) Revert(h Host) error { return h.Settle() }
func settle[H interface{ Settle() error }](h H) { h.Settle() }
var early = func(h Host) error { return h.Settle() }
`)
	for i, body := range slices.Concat(refused, allowed) {
		fmt.Fprintf(source, "func case%d(h Host) { %s }\n", i, body)
	}
	var r Report
	checkFeatureEffects(&r, loadOwnedSamples(t, map[string]string{
		"internal/app/app.go":                   "package app\n",
		"internal/cmdexec/execution.go":         "package cmdexec\ntype Execution struct{}\n",
		"internal/feature/answer.go":            "package feature\ntype Answer interface { Commit(func()) error }\ntype Worker interface { Start(func()) }\n",
		"internal/feature/favorites/change.go":  source.String(),
		"internal/colors/colors.go":             "package colors\ntype Painter interface { Settle() error }\nfunc Kick(p Painter) { p.Settle() }\n",
		"internal/feature/settle.go":            "package feature\nfunc Settle(h interface{ Settle() error }) { h.Settle() }\n",
		"internal/feature/browse/browse.go":     "package browse\ntype Settings interface { SaveVisits([]string) (func(), error); Visits() []string }\nfunc keep(h Settings) { h.Visits(); h.SaveVisits(nil) }\n",
		"internal/feature/favorites/another.go": "package favorites\ntype later struct{}\nfunc (v *later) Apply(h Host) error { return h.Settle() }\n",
	}))
	issues := strings.Join(r.Violations, "\n") + "\n"
	for i, body := range refused {
		if caller := fmt.Sprintf(":case%d:", i); !strings.Contains(issues, caller) && body != "settle(h)" {
			t.Error("accepted", body)
		}
	}
	for i, body := range allowed {
		if strings.Contains(issues, fmt.Sprintf(":case%d:", len(refused)+i)) {
			t.Error("refused", body)
		}
	}
	for _, caller := range []string{"change.go:*change.Revert:", "change.go:settle:", "change.go::", "another.go:*later.Apply:", "feature/settle.go:Settle:", "browse.go:keep:browse.Settings.SaveVisits"} {
		if !strings.Contains(issues, caller) {
			t.Error("accepted", caller)
		}
	}
	if strings.Contains(issues, "SaveVisits") && strings.Contains(issues, "Settings.Visits") {
		t.Error("refused a query", issues)
	}
	if strings.Contains(issues, "*change.Apply") {
		t.Error("refused the listed step", issues)
	}
}

// actingMethods save, start work or submit a command for the user.
var actingMethods = []string{
	"save", "persistPrefs", "writePreferenceData", "checkpoint",
	"localTask", "task", "taskNamed", "taskRepo", "taskWithExecutor",
	"ExecuteUICommand", "executeUICommand", "executePanelRequest", "invokeCommand", "invokeRawCommand",
	"invokePageCommand", "invokeReadingPresentation", "invokeDiffReading", "submitCollaboration",
}

// A caller that no longer calls would let whatever takes its name do so again.
func TestListedCallersStillCall(t *testing.T) {
	root := filepath.Join("..", "..")
	unused := map[string]bool{}
	for method, callers := range featureEffects {
		for _, caller := range callers {
			unused[method+" "+caller] = true
		}
	}
	for _, tags := range [][]string{nil, {"xggit_log_soak"}} {
		packages, err := appsource.LoadOwned(root, tags...)
		if err != nil {
			t.Fatal(err)
		}
		eachFeatureEffect(packages, func(caller, method string) { delete(unused, method+" "+caller) })
	}
	report, err := repositoryReport()
	if err != nil {
		t.Fatal(err)
	}
	calls := map[string][]string{}
	for _, f := range report.Functions {
		calls[strings.TrimPrefix(f.Key, "internal/")] = f.Calls
	}
	for _, method := range actingMethods {
		for _, caller := range publicationAccess[method].callers {
			if !slices.ContainsFunc(calls[caller], func(call string) bool { return strings.HasSuffix(call, "."+method) }) {
				unused[method+" "+caller] = true
			}
		}
	}
	for _, entry := range slices.Sorted(maps.Keys(unused)) {
		t.Error("no longer calls:", entry)
	}
}
