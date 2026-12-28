package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/filebodyview"
	"xggit/internal/sourceread"
)

func TestMarkAdmissionRechecksBeforeReservingAndDoesNotReplay(t *testing.T) {
	actor := collaboration.Actor{ID: "a", ClientID: "c"}
	target := ViewTarget{Kind: "file-body"}
	req := automation.Request{Method: "cli.ui.mark.set"}
	r := automation.UIRequest{View: "v", Items: []automation.UIMarkItem{{At: "one"}, {At: "missing"}}}
	n := 0
	access := MarkAccess{
		Allowed:      func(repo string) bool { return repo == "r" },
		Current:      func() (string, bool) { return "r", true },
		View:         func() string { return "v" },
		Availability: func() string { return "available" },
		Matches:      func(g MarkGroup) bool { return false },
		Location:     func() MarkLocation { return MarkLocation{"p", "s", "d", 1} },
		Active:       func() []MarkGroup { return nil },
		Resolve:      func(repo, ref string) (ViewTarget, bool) { return target, repo == "r" && ref == "one" },
		Reserve: func(count int) ([]uint64, error) {
			n++
			if count != 2 {
				t.Fatal(count)
			}
			return []uint64{10, 20}, nil
		},
	}
	fail := func(state State, access MarkAccess, want string) {
		t.Helper()
		if p, got := PlanMark(req, r, actor, 12, state, access); got != want || p.Command != "" || p.Admission.Group != nil {
			t.Fatal(got, p, want)
		}
	}
	fail(State{}, access, "target_changed")
	bad := access
	bad.Current = func() (string, bool) { return "", false }
	fail(State{}, bad, "permission_denied")
	bad = access
	bad.View = func() string { return "old" }
	fail(State{}, bad, "view_changed")
	bad = access
	bad.Availability = func() string { return "view_not_ready" }
	fail(State{}, bad, "view_not_ready")
	if n != 0 {
		t.Fatal(n)
	}
	r.Items = r.Items[:1]
	p, failure := PlanMark(req, r, actor, 12, State{}, access)
	if failure != "" || n != 1 || p.Command != "ui.mark.set" || p.Group.Items[0].Number != 20 || p.Group.Page != "p" || p.Group.GrantRevision != 12 || p.Admission.Group.Number != 10 {
		t.Fatal(failure, n, p)
	}
	var args MarkArgs
	if json.Unmarshal(p.Arguments(), &args) != nil || args.Target != "10" || args.Revision != "1" {
		t.Fatal(args)
	}
	if got := p.Result(cmdexec.Result{}, func(g MarkGroup) automation.Response { return Response(g.Number, true) }); string(got.Data) != "10" {
		t.Fatal(got)
	}
	if got := p.Result(cmdexec.Result{Error: &cmdkernel.Error{Code: "target_changed", Message: "changed"}}, nil); got.Error == nil {
		t.Fatal(got)
	}
	s := State{marks: map[uint64]MarkGroup{10: p.Group}}
	r.Group = 10
	fail(State{}, access, "not_found")
	bad = access
	bad.Allowed = func(string) bool { return false }
	fail(s, bad, "not_found")
	fail(s, access, "revision_conflict")
	r.Revision = 1
	fail(s, access, "target_changed")
	req.Method = "cli.ui.mark.get"
	get, msg := PlanMark(req, r, actor, 12, s, MarkAccess{Allowed: access.Allowed})
	if msg != "" || get.Command != "" || get.Group.Number != 10 {
		t.Fatal(msg, get)
	}
	get.Group.Items[0].Number = 900
	req.Method = "cli.ui.mark.clear"
	clear, msg := PlanMark(req, r, actor, 12, s, MarkAccess{Allowed: access.Allowed})
	if msg != "" || clear.Command != "ui.mark.clear" || clear.Group.Items[0].Number != 20 || ObjectMap(clear.Result(cmdexec.Result{}, nil))["status"] != "cleared" || n != 1 {
		t.Fatal(clear, msg, n)
	}
}

