package app

import (
	"fmt"
	"strings"
	"testing"
	"xggit/internal/feature/sidebar"
	"xggit/internal/pathlabel"

	"github.com/egoist/mygo/ui"
)

func TestBranchNameRuneBoundariesAndSiblingFocus(t *testing.T) {
	for _, label := range []string{"", strings.Repeat("z", 18), strings.Repeat("x", 19), strings.Repeat("ß", 19), strings.Repeat("Ω", 19), "文件/源目录/表格𐐀emoji🙂" + "\u0301" + "/suffix/0123456789", strings.Repeat("a", 22) + "\xff\xf0\x80", "\xffshort", strings.Repeat("workspace/", 20) + "ref"} {
		runes := []rune(label)
		wantHead, wantTail := label, ""
		if len(runes) > 18 {
			at, cells := len(runes), 0
			for at > 0 {
				width := 1
				if runes[at-1] > 255 {
					width = 2
				}
				if cells+width > 14 {
					break
				}
				cells += width
				at--
			}
			wantHead, wantTail = string(runes[:at]), string(runes[at:])
		}
		head, tail := pathlabel.Split(label)
		if head != wantHead || tail != wantTail {
			t.Fatalf("bad label split for %q: %q + %q", label, head, tail)
		}
	}
	prefix := "topic/中文🙂/long-common-"
	var rows []sideRow
	for _, mid := range []string{"000A", "000B", "002C"} {
		label := prefix + mid + "-0123456789-abcdefgh"
		rows = append(rows, sideRow{Kind: "branch", Target: "refs/heads/" + label, Label: label})
	}
	focus := sidebar.BranchLabelFocus(rows, "")
	for i := range rows {
		if focus[i] != len([]rune(prefix))+3 {
			t.Fatal("sibling focus", focus)
		}
	}
	if got := sidebar.BranchLabelFocus(rows, "🙂/Long"); got[0] != len([]rune("topic/中文"))+1 {
		t.Fatal("query focus", got)
	}
}

func BenchmarkSidebarFrame(b *testing.B) {
	for _, shape := range []string{"closed", "flat", "long", "tree"} {
		for _, render := range []bool{false, true} {
			b.Run(fmt.Sprintf("%s/render=%t", shape, render), func(b *testing.B) {
				kind := shape
				if shape == "long" {
					kind = "flat"
				}
				a, s := sidebarRebuildFixture(kind)
				if shape == "long" {
					for i := range s.refs {
						s.refs[i].Name += "-提交审核-working-state-expansion-same-suffix"
					}
				}
				a.prefs.OperationsDisabled = true
				a.refreshTheme()
				{
					currentPage := s.current()
					currentPage.installPageState(currentPage.WithID("primary"))
				}
				var count int
				tt := ui.NewTester(func(c *ui.Context) {
					c.SetTheme(a.colors.Theme())
					var f sidebarFrame
					if render {
						f, _ = a.renderSidebar(c, s)
					} else {
						f = a.sidebarProjection(c, s)
					}
					count = f.sidebarRows.Len()
				}, 340, 690)
				tt.Frame()
				if count < 2 || shape != "closed" && count < 2400 {
					b.Fatalf("missing rows %d", count)
				}
				b.ReportAllocs()
				for b.Loop() {
					tt.Frame()
				}
			})
		}
	}
}

func BenchmarkBranchFit(b *testing.B) {
	for _, name := range []string{"simple/dev", "topic/feature-branch-fix-new", "topic/" + strings.Repeat("包含中文和emoji🥳", 6) + "/working.go"} {
		b.Run(fmt.Sprint(len(name)), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				pathlabel.Split(name)
			}
		})
	}
}

func BenchmarkFocusSuffix(b *testing.B) {
	rows := make([]sideRow, 2400)
	for i := range rows {
		name := fmt.Sprintf("test-长路径-commit-message-validation-for-%04d-same-last-file.go", i)
		rows[i] = sideRow{Kind: "branch", Label: name, Target: "refs/heads/" + name}
	}
	b.ReportAllocs()
	for b.Loop() {
		if got := sidebar.BranchLabelFocus(rows, ""); len(got) != len(rows) {
			b.Fatal(len(got))
		}
	}
}
