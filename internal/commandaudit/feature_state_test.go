package commandaudit

import (
	"fmt"
	"strings"
	"testing"

	"xggit/internal/appsource"
)

func TestFeatureStateIsPlainData(t *testing.T) {
	// Compile the shared store once. Each case is a separate feature package
	// with its own report, so one rejection cannot satisfy another case.
	type sample struct {
		source  string
		refused bool
		reason  string
	}
	cases := map[string]sample{}
	files := map[string]string{
		"internal/store/store.go": "package store\nimport \"sync\"\ntype Store struct { mu sync.Mutex; rows []Row }\ntype Row struct { Name string; Detail *Detail }\ntype Detail struct { Text []byte }\n",
	}
	add := func(source string, refused bool, reason string) {
		dir := fmt.Sprintf("internal/feature/sample%d", len(cases))
		cases["xggit/"+dir] = sample{source, refused, reason}
		files[dir+"/sample.go"] = "package sample\nimport (\"context\"; \"time\"; \"xggit/internal/store\")\nvar _ context.Context; var _ time.Time; var _ store.Row\ntype Host interface { Closing() bool }\ntype Component interface { Drawn() bool }\ntype Size struct { Width int }\n" + source
	}
	for _, source := range []string{
		"type State struct{ keys map[string][]byte };func(s State) Keys()map[string][]byte{return s.keys}",
		"type State struct{ keys map[string][]byte };func(s State) Key()[]byte{return (s.keys)[\"one\"]}",
		"type private struct{ rows []int };func(p *private) Rows()[]int{return p.rows[:]}",
		"type Rows []int;type State struct{ rows Rows };func(s State) Rows() []int{return []int(s.rows)}",
	} {
		add(source, true, "returns writable storage")
	}
	add("type State struct{ rows []int };func(s State) Rows()[]int{return append([]int(nil),s.rows...)}", false, "")
	const state, engine = "type State struct { %s }\ntype Engine struct { State State }\n", "type State struct { open bool }\ntype content struct { rows []store.Row }\ntype Engine struct { State State; %s }\n"
	for _, c := range []struct{ form, field string }{
		{state, "Owner *Engine"}, {state, "Open bool"}, {state, "leak *store.Store"}, {state, "pending func()"}, {state, "hidden any"},
		{state, "host Host"}, {state, "done chan bool"}, {state, "calls map[string]func()"}, {state, "nested struct { calls []func() }"}, {state, "ctx context.Context"},
		{state, "cancel context.CancelFunc"}, {state, "address uintptr"},
		{engine, "held Host"}, {engine, "pending func()"}, {engine, "hidden any"}, {engine, "Shared map[string]string"}, {engine, "calls []func()"},
		{engine, "done chan bool"}, {engine, "cancel context.CancelFunc"}, {engine, "content struct { pending func() }"},
	} {
		add(strings.Replace(c.form, "%s", c.field, 1), true, "")
	}
	add("type content struct { store *store.Store }\ntype Engine struct { content content }\n", true, "")
	for _, source := range []string{
		"func (s *State) Show() { s.open = true }", "var last int", "var last = 1\nfunc Show() { last++ }", "var last = 1\nfunc Show() { last = 2 }",
		"var names = map[string]bool{}\nfunc Show() { names[``] = true }", "var names = map[string]bool{}\nfunc Show() { clear(names) }",
		"var size = Size{}\nfunc Show() { size.Width = 2 }", "var size = Size{}\nfunc Show() *Size { return &size }",
		"var rows = []int{1}\nfunc Show() { for _, rows[0] = range rows {} }", "var rows = []int{1}\nfunc Show() []int { copy(rows[:1], rows); return nil }",
	} {
		add("type State struct { open bool }\n"+source+"\n", true, "")
	}
	add("type State struct { open bool }\nfunc (s *State) put() { s.open = true }\nfunc (s State) Shown() State { s.put(); return s }\nvar names = map[string]bool{}\nfunc Show() bool { names := map[string]bool{}; names[``] = true; return names[``] }\n", false, "")
	add("type State struct { open bool }\ntype Engine map[string]State\n", true, "")
	for _, c := range []struct{ form, field string }{
		{state, "read time.Time; age time.Duration; rows []store.Row; sizes map[string]Size; next *State"},
		{engine, "content content; store *store.Store; drawn Component; names map[string]string; polled time.Time"},
	} {
		add(strings.Replace(c.form, "%s", c.field, 1), false, "")
	}
	for _, pkg := range loadOwnedSamples(t, files) {
		tc, ok := cases[pkg.Path]
		if !ok {
			t.Fatalf("unexpected package %s", pkg.Path)
		}
		delete(cases, pkg.Path)
		var r Report
		checkFeatureState(&r, []*appsource.Package{pkg})
		got := strings.Join(r.Violations, "\n")
		if (got != "") != tc.refused || !strings.Contains(got, tc.reason) {
			t.Errorf("want refused=%v, reason %q for %s: %s", tc.refused, tc.reason, tc.source, got)
		}
	}
	for _, tc := range cases {
		t.Errorf("unexamined source: %s", tc.source)
	}
}