func TestMarkTargetBindsPermissionsDocumentAndFreshAnchor(t *testing.T) {
	var book ReferenceBook
	body := Regions("i", "r", "v", false, false, true, false)
	todo := Regions("i", "r", "v", true, true, false, false)
	if len(Regions("i", "r", "v", false, true, true, true)) != 0 || todo[0].Kind != "todo-panel" || body[0].Kind != "file-body" {
		t.Fatal(todo, body)
	}
	if got, ok := book.MarkTarget("r", body[0].Ref, MarkReading{Regions: body}); !ok || got != body[0] {
		t.Fatal(got)
	}
	source := ViewTarget{Kind: "source", Side: "source", Start: 1, End: 1}
	selected := book.Selection("i", "r", SourceBinding{}, sourceread.Reference{}, "d", 1, source)
	p := MarkReading{Pose: 1, Document: func() string { return "d" }}
	reject := func(key string) {
		t.Helper()
		if got, ok := book.MarkTarget("r", key, p); ok || got != (ViewTarget{}) {
			t.Fatal(got)
		}
	}
	reject(selected.Ref)
	p.ContentRead = true
	p.Hidden = true
	reject(selected.Ref)
	p.Hidden = false
	reject("expired")
	p.Current = func(repo string, b SourceBinding) bool { return repo == "r" }
	p.Pose = 2
	reject(selected.Ref)
	p.Pose = 1
	if got, ok := book.MarkTarget("r", selected.Ref, p); !ok || got != selected {
		t.Fatal(got)
	}
	reject(book.Remember("i", "r", SourceBinding{}, &sourceread.Reference{}))
	oid := strings.Repeat("a", 40)
	line := collaboration.Anchor{Kind: "line", Old: oid, New: oid, OID: oid, Side: "new", Line: 1, EndLine: 1, Path: "f", Context: LineHash("abc", 1, 1)}
	key := book.Remember("i", "r", SourceBinding{}, &sourceread.Reference{Anchor: line})
	p.Target = func(side string) ViewTarget { return ViewTarget{Kind: "source", Side: side} }
	p.Path, p.Revision = "f", oid
	p.Text = func() string { return "old" }
	reject(key)
	p.Text = func() string { return "abc" }
	if got, ok := book.MarkTarget("r", key, p); !ok || got.Start != 1 || got.Side != "source" {
		t.Fatal(got)
	}
	p.Target = func(side string) ViewTarget { return ViewTarget{Kind: "diff", Side: side} }
	p.Old, p.New = oid, oid
	p.SameLine = func(a collaboration.Anchor) bool { return false }
	reject(key)
	p.SameLine = func(a collaboration.Anchor) bool { return a == line }
	if got, ok := book.MarkTarget("r", key, p); !ok || got.Ref != key || got.Side != "new" {
		t.Fatal(got)
	}
}

func TestMarkProjectionRespectsLayersAndPaintSnapshot(t *testing.T) {
	yes := func() bool { return true }
	no := func() bool { return false }
	if MarkAvailability(false, false, nil, nil) != "author_required" || MarkAvailability(true, true, no, nil) != "view_not_ready" || MarkAvailability(true, true, yes, no) != "available" {
		t.Fatal("admission")
	}
	g := MarkGroup{Number: 1, Page: "p", Pose: 2, Scene: "s", Document: "d", Repository: "r", GrantRevision: 5, Items: []MarkItem{
		{Number: 1, Target: ViewTarget{Kind: "todo-panel"}},
		{Number: 2, Target: ViewTarget{Kind: "file-body"}},
		{Number: 3, Target: ViewTarget{Kind: "diff", Side: "new", Start: 2, End: 3}},
	}}
	live := func(a collaboration.Actor, r string, rev uint64, nav bool) bool { return r == "r" && rev == 5 && !nav }
	matches := func(g MarkGroup) bool {
		return g.Matches("p", 2, func() string { return "s" }, func() string { return "d" }, func() string { return "r" }, no, yes)
	}
	s := State{marks: map[uint64]MarkGroup{1: g, 2: {Page: "old"}}}
	if ActiveMarks(s, false, true, true, nil, nil) != nil || ActiveMarks(s, true, false, true, nil, nil) != nil || ActiveMarks(s, true, true, false, nil, nil) != nil {
		t.Fatal("inactive")
	}
	groups := ActiveMarks(s, true, true, true, matches, live)
	if len(groups) != 1 || len(BodyMarks(groups, false)) != 1 || !slices.Equal(TodoMarkLayers(groups), []int{0}) {
		t.Fatal(groups)
	}
	marks := BodyMarks(groups, true)
	if len(marks) != 2 || !marks[0].Region || marks[1].Side != "new" || marks[1].Start != 2 {
		t.Fatal(marks)
	}
	n := 0
	paint := func() []filebodyview.MarkStatus {
		n++
		return []filebodyview.MarkStatus{{Number: 3, Visibility: "visible"}}
	}
	var out struct {
		Group  MarkGroup
		Schema int `json:"schemaVersion"`
	}
	if err := json.Unmarshal(g.Projection(true, true, live, paint).Data, &out); err != nil || out.Schema != 1 || n != 1 || g.Items[0].Visibility != "" {
		t.Fatal(err, out)
	}
	for i, want := range []string{"visible", "pending_paint", "visible"} {
		if out.Group.Items[i].Visibility != want {
			t.Fatal(out.Group)
		}
	}
	g.Actor.ClientID = collaboration.LocalCLI
	if err := json.Unmarshal(g.Projection(true, false, live, paint).Data, &out); err != nil || out.Schema != 2 || out.Group.Items[2].Visibility != "target_changed" {
		t.Fatal(err, out)
	}
	if err := json.Unmarshal(g.Projection(false, true, nil, nil).Data, &out); err != nil || out.Group.Items[0].Visibility != "target_changed" {
		t.Fatal(err, out)
	}
}
