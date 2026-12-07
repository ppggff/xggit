package app

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
)

func TestFullCommitMessageCanCopyAndDismiss(t *testing.T) {
	a, p, _ := readingFixture(t)
	a.messageOpen = true
	a.messageCommit = p.commit
	a.messageCommit.Message = "Subject\n\n" + strings.Repeat("long body\n", 120)
	p.commit = a.messageCommit
	tt := ui.NewTester(a.commitMessageView, 900, 700)
	if err := tt.Click("复制完整 message"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != a.messageCommit.Message {
		t.Fatal("message truncated")
	}
	tt.Key(0, ui.KeyEscape)
	if a.messageOpen {
		t.Fatal("Escape did not dismiss")
	}
}
