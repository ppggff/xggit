package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"xggit/internal/gitread"
)

func TestCheckpointLongVisitTipsMatchDetachedWireEncoding(t *testing.T) {
	ids := manyVisitTips(largeVisitTips + 15)
	ids[2] = "\x00<ref&>\u2028\u2029"
	ids[4] = "invalid\xffname"
	ids[6] = "分支/版本"
	changed := slices.Clone(ids)
	changed[55], changed[56] = changed[56], changed[55]
	input := savedSession{Trail: savedTrail{Index: 2}}
	for _, requested := range [][]string{ids, changed, nil, {}, ids[:1]} {
		input.Trail.Visits = append(input.Trail.Visits, savedPage{PageID: "large", Path: "/p", Query: gitread.Query{Tips: ids, Exact: []string{"active"}}, RequestedQuery: &QueryFailure{Query: gitread.Query{Tips: requested}}, FailedQuery: &QueryFailure{Query: gitread.Query{Tips: changed, Text: "failed"}}})
	}
	input.Trail.Visits = append(input.Trail.Visits, savedPage{PageID: "other", Query: gitread.Query{Tips: changed}}, savedPage{PageID: "small", Query: gitread.Query{Tips: ids[:3]}})
	v := workspaceState{Version: workspaceVersion, Sessions: []savedSession{input}, SourceReadings: map[string]savedSession{"<闭合&>": input}}
	wire := encodeState(v)
	want, err := json.Marshal(wire)
	if err != nil {
		t.Fatal(err)
	}
	first, err := v.marshalSnapshot(64 << 10)
	if err != nil || !bytes.Equal(want, first) {
		t.Fatal("first encoding changed the schema", err)
	}
	wire.Sessions[0].Trail.Visits[0].Query.Tips[0] = "wire"
	wire.SourceReadings["<闭合&>"].Trail.Visits[1].RequestedQuery.Query.Tips[0] = "replaced"
	check, err := json.Marshal(encodeState(v))
	if err != nil || !bytes.Equal(want, check) {
		t.Fatal("ordinary DTO aliases a frozen record", err)
	}
	ids[1] = "next"
	changed[2] = "edited"
	next, err := v.marshalSnapshot(max(len(first), 64<<10))
	expected, _ := json.Marshal(encodeState(v))
	if err != nil || bytes.Equal(next, first) || !bytes.Equal(first, want) || !bytes.Equal(next, expected) {
		t.Fatal("checkpoint lifetime changed", err)
	}
	v.Sessions[0].SidePosition.Offset = math.Inf(1)
	if partial, err := v.marshalSnapshot(64 << 10); err == nil || partial != nil || !bytes.Equal(first, want) {
		t.Fatal("partial checkpoint published on error")
	}
}

func TestWorkspaceFirstCheckpointUsesOnlyInstalledV2Size(t *testing.T) {
	for _, version := range []int{1, workspaceVersion, 999} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("XGGIT_STATE_DIR", dir)
			dest := filepath.Join(dir, "workspace")
			if err := os.MkdirAll(dest, 0700); err != nil {
				t.Fatal(err)
			}
			v := workspaceState{Version: version}
			v.Panels.PathInput = strings.Repeat("<测试>&\n", 12000)
			data, err := v.MarshalJSON()
			if err != nil || len(data) <= 64<<10 {
				t.Fatal("workspace fixture", err)
			}
			if err := os.WriteFile(filepath.Join(dest, "session.json"), data, 0600); err != nil {
				t.Fatal(err)
			}
			a := &App{prefs: defaults()}
			a.loadWorkspace()
			defer a.resume.store.Close()
			if version != workspaceVersion {
				if a.resume.snapshotBytes != 0 || a.resume.blocked != (version != 1) {
					t.Fatal("hint from old or rejected data")
				}
				if version == 1 && !bytes.Equal(a.resume.legacySchema, data) {
					t.Fatal("legacy backup lost")
				}
				return
			}
			if a.resume.snapshotBytes != len(data) || a.resume.blocked || !a.resume.persisted {
				t.Fatal("missing hint from installed v2")
			}
			snapshot, err := v.marshalSnapshot(a.resume.snapshotBytes)
			if err != nil || !bytes.Equal(snapshot, data) {
				t.Fatal("changed the first encoding", err)
			}
		})
	}
}
