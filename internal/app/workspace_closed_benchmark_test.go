package app

import (
	"fmt"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/sessionstate"
)

// A mixed set of short and long traversals. The submitted and applied query
// both belong in every record on disk, even when frozen visits share IDs.
func BenchmarkWorkspaceClosedReadings(b *testing.B) {
	const visits = 80
	state := workspaceState{Version: workspaceVersion, SourceReadings: make(map[string]savedSession)}
	for i, count := range []int{1000, 1200, 600, 50, 100} {
		key := fmt.Sprintf("source-%d", i)
		ids := manyVisitTips(count)
		s := savedSession{Path: "/fixture/" + key, SourceID: key, Trail: savedTrail{Index: visits - 1}}
		for j := range visits {
			query := gitread.Query{Tips: ids}
			p := savedPage{PageID: key, Kind: "history", Path: s.Path, Commit: ids[j%len(ids)], Query: query, RequestedQuery: &QueryFailure{Status: "applied", Kind: "history", Query: query}}
			s.Trail.Visits = append(s.Trail.Visits, p)
		}
		s.Pages = []savedPage{s.Trail.Visits[visits-1]}
		state.SourceReadings[key] = s
	}
	data, err := state.marshalSnapshot(20 << 20)
	if err != nil || len(data) > sessionstate.MaxBytes {
		b.Fatal("invalid fixture", len(data), err)
	}
	b.Run("encode", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(data)))
		for b.Loop() {
			next, err := state.marshalSnapshot(len(data))
			if err != nil || len(next) != len(data) {
				b.Fatal("save", err)
			}
		}
	})
	b.Run("decode", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(data)))
		for b.Loop() {
			var decoded workspaceState
			if err := decoded.UnmarshalJSON(data); err != nil || len(decoded.SourceReadings) != len(state.SourceReadings) || len(decoded.SourceReadings["source-1"].Trail.Visits) != visits {
				b.Fatal("restore", err)
			}
		}
	})
	b.Run("reopen-one", func(b *testing.B) {
		src := state.SourceReadings["source-1"]
		b.ReportAllocs()
		for b.Loop() {
			cloned, err := cloneCatalogReading(src)
			if err != nil || len(cloned.Trail.Visits) != visits || len(cloned.Trail.Visits[visits-1].Query.Tips) != 1200 {
				b.Fatal("reopen", err)
			}
		}
	})
}
