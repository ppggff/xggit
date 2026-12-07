package app

import (
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"xggit/internal/gitread"
	"xggit/internal/navigationcommand"
	"xggit/internal/navigationui"
	"xggit/internal/navigationview"
	"xggit/internal/workspacenav"
)

func colorContrast(a, b ui.Color) float64 {
	lum := func(c ui.Color) float64 {
		linear := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= .04045 {
				return x / 12.92
			}
			return math.Pow((x+.055)/1.055, 2.4)
		}
		return .2126*linear(c.R) + .7152*linear(c.G) + .0722*linear(c.B)
	}
	x, y := lum(a), lum(b)
	if x < y {
		x, y = y, x
	}
	return (x + .05) / (y + .05)
}
func TestSmallTextColorsRemainReadableOnSelection(t *testing.T) {
	for _, choice := range themeChoices {
		name := choice.id
		theme := appTheme(name)
		for _, selected := range []bool{false, true} {
			bg := theme.Background
			if selected {
				bg = theme.Accent
			}
			if ratio := colorContrast(linkForeground(theme.Dark, selected), bg); ratio < 4.5 {
				t.Fatalf("theme %s selected %v link contrast %.3f", name, selected, ratio)
			}
			for _, status := range []string{"A", "M", "D", "R100", "C100", "U", "?", "submodule", ""} {
				if ratio := colorContrast(statusColor(status, theme.Dark, selected), bg); ratio < 4.5 {
					t.Fatalf("theme %s selected %v status %s contrast %.3f", name, selected, status, ratio)
				}
			}
			if ratio := colorContrast(secondaryForeground(theme, selected), bg); ratio < 4.5 {
				t.Fatalf("secondary contrast %.3f", ratio)
			}
		}
	}
}
func TestWorktreeAndHEADMarkersAreIndependentOfRange(t *testing.T) {
	s := &session{repo: &gitread.Repo{Path: "/repo/current", Branch: "topic/ui"}}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().included = map[string]bool{"refs/heads/topic/ui": true}
	s.current().referenceMode = "selected"
	for _, tc := range []struct {
		r    sideRow
		want string
	}{
		{sideRow{Kind: "worktree", Path: "/repo/current"}, "当前"},
		{sideRow{Kind: "worktree", Path: "/repo/other"}, ""},
		{sideRow{Kind: "branch", Target: "refs/heads/topic/ui"}, "HEAD"},
		{sideRow{Kind: "remote", Target: "refs/remotes/origin/topic/ui"}, ""},
		{sideRow{Kind: "branch", Target: "refs/heads/other"}, ""},
	} {
		if got := sidebarContextMarker(s, tc.r); got != tc.want {
			t.Fatal(tc, got)
		}
	}
	s.repo.Branch = ""
	if sidebarContextMarker(s, sideRow{Kind: "branch", Target: "refs/heads/topic/ui"}) != "" {
		t.Fatal("detached HEAD marked as branch")
	}
}
func TestBranchSuffixStaysVisibleWithoutCoveringActions(t *testing.T) {
	for _, tc := range []struct{ label, suffix string }{
		{"test_dianxin_after_vacuum_opt_11", "_11"},
		{"功能分支修复历史列表显示与颜色的独立版本_12", "_12"},
	} {
		label := tc.label
		head, tail := branchNameParts(label)
		if head+tail != label || tail == "" || !utf8.ValidString(head) || !utf8.ValidString(tail) {
			t.Fatal("invalid name split", head, tail)
		}
		if !strings.HasSuffix(tail, tc.suffix) {
			t.Fatal("suffix lost", tail)
		}
		runtime := navigationui.New()
		frame := navigationview.New(navigationview.Values{Sidebar: navigationview.Sidebar{Scene: "suffix", Token: "suffix", FilterKey: "filter", FilterLifetime: "lifetime", Rows: []navigationview.SidebarRow{{Key: "row", NativeKey: "row", Label: label, LabelHead: head, LabelTail: tail, Reference: true}}}}, nil, nil)
		commands := navigationcommand.BindSidebar(nil, func(navigationcommand.Target) []navigationview.QuickAction {
			return []navigationview.QuickAction{{Key: "action", Label: "action", Text: "action"}}
		})
		tt := ui.NewTester(func(c *ui.Context) { runtime.Sidebar(c, frame, commands) }, 170, 200)
		row, _ := tt.Find(label)
		tt.Move(row.X+2, row.Y+row.H/2)
		suffix, ok := tt.Find(tail)
		if !ok {
			t.Fatal("suffix missing")
		}
		action, ok := tt.Find("action")
		if !ok || suffix.X+suffix.W > action.X+.5 {
			t.Fatal("suffix overlaps action", suffix, action)
		}
	}
}
