package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCommitInfoKeepsPeopleInPlaceWhileLocating(t *testing.T) {
	a, p, wait := readingFixture(t)
	creationGit(t, p.repo.Path, "-c", "user.name=Second Person", "-c", "user.email=second@example.test", "commit", "--allow-empty", "--author=First Person <first@example.test>", "-m", "subject line\n\nbody words")
	refreshHistoryLoadFixture(t, a, p)
	readRun(t, a, wait, "history.search", uiCommandArgs{Kind: "message", Query: uiText("")})
	readRun(t, a, wait, "history.select", uiCommandArgs{Mode: "replace", Commits: []string{p.repo.Head}})
	for _, width := range []int{1000, 420} {
		readRun(t, a, wait, "layout.panel", uiCommandArgs{Panel: "commit-info", Visible: uiBool(true)})
		tt := ui.NewTester(func(c *ui.Context) { a.detailView(c, a.current(), p) }, width, 600)
		settleKeyboard(tt)
		author, ok := tt.Find("作者")
		committer, ok2 := tt.Find("提交者")
		if !ok || !ok2 || author.X < 0 || committer.X+committer.W > float32(width) {
			t.Fatal(width, author, committer, tt.Texts())
		}
		for name, email := range map[string]string{"作者": "first@example.test", "提交者": "second@example.test"} {
			if err := tt.RightClick(name); err != nil {
				t.Fatal(err)
			}
			if err := tt.ChooseMenuItem("复制邮箱"); err != nil || tt.Clipboard() != email {
				t.Fatal(name, err, tt.Clipboard())
			}
		}
		readRun(t, a, wait, "history.find", uiCommandArgs{Mode: "locate", Kind: "message", Query: uiText("body")})
		settleKeyboard(tt)
		for name, before := range map[string]ui.Rect{"作者": author, "提交者": committer} {
			if located, _ := tt.Find(name); located != before {
				t.Fatal("locating moved", name, before, located)
			}
		}
		readRun(t, a, wait, "history.find", uiCommandArgs{Mode: "filter"})
	}
}
