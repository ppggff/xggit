package undo

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestProvenanceAndGroupValidation(t *testing.T) {
	g := cohort(1)
	x := record("ID")
	x.Meta.Group = &g
	x.Meta.Latest = CloneReference(x.Meta.Origin)
	x.Meta.Latest.CommandID, x.Meta.Latest.Effect = "history.redo", "redo.applied"
	if !reflect.DeepEqual(Normalize(x, "edit.applied"), x) || !x.Meta.Origin.Valid(Key(x)) || !ValidGroup(nil) || !ValidGroup(&g) || !SameGroup(nil, nil) {
		t.Fatal("refused valid metadata")
	}
	if !Identity("aB1.-_:", 7) || Identity("", 1) || Identity("ab", 1) || Identity("α", 2) || Identity("a/", 2) {
		t.Fatal("identity syntax")
	}
	for name, edit := range map[string]func(*Reference){
		"version":   func(r *Reference) { r.Version = 2 },
		"sequence":  func(r *Reference) { r.Sequence = 0 },
		"operation": func(r *Reference) { r.OperationID = "?" }, "command": func(r *Reference) { r.CommandID = strings.Repeat("x", 129) },
		"effect": func(r *Reference) { r.Effect = "" }, "run": func(r *Reference) { r.Token.Run = "" }, "id": func(r *Reference) { r.ExecutionID = "x/y" },
		"payload": func(r *Reference) { r.PayloadKey = "bad" },
	} {
		for _, origin := range []bool{true, false} {
			c := x.Detached()
			ref := c.Meta.Latest
			if origin {
				ref = c.Meta.Origin
			}
			edit(ref)
			adjusted := Normalize(c, "edit.applied")
			if ref.Valid(Key(c)) || (adjusted.Meta.Origin == nil) != origin || (adjusted.Meta.Latest == nil) == origin || (adjusted.Meta.Group == nil) != origin || !SamePayload(c, adjusted) {
				t.Fatal("invalid provenance", name, origin, adjusted.Meta)
			}
		}
	}
	for _, id := range []string{"bad id", "", "/"} {
		v := x
		v.Meta.ID = id
		got := Normalize(v, "edit.applied")
		if got.Meta.ID != "" || got.Meta.Latest != nil || got.Meta.Origin != nil || got.Meta.Group != nil || Key(got) != Key(x) {
			t.Fatal(got.Meta)
		}
	}
	altered := Normalize(x, "other")
	if altered.Meta.Origin != nil || altered.Meta.Group != nil || altered.Meta.Latest == nil {
		t.Fatal(altered.Meta)
	}
	for _, tc := range []struct {
		command, effect string
		ok              bool
	}{
		{"history.undo", "undo.applied", true}, {"history.redo", "redo.applied", true}, {"history.undo", "redo.applied", false}, {"history.redo", "undo.applied", false}, {"other", "redo.applied", false},
	} {
		v := x.Detached()
		v.Meta.Latest.CommandID, v.Meta.Latest.Effect = tc.command, tc.effect
		v.Meta.Latest.OperationID = ""
		got := Normalize(v, "edit.applied")
		if (got.Meta.Latest != nil) != tc.ok || got.Meta.Origin == nil {
			t.Fatal(tc, got.Meta)
		}
	}
	for i, edit := range []func(*Group){
		func(g *Group) { g.Root = "" }, func(g *Group) { g.Root = strings.Repeat("x", 81) },
		func(g *Group) { g.Definition = "x" }, func(g *Group) { g.Definition = "user.bad?" },
		func(g *Group) { g.Revision = 0 }, func(g *Group) { g.Name = strings.Repeat("x", 129) },
		func(g *Group) { g.Count = 0 }, func(g *Group) { g.Count = 51 },
	} {
		v := x.Detached()
		edit(v.Meta.Group)
		got := Normalize(v, "edit.applied")
		if ValidGroup(v.Meta.Group) || got.Meta.Group != nil || got.Meta.Origin == nil || got.Meta.Latest == nil || !SamePayload(v, got) {
			t.Fatal("group", i, got)
		}
	}
	noLinks := example{Data: []string{"legacy"}}
	if !reflect.DeepEqual(Normalize(noLinks, ""), noLinks) || Describe([]example{noLinks}).Linked {
		t.Fatal("invented legacy provenance")
	}
}

