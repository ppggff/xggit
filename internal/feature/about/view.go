package about

import (
	"github.com/egoist/mygo/ui"

	"xggit/internal/buildinfo"
	"xggit/internal/updatesview"
)

// Summary is what the state query says about the window.
type Summary struct {
	HasReleaseNotes bool   `json:"hasReleaseNotes"`
	Token           string `json:"token,omitempty"`
}

func (s State) Summary(run string) Summary {
	return Summary{HasReleaseNotes: s.HasNotes(), Token: s.Token(run)}
}

// View describes the window in this run of the application.
func (s State) View(run string, link ui.Color, text func(string) string) updatesview.Snapshot {
	token := s.Token(run)
	values := updatesview.Values{
		Open: s.open, Scene: token, Token: token, Width: 550,
		Title: text("关于 xggit"), NotesTitle: text("本版本更新说明"),
		Version: "xggit " + buildinfo.Version, BuildLabel: buildinfo.Label(text), LinkText: link,
		Notes:    s.notes,
		Project:  updatesview.Link{Kind: updatesview.OpenProject, Key: "repository", Label: "github.com/ppggff/xggit"},
		Releases: updatesview.Link{Kind: updatesview.OpenReleases, Key: "releases", Label: text("全部发布记录")},
	}
	var lines []updatesview.Line
	if !s.HasNotes() {
		lines = append(lines, updatesview.Line{Section: updatesview.Status, Text: text("此构建未附带发布说明"), Muted: true, Small: true})
	}
	if s.failure != "" {
		lines = append(lines, updatesview.Line{Section: updatesview.Errors, Text: s.failure, Danger: true})
	}
	return updatesview.New(values, lines, map[string]string{"关闭": text("关闭"), "更新说明": text("更新说明")})
}
