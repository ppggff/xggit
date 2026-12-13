package historyread

import (
	"context"
	"errors"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/graph"
)

func TestFoldEligibilitySkipsLinearWindowsAndHonorsCancellation(t *testing.T) {
	cs := []gitread.Commit{{OID: "a", Parents: []string{"b"}}, {OID: "b", Parents: []string{"missing"}}}
	for _, l := range []graph.Layout{graph.Build(cs, nil), graph.BuildIndexed(cs, nil)} {
		got, err := foldEligibility(context.Background(), l, cs)
		if err != nil || got == nil || len(got) != 0 {
			t.Fatal("linear window", got, err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err = foldEligibility(ctx, l, cs); !errors.Is(err, context.Canceled) {
			t.Fatal("ignored cancellation", err)
		}
	}
}
