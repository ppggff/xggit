package app

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"
	"xggit/internal/gitread"
	"xggit/internal/versionfiles"
)

func TestVersionFilesRepositoryMeasurement(t *testing.T) {
	path := os.Getenv("XGGIT_BENCH_REPO")
	if os.Getenv("XGGIT_VERSION_FILES_MEASURE") != "1" || path == "" {
		t.Skip("set XGGIT_VERSION_FILES_MEASURE=1 and XGGIT_BENCH_REPO")
	}
	r, err := gitread.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	files, err := r.Tree(context.Background(), r.Head)
	enumeration := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	start = time.Now()
	candidates, snapshot, err := prepareVersionFilesSnapshot(context.Background(), files, r.Identity(), r.Path, "", r.Head)
	build := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	result := map[string]any{"paths": len(candidates), "revision": r.Head, "snapshot": snapshot, "enumerationMs": float64(enumeration.Microseconds()) / 1000, "buildMs": float64(build.Microseconds()) / 1000}
	times := map[string]float64{}
	for _, q := range []string{"", "example", "ex pl", "不存在", "readme"} {
		durations := []int64{}
		for i := 0; i < 7; i++ {
			start = time.Now()
			versionfiles.Rank(candidates, q)
			durations = append(durations, time.Since(start).Microseconds())
		}
		slices.Sort(durations)
		times[q] = float64(durations[len(durations)/2]) / 1000
	}
	result["fuzzyMedianMs"] = times
	data, _ := json.Marshal(result)
	t.Log(string(data))
}
