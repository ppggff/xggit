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
