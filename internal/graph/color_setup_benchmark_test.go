package graph

import (
	"fmt"
	"testing"

	"xggit/internal/gitread"
)

func BenchmarkColorConstruction(b *testing.B) {
	for _, kind := range []string{"disconnected", "many-tips", "chain"} {
		cs := make([]gitread.Commit, 32768)
		for i := range cs {
			cs[i].OID = fmt.Sprintf("%040x", i+1)
		}
		for i := range cs {
			if i+1 == len(cs) {
				continue
			}
			if kind == "disconnected" {
				cs[i].Parents = []string{"absent"}
				continue
			}
			if kind == "many-tips" && i%4 == 3 {
				continue
			}
			cs[i].Parents = []string{cs[i+1].OID}
		}
		b.Run(kind, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				current := BuildIndexed(cs, nil)
				if len(current.Rows) != len(cs) {
					b.Fatal(current.Lanes)
				}
			}
		})
	}
}
