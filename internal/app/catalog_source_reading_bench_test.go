package app

import (
	"fmt"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

// Prepare the live proposal and its detached reading. Neither session
// installation nor the subsequent Git read is part of this measurement.
func BenchmarkCatalogSourceReading(b *testing.B) {
	for _, count := range []int{0, 1200} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			repo := &gitread.Repo{Path: "/fixture/main", Common: "/fixture/common"}
			saved := savedSession{Path: repo.Path, Pages: []savedPage{{PageID: "main", Kind: "history", Path: repo.Path}}}
			if count > 0 {
				ids := manyVisitTips(count)
				for i := range 80 {
					q := gitread.Query{Tips: ids}
					p := savedPage{PageID: "main", Kind: "history", Path: repo.Path, Query: q, Commit: ids[i], RequestedQuery: &QueryFailure{Status: "applied", Kind: "history", Query: q}}
					saved.Trail.Visits = append(saved.Trail.Visits, p)
				}
				saved.Pages[0] = saved.Trail.Visits[79]
				saved.Trail.Index = 79
			}
			prepared := historyread.Repository{Repo: repo}
			b.ReportAllocs()
			for b.Loop() {
				proposed, got, err := prepareCatalogSourceReading(saved, prepared)
				if err != nil || proposed.repo != repo || len(got.Pages) != 1 || len(got.Pages[0].Query.Tips) != count || len(got.Trail.Visits) != len(saved.Trail.Visits) {
					b.Fatal(err)
				}
			}
		})
	}
}