func TestGenericStateInspectsConcreteRecords(t *testing.T) {
	for _, tc := range []struct {
		source  string
		refused bool
	}{
		{"type local = sample.State[record]; type record struct{pages []string}", false},
		{"type local = sample.State[record]; type record struct{page *saved}; type saved struct{refresh func()}", true},
		{"type safe = sample.State[int]; type unsafe = sample.State[map[string]any]", true},
		{"var inferred=sample.With(func(){})", true},
		{"type generic[T any] struct{stack sample.State[T]}", true},
		{"var _ = sample.Any", true},
	} {
		packages := loadOwnedSamples(t, map[string]string{
			"internal/feature/sample/sample.go": `package sample
 type State[T any] struct {records []T}
 func With[T any](v T) State[T]{return State[T]{records:[]T{v}}}
 const Any=0`,
			"internal/app/host.go": "package app\nimport \"xggit/internal/feature/sample\"\n" + tc.source,
		})
		var r Report
		checkFeatureState(&r, packages)
		if (len(r.Violations) > 0) != tc.refused {
			t.Error(tc.source, r.Violations)
		}
	}
}

func TestUndoLayoutExceptionsStayWithinSavedClosedPages(t *testing.T) {
	const pkg = "xggit/internal/feature/undo"
	const table = "github.com/egoist/mygo/ui.TableLayout"
	const diff = "github.com/egoist/mygo/ui/editor.DiffLineRange"
	for _, name := range []string{"past", "future"} {
		prefix := "State." + name + ".Stored.Closed.Reading."
		for _, key := range []string{"Columns", "BlameColumns", "FilesColumns", "MatchesColumns"} {
			if !plainReadingLayout(pkg, prefix+key, table) || plainReadingLayout(pkg, prefix+key, diff) {
				t.Fatal(key)
			}
		}
		if !plainReadingLayout(pkg, prefix+"Diff.Selected", diff) {
			t.Fatal(prefix)
		}
		for _, key := range []string{"State." + name + ".closed.Reading.Columns", prefix + "Input", prefix + "Code.Selected", prefix + "Columns.Extra"} {
			if plainReadingLayout(pkg, key, table) || plainReadingLayout(pkg, key, diff) {
				t.Fatal(key)
			}
		}
	}
}

func TestUndoReceiptStateRejectsHostCapabilities(t *testing.T) {
	var r Report
	inputs := loadOwnedSamples(t, map[string]string{
		"internal/feature/undo/sample.go": `package undo
 type Queue[T any]struct{pending []T}
 type Delivery struct{install func()}
 `,
		"internal/app/sample.go": `package app
 import "xggit/internal/feature/undo"
 type session struct{release func()}
 type staged struct{owner *session}
 var q undo.Queue[staged]
 `})
	checkFeatureState(&r, inputs)
	got := strings.Join(r.Violations, " ")
	if !strings.Contains(got, "Queue.pending.owner.release") || !strings.Contains(got, "Delivery.install") {
		t.Fatal(got)
	}
}

func TestPageWaitDoesNotHideLiveOwnersInEitherTarget(t *testing.T) {
	var r Report
	inputs := loadOwnedSamples(t, map[string]string{
		"internal/feature/pages/sample.go": `package pages
 type slot[T any]struct{ next T }
 type Primary[T any]struct{slot[T]}
 type PendingDetail[T any]struct{slot[T]}
 `,
		"internal/app/sample.go": `package app
 import "xggit/internal/feature/pages"
 type page struct{run func()}
 type target struct{owner *page}
 var primary pages.Primary[target]
 var detail pages.PendingDetail[target]
 `})
	checkFeatureState(&r, inputs)
	got := strings.Join(r.Violations, " ")
	for _, prefix := range []string{"Primary", "PendingDetail"} {
		if !strings.Contains(got, prefix+".slot.next.owner.run") {
			t.Fatal(got)
		}
	}
}

func TestPendingPageLayoutValuesRequireTheExactSavedField(t *testing.T) {
	const pkg = "xggit/internal/feature/pages"
	const table = "github.com/egoist/mygo/ui.TableLayout"
	const diff = "github.com/egoist/mygo/ui/editor.DiffLineRange"
	for _, prefix := range []string{"Primary.slot.next.saved.Reading.", "PendingDetail.slot.next.Reading.Reading."} {
		for _, key := range []string{"Columns", "FilesColumns", "BlameColumns", "MatchesColumns"} {
			if !plainReadingLayout(pkg, prefix+key, table) || plainReadingLayout(pkg, prefix+key, diff) {
				t.Fatal(prefix, key)
			}
		}
		if !plainReadingLayout(pkg, prefix+"Diff.Selected", diff) || plainReadingLayout(pkg, prefix+"Diff.Selected", table) || plainReadingLayout(pkg, prefix+"Other", table) || plainReadingLayout(pkg, prefix+"Nested.Columns", table) || plainReadingLayout(pkg, "Primary.Columns", table) {
			t.Fatal(prefix)
		}
	}
}
