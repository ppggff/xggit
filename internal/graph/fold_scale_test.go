package graph

import (
	"fmt"
	"testing"
	"xggit/internal/gitread"
)

func BenchmarkLayoutFoldEligibility(b *testing.B) {
	for _, kind := range []string{"linear", "merge", "boundary", "reordered"} {
		b.Run(kind, func(b *testing.B) {
			cs := make([]gitread.Commit, 65536)
			for i := range cs {
				cs[i].OID = fmt.Sprintf("%040x", i+1)
			}
			for i := 0; i+1 < len(cs); i++ {
				cs[i].Parents = []string{cs[i+1].OID}
				if kind != "linear" && i%128 == 0 {
					cs[i].Parents = []string{cs[i+2].OID, cs[i+1].OID}
				} else if kind == "boundary" && i%128 == 16 {
					cs[i].Parents = []string{fmt.Sprintf("external-%d", i)}
				}
			}
			if kind == "reordered" {
				cs[400], cs[410] = cs[410], cs[400]
			}
			l := BuildIndexed(cs, nil)
			b.ReportAllocs()
			for b.Loop() {
				index := l.FoldIndex(cs)
				n := 0
				for _, co := range cs {
					if len(co.Parents) == 2 && index.CanFold(co.OID) {
						n++
					}
				}
				if n != 0 && kind == "linear" || n != 512 && kind != "linear" {
					b.Fatal("invalid fold count", n)
				}
			}
		})
	}
}
