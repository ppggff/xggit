package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFullCommitMessageCanCopyAndDismiss(t *testing.T) {
	a, p, _ := readingFixture(t)
	a.messagePanel = a.messagePanel.WithOpen(true)
	a.messagePanel = a.messagePanel.WithCommit(p.Commit())
	message := a.messagePanel.Commit()
	message.Message = "Subject\n\n" + strings.Repeat("long body\n", 120)
	a.messagePanel = a.messagePanel.WithCommit(message)
	p.installPageState(p.WithCommit(a.messagePanel.Commit()))
	tt := ui.NewTester(a.commitMessageView, 900, 700)
	if err := tt.Click("复制完整 message"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != a.messagePanel.Commit().Message {
		t.Fatal("message truncated")
	}
	tt.Key(0, ui.KeyEscape)
	if a.messagePanel.Open() {
		t.Fatal("Escape did not dismiss")
	}
}
