package viewui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

func TestMiddleLocationPreservesBothEndsAndFullValue(t *testing.T) {
	for _, value := range []string{"ssh://git@build-team-alpha-production-east.example:2222/", "/srv/项目/很长的中间目录/服务-api", "short"} {
		t.Run(value, func(t *testing.T) {
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Width(100).Children(func() { MiddleText(c, value, 11) })
			}, 220, 100)
			tt.Frame()
			var shown string
			for _, text := range tt.Texts() {
				if strings.Contains(text, "…") || text == value {
					shown = text
				}
			}
			if shown == "" || !utf8.ValidString(shown) {
				t.Fatal("missing or invalid text", shown)
			}
			if value != "short" && (!strings.Contains(shown, "…") || !strings.HasPrefix(value, strings.Split(shown, "…")[0]) || !strings.HasSuffix(value, strings.Split(shown, "…")[1])) {
				t.Fatal("location lost its identifying ends", shown)
			}
		})
	}
}

func TestMiddleFitWidthAndUTF8(t *testing.T) {
	for _, width := range []float32{15, 30, 80, 120, 500} {
		ui.NewTester(func(c *ui.Context) {
			value := "ssh://用户@主机/项目/服务-api"
			shown := MiddleFit(c, value, width, 11)
			measured, _ := c.MeasureText(0, ui.Span{Text: shown, Size: 11})
			if !utf8.ValidString(shown) || measured > width {
				t.Fatal("invalid width/encoding", width, shown)
			}
		}, 600, 100)
	}
}

func TestPickerLabelRetainsDirectoryAndRuneMatches(t *testing.T) {
	ui.NewTester(func(c *ui.Context) {
		prefix := strings.Repeat("项目/", 20)
		end := "/src/components/filters/FilterOptions.go"
		for _, dir := range []string{"client-alpha", "client-beta", "移动客户端"} {
			path := prefix + dir + end
			var marks []int
			for i := range []rune(dir) {
				marks = append(marks, utf8.RuneCountInString(prefix)+i)
			}
			name, positions := PickerLabel(c, path, "", marks, 280)
			var got []rune
			for _, i := range positions {
				got = append(got, []rune(name)[i])
			}
			if string(got) != dir || !strings.HasSuffix(name, "FilterOptions.go") {
				t.Fatal(name, positions)
			}
			name, _ = PickerLabel(c, path, dir+end, nil, 280)
			if !strings.Contains(name, dir) {
				t.Fatal("missing distinguishing part", name)
			}
		}
	}, 310, 130)
}