func TestIndependentEncodingLimits(t *testing.T) {
	if Capacity != 50 || PayloadLimit != 256<<10 || ProvenanceLimit != 4<<10 {
		t.Fatal("wire limits")
	}
	c := record("x")
	c.Data = []string{strings.Repeat("a", PayloadLimit-4)}
	if !Fits(c) {
		t.Fatal("refused exact payload limit")
	}
	c.Data[0] += "x"
	if Fits(c) {
		t.Fatal("accepted oversized payload")
	}
	c = example{}
	data, _ := json.Marshal(struct {
		ID             string
		Origin, Latest *Reference
		Group          *Group
	}{})
	c.Meta.ID = strings.Repeat("x", ProvenanceLimit-len(data))
	if !Fits(c) {
		t.Fatal("refused exact metadata limit")
	}
	c.Meta.ID += "x"
	if Fits(c) {
		t.Fatal("accepted oversized metadata")
	}
}

type invalidRecord struct{ example }

func (v invalidRecord) Detached() invalidRecord               { return v }
func (v invalidRecord) WithMetadata(m Metadata) invalidRecord { v.Meta = m; return v }
func (invalidRecord) InversePayload() any                     { return func() {} }

func TestIndependentLegacyLinks(t *testing.T) {
	orig := record("entry")
	moved := orig.Detached()
	moved.Meta.ID = "other"
	if SamePayload(moved, orig) || Fits(invalidRecord{}) {
		t.Fatal("mismatched id or invalid encoding admitted")
	}
	if !(*Reference)(nil).Valid("") {
		t.Fatal("empty legacy association refused")
	}
	onlyOrigin := Normalize(orig, "edit.applied")
	if !reflect.DeepEqual(onlyOrigin, orig) {
		t.Fatal("origin alone removed")
	}
	onlyLatest := orig.Detached()
	onlyLatest.Meta.Latest, onlyLatest.Meta.Origin = onlyLatest.Meta.Origin, nil
	onlyLatest.Meta.Latest.CommandID, onlyLatest.Meta.Latest.Effect = "history.undo", "undo.applied"
	if got := Normalize(onlyLatest, "edit.applied"); !reflect.DeepEqual(got, onlyLatest) {
		t.Fatal("latest without origin removed", got)
	}
	onlyLatest.Meta.Latest.PayloadKey = "bad"
	if got := Normalize(onlyLatest, "edit.applied"); got.Meta.Latest != nil || got.Meta.Origin != nil {
		t.Fatal("damaged latest not removed")
	}
}

func TestDecodeBoundsOriginalSuffixAndReadyState(t *testing.T) {
	var values []example
	for range Capacity - 3 {
		values = append(values, record("good"))
	}
	oversize := record("large")
	oversize.Data = []string{strings.Repeat("x", PayloadLimit)}
	damaged := record("link")
	damaged.Meta.Origin.Version = 9
	values = append([]example{record("evicted"), record("unknown"), oversize}, values...)
	values = append(values, damaged)
	read := func(v example) (example, string) {
		if v.Meta.ID == "unknown" {
			return v, ""
		}
		return v, "edit.applied"
	}
	retained := Decode(values, read)
	if len(retained) != Capacity-2 || retained[0].Meta.ID != "good" || retained[len(retained)-1].Meta.ID != "link" || retained[len(retained)-1].Meta.Origin != nil {
		t.Fatal("loaded incorrect suffix", len(retained))
	}
	if len(Decode(values[:1], read)) != 1 || Decode([]example{}, read) != nil {
		t.Fatal("empty or short snapshot")
	}
	s := Restore(Saved[example]{Undo: retained, Redo: []example{oversize}})
	if top, why := s.Next(false, true); why != "正在恢复筛选…" || top.Meta.ID != "" {
		t.Fatal(top.Meta, why)
	}
	if top, why := s.Next(false, false); why != "" || top.Meta.ID != "link" {
		t.Fatal(top.Meta, why)
	}
	if top, why := s.Next(true, false); why != "逆向载荷无效或不支持" || top.Meta.ID != "large" {
		t.Fatal(top.Meta, why)
	}
	if _, why := stack().Next(false, false); why != "没有可撤销的操作" {
		t.Fatal(why)
	}
}
