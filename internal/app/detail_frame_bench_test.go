package app

import (
	"strings"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"

	"github.com/egoist/mygo/ui"
)

func BenchmarkDetailFrameProjection(b *testing.B) {
	for _, tc := range []struct {
		name string
		kind pagekind.Kind
		open bool
	}{
		{"collapsed", pagekind.History, false}, {"expanded", pagekind.History, true}, {"comparison", pagekind.Compare, true}, {"working", pagekind.Working, false},
	} {
		b.Run(tc.name, func(b *testing.B) {
			a := navFixture()
			a.refreshTheme()
			s := a.current()
			p := s.current()
			first, second := strings.Repeat("a", 40), strings.Repeat("b", 40)
			co := gitread.Commit{OID: second, Author: "Developer", Time: 100000, Message: "Change result\n\n" + strings.Repeat("body of message ", 32), Parents: []string{first}}
			old := gitread.Commit{OID: first, Author: "Developer", Time: 9999, Message: "Earlier result"}
			p.installPageState(p.WithKind(tc.kind).WithCommit(co).WithComparison(gitread.Comparison{Old: first, New: second}))
			p.timeline = p.timeline.WithQuery(gitread.Query{Kind: "提交信息", Text: "result"}).Selecting([]string{second})
			p.installDetailState(p.info.WithInfo(tc.open))
			p.compare = p.compare.WithEnds([2]gitread.Commit{old, co})
			ran := false
			_ = ui.NewTester(func(c *ui.Context) {
				if ran {
					return
				}
				ran = true
				if f := a.projectDetail(c, s, p, true); len(f.requests) == 0 {
					b.Fatal("missing detail controls")
				}
				b.ReportAllocs()
				for b.Loop() {
					_ = a.projectDetail(c, s, p, true)
				}
			}, 1280, 800)
			if !ran {
				b.Fatal("missing projection")
			}
		})
	}
}
