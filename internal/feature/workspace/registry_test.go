package workspace

import (
	"fmt"
	"strings"
	"testing"

	"xggit/internal/feature"
)

type savedTest struct{ Value string }
type scalar int

func (v scalar) Save() int { return int(v) }

type testWire struct{ Value string }
type testOwner struct{ Value string }

func (t testOwner) Save() savedTest     { return savedTest(t) }
func restoreTest(v savedTest) testOwner { return testOwner(v) }

type testBinding = Binding[testOwner, savedTest, testWire]

func testPart() feature.Part { return feature.NewPart("testWire", restoreTest) }
func testRegistryEntry() testBinding {
	return SavedPart[savedTest](20, 10,
		func(src *testOwner, out *savedTest) { out.Value += src.Value },
		func(dst *testOwner, v *savedTest) { dst.Value += v.Value },
		func(v *savedTest, w *testWire) { w.Value += v.Value },
		func(w *testWire, v *savedTest) { v.Value += w.Value })
}

func TestIndependentCheckpointOrdersAndLosslessTranslation(t *testing.T) {
	parts := NewParts([]feature.Part{testPart()})
	entries := []testBinding{
		testRegistryEntry(),
		Coordinate("prefix", 10, 30, func(_ *testOwner, out *savedTest) { out.Value += "before/" },
			func(dst *testOwner, _ *savedTest) { dst.Value += "/after" },
			func(_ *savedTest, w *testWire) { w.Value += "/encoded" }, func(_ *testWire, v *savedTest) { v.Value += "/decoded" }),
		Coordinate[testOwner, savedTest, testWire]("capture", 30, 0, func(_ *testOwner, out *savedTest) { out.Value += "/last" }, nil, nil, nil),
		Coordinate[testOwner, savedTest, testWire]("restore", 0, 20, nil, func(dst *testOwner, _ *savedTest) { dst.Value += "/then" }, nil, nil),
		Coordinate[testOwner, savedTest, testWire]("wire", 0, 0, nil, nil, func(_ *savedTest, w *testWire) { w.Value += "/wire" }, func(_ *testWire, v *savedTest) { v.Value += "/storage" }),
	}
	table := Register(parts, entries...)
	parts.Complete()
	if entries[0].save != 20 || entries[0].restore != 10 {
		t.Fatal("changed registration order")
	}
	clear(entries)
	var saved savedTest
	live := testOwner{"live"}
	table.Capture(&live, &saved)
	var wire testWire
	table.Encode(&saved, &wire)
	var decoded savedTest
	table.Decode(&wire, &decoded)
	if live.Value != "live" || saved.Value != "before/live/last" || wire.Value != saved.Value+"/encoded/wire" || decoded.Value != wire.Value+"/decoded/storage" {
		t.Fatal(live, saved, wire, decoded)
	}
	var next testOwner
	table.Install(&next, &decoded)
	if next.Value != decoded.Value+"/then/after" {
		t.Fatal(next)
	}
	nested := NewParts([]feature.Part{feature.NewPart("child", restoreTest)})
	Register(nested, testRegistryEntry().Nested("child"))
	nested.Complete()
}

func TestCheckpointRegistrationRejectsOmissionsAndConflicts(t *testing.T) {
	part := testPart()
	check := func(name, want string, work func()) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			defer func() {
				if got := fmt.Sprint(recover()); !strings.Contains(got, want) {
					t.Fatalf("want panic with %q, got %q", want, got)
				}
			}()
			work()
		})
	}
	check("scalar", "invalid", func() { NewParts([]feature.Part{feature.NewPart("testWire", func(v int) scalar { return scalar(v) })}) })
	check("zero declaration", "missing workspace saved type", func() { NewParts([]feature.Part{{}}) })
	check("empty record", "invalid", func() { NewParts([]feature.Part{feature.NewPart("", restoreTest)}) })
	check("duplicate", "repeated", func() { NewParts([]feature.Part{part, part}) })
	check("absent", "missing", func() { NewParts([]feature.Part{part}).Complete() })
	check("unknown", "unregistered", func() { Register(NewParts(nil), testRegistryEntry()) })
	check("wrong record", "unregistered", func() { Register(NewParts([]feature.Part{part}), testRegistryEntry().Nested("other")) })
	check("used twice", "reused", func() {
		p := NewParts([]feature.Part{part})
		Register(p, testRegistryEntry())
		Register(p, testRegistryEntry())
	})
	check("empty key", "invalid", func() { Register(NewParts(nil), testBinding{}) })
	check("repeat key", "repeated", func() { Register(NewParts([]feature.Part{part}), testRegistryEntry(), testRegistryEntry()) })
	for name, f := range map[string]func(*testBinding){
		"negative capture": func(b *testBinding) { b.save = -1 }, "negative install": func(b *testBinding) { b.restore = -1 },
		"zero capture": func(b *testBinding) { b.save = 0 }, "zero install": func(b *testBinding) { b.restore = 0 },
		"missing capture": func(b *testBinding) { b.capture = nil }, "missing install": func(b *testBinding) { b.install = nil },
		"missing encode": func(b *testBinding) { b.encode = nil }, "missing decode": func(b *testBinding) { b.decode = nil },
		"part without wire":    func(b *testBinding) { b.encode, b.decode = nil, nil },
		"part without capture": func(b *testBinding) { b.save, b.capture = 0, nil },
		"part without install": func(b *testBinding) { b.restore, b.install = 0, nil },
		"empty coordination":   func(b *testBinding) { *b = testBinding{name: "empty"} },
	} {
		check(name, "incomplete", func() { b := testRegistryEntry(); f(&b); Register(NewParts([]feature.Part{part}), b) })
	}
	for _, save := range []bool{true, false} {
		check(fmt.Sprint("order", save), "ambiguous", func() {
			b := testRegistryEntry()
			b.part = nil
			b.name = "coordination"
			if save {
				b.restore++
			} else {
				b.save++
			}
			Register(NewParts([]feature.Part{part}), testRegistryEntry(), b)
		})
	}
}

func TestWorkspaceFieldBindingsRetainAdjacentValuesAndRecordOrder(t *testing.T) {
	type saved struct {
		Left, Right string
		Value       savedTest
	}
	type row struct{ Left, Right, Value string }
	type owner struct{}
	bind := func(*owner, *saved) {}
	field := func(v *saved) *savedTest { return &v.Value }
	encode := func(s *savedTest, w *row) { w.Value = s.Value }
	decode := func(w *row, s *savedTest) { s.Value = w.Value }
	get := func(s *saved) savedTest { return savedTest{s.Left} }
	put := func(s *saved, v savedTest) { s.Left = v.Value }
	store := func(v savedTest, w *row) { w.Left = v.Value }
	load := func(w *row) savedTest { return savedTest{w.Left} }
	for _, projected := range []bool{true, false} {
		parts := NewParts([]feature.Part{feature.NewPart("row", restoreTest)})
		var table Table[owner, saved, row]
		if projected {
			table = Register(parts, Projected(1, 1, bind, bind, get, put, store, load), Member[savedTest, owner]("other", 0, 0, nil, nil, field, encode, decode))
		} else {
			table = Register(parts, Embedded(1, 1, bind, bind, field, encode, decode), Section[savedTest, owner]("other", 0, 0, nil, nil, get, put, store, load))
		}
		parts.Complete()
		src := saved{"left", "unchanged", savedTest{"content"}}
		w := row{Right: "wire"}
		table.Encode(&src, &w)
		dst := saved{Right: "retained"}
		table.Decode(&w, &dst)
		if dst.Left != "left" || dst.Value.Value != "content" || dst.Right != "retained" || src.Right != "unchanged" || w.Right != "wire" {
			t.Fatal(src, w, dst)
		}
	}
	for _, bad := range []func(){
		func() { Embedded(1, 1, bind, bind, nil, encode, decode) },
		func() { Member("other", 1, 1, bind, bind, field, nil, decode) },
		func() { Projected(1, 1, bind, bind, get, nil, store, load) },
		func() { Section("other", 1, 1, bind, bind, get, put, store, nil) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("registered incomplete codec")
				}
			}()
			bad()
		}()
	}
}

func TestChildFillsExistingRecordAndRejectsAnUnregisteredTable(t *testing.T) {
	type child struct{ N int }
	type childWire struct{ N int }
	type state struct{ Panels child }
	type wire struct{ Panels childWire }
	type owner struct{}
	var from *child
	var to *childWire
	parts := NewParts(nil)
	nested := Register(parts, Coordinate[owner]("n", 0, 0, nil, nil, func(s *child, w *childWire) { from, to = s, w; w.N = s.N }, func(w *childWire, s *child) { from, to = s, w; s.N = w.N }))
	saved := func(v *state) *child { return &v.Panels }
	encoded := func(v *wire) *childWire { return &v.Panels }
	root := Register(parts, Child("panels", 0, 0, nil, nil, saved, encoded, nested))
	src := state{child{21}}
	var out wire
	root.Encode(&src, &out)
	if from != &src.Panels || to != &out.Panels || out.Panels.N != 21 {
		t.Fatal("temporary child or lost value")
	}
	var decoded state
	root.Decode(&out, &decoded)
	if from != &decoded.Panels || to != &out.Panels || decoded != src {
		t.Fatal("decoded into a temporary record")
	}
	defer func() {
		if recover() == nil {
			t.Fatal("unregistered child accepted")
		}
	}()
	Child("panels", 0, 0, nil, nil, saved, encoded, Table[owner, child, childWire]{})
}

func TestRefreshAndCheckpointTakeTheSameUnderlyingReading(t *testing.T) {
	parts := NewParts([]feature.Part{testPart()})
	table := Register(parts, testRegistryEntry())
	parts.Complete()
	live := &testOwner{Value: "inspected"}
	for _, covered := range []bool{true, false} {
		original := savedTest{Value: "underlying"}
		got := table.CaptureReading(live, func(p *testOwner) (savedTest, bool) {
			if p != live {
				t.Fatal("foreign page")
			}
			return original, covered
		})
		expected := "inspected"
		if covered {
			expected = "underlying"
		}
		if got.Value != expected {
			t.Fatalf("covered %t got %v", covered, got)
		}
		got.Value = "other"
		if original.Value != "underlying" || live.Value != "inspected" {
			t.Fatal("changed input")
		}
	}
}
