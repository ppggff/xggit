package app

import (
	"errors"
	"strings"
	"testing"
	"time"
	"xggit/internal/operation"

	"xggit/internal/cmdexec"
	"xggit/internal/shellui"

	"github.com/egoist/mygo/ui"
)

func TestShellNoticeOverlayKeepsLayoutAndArchivesDismissedFailure(t *testing.T) {
	a, _, _ := operationFixture(t)
	tester := ui.NewTester(a.shellView, 1100, 720)
	settleKeyboard(tester)
	before, ok := tester.Find("Divider")
	if !ok {
		t.Fatal("missing workspace divider")
	}
	a.reportWorkspaceSaveResult(errors.New("owned test failure"))
	tester.Frame()
	after, _ := tester.Find("Divider")
	launcher, found := tester.Find("收起通知")
	if before != after || !found || launcher.X < 850 || launcher.Y < 620 {
		t.Fatal("notification displaced workspace or was not in the bottom-right", before, after, launcher)
	}
	id := a.UIState().Notifications.ActiveID
	tester.Advance(5 * time.Second)
	if _, ok := tester.Find("关闭通知"); !ok {
		t.Fatal("actionable failure expired")
	}
	roots := a.commands.Len()
	if err := tester.Click("收起通知"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tester.Find("保存会话失败：owned test failure"); ok {
		t.Fatal("collapse left the current failure visible")
	}
	if got := a.UIState().Notifications; got.ActiveID != id || got.Count != 1 || a.commands.Len() != roots {
		t.Fatal("collapse changed the active failure, history, or commands", got)
	}
	a.reportWorkspaceSaveResult(nil)
	tester.Frame()
	a.reportWorkspaceSaveResult(errors.New("replacement failure"))
	tester.Frame()
	if _, ok := tester.Find("关闭通知"); ok {
		t.Fatal("a new failure opened the collapsed notification panel")
	}
	if err := tester.Click("通知：有未读错误"); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"关闭通知", "保存会话失败：replacement failure", "保存会话失败：owned test failure"} {
		if _, ok := tester.Find(label); !ok {
			t.Fatal("expanded panel is missing", label)
		}
	}
	if err := tester.Click("收起通知"); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"关闭通知", "保存会话失败：replacement failure", "保存会话失败：owned test failure"} {
		if _, ok := tester.Find(label); ok {
			t.Fatal("collapsed panel still shows", label)
		}
	}
	if err := tester.Click("通知记录"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("关闭通知"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if a.UIState().Notifications.ActiveID != "" || a.notices.WorkspaceError() == "" {
		t.Fatal("dismissal did not preserve underlying failure")
	}
	if _, ok := tester.Find("保存会话失败：owned test failure"); !ok {
		t.Fatal("dismissed failure missing from history")
	}
	if err := tester.Click("收起通知"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tester.Find("保存会话失败：owned test failure"); ok {
		t.Fatal("collapsed history remained visible")
	}
	a.reportWorkspaceSaveResult(nil)
	tester.Frame()
	a.reportWorkspaceSaveResult(errors.New("owned test failure"))
	tester.Frame()
	state := a.UIState().Notifications
	if state.ActiveID == id || state.Count != 3 || a.ExecuteUICommand(a.pageExportRequest("panel.close", panelExample{Panel: "notification", ProjectionToken: id})).Status != "rejected" {
		t.Fatal("new failure adopted original dismissal", state)
	}
}

func TestShellTransientNoticeExpiresWithoutArchivingAndKeepsLegacyHistory(t *testing.T) {
	a, _, _ := operationFixture(t)
	ensureUndoStorage(t, a)
	tester := ui.NewTester(a.shellView, 1100, 720)
	a.notices = a.notices.Restore([]notificationRecord{{ID: "legacy-copy", Kind: "copied", At: tester.Now()}})
	a.notices = a.notices.Feedback("copied", "", tester.Now(), operation.Token)
	tester.Frame()
	if _, ok := tester.Find("已复制"); !ok {
		t.Fatal("feedback not visible")
	}
	tester.Advance(5 * time.Second)
	if _, ok := tester.Find("已复制"); ok {
		t.Fatal("feedback did not expire")
	}
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	a.resume.store.Close()
	var b App
	b.loadWorkspace()
	if b.resume != nil && b.resume.store != nil {
		defer b.resume.store.Close()
	}
	if got := b.UIState().Notifications; got.Count != 1 || got.ActiveID != "" || got.HasCurrentError || b.notices.At(0).ID != "legacy-copy" || b.commands.Len() != 0 {
		t.Fatal("history lost or restored as active", got)
	}
}

func TestUpdatesToolbarKeepsBackgroundFileBodyWithoutFalseNotice(t *testing.T) {
	a, p, _ := readingFixture(t)
	a.prefs.ToolbarOrder = []string{"app.updates", "settings.open", "diagnostics.open"}
	tester := ui.NewTester(a.view, 1380, 920)
	tester.SetTitleBar(ui.TitleBar{Left: 69, Height: 38})
	settleKeyboard(tester)
	body := a.fileBodyMount.page
	original := p.fileBodyReadingValue()
	if body != p {
		t.Fatal("file body not mounted")
	}
	if err := tester.Click("快捷入口 · 版本与更新"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tester)
	if !a.updates.State.Open() || a.fileBodyMount.page != body || a.error != "" || a.UIState().Notifications.Count != 0 {
		t.Fatal("opening updates failed or invalidated the background reader", a.updates.State.Open(), a.error)
	}
	result := a.ExecuteUICommand(a.pageExportRequest("reader.control", readerInput{Scope: "page", Mode: "find.open"}))
	if result.Error == nil || !strings.Contains(result.Error.Message, "请先关闭当前面板") {
		t.Fatal("formal reader admission no longer respects the modal", result)
	}
	if err := tester.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tester)
	if a.updates.State.Open() || a.fileBodyMount.page != body || p.fileBodyReadingValue().Diff.Y != original.Diff.Y {
		t.Fatal("closing updates changed the file reader")
	}
}

func TestNoticeErrorMarkerTracksSourceNotDismissalOrHistory(t *testing.T) {
	var a App
	now := time.Now()
	a.notices = a.notices.Restore([]notificationRecord{{ID: "old", Kind: "application", Message: "old failure", At: now}})
	a.observeShellNotices(now)
	if a.notificationUIState().HasCurrentError {
		t.Fatal("history became current error")
	}
	a.error = "current failure"
	a.observeShellNotices(now)
	id := a.notices.Active(now).ID
	a.dismissNotice(id)
	if state := a.notificationUIState(); !state.HasCurrentError || state.HasUnreadError || a.notices.Active(now).ID != "" {
		t.Fatal("dismissal cleared source marker")
	}
	a.error = ""
	a.observeShellNotices(now)
	if a.notificationUIState().HasCurrentError || a.notices.Count() != 2 {
		t.Fatal("resolution lost history or retained marker")
	}
	for a.notices.Count() < noticeHistoryLimit {
		recordNotice(&a, "application", "retained", now)
	}
	first := a.notices.At(0).ID
	recordNotice(&a, "copied", "", now)
	if a.notices.Count() != noticeHistoryLimit || a.notices.At(0).ID != first {
		t.Fatal("copy evicted historical error")
	}
}

func TestShellNoticeReadCopyClearAndRestore(t *testing.T) {
	a, _, _ := operationFixture(t)
	ensureUndoStorage(t, a)
	tester := ui.NewTester(a.view, 1100, 720)
	settleKeyboard(tester)
	now := tester.Now()
	a.notices = a.notices.Restore([]notificationRecord{{ID: "reading", Kind: "application", Message: "无效历史组件阅读位置", At: now}})
	a.reportWorkspaceSaveResult(errors.New("notification-source"))
	tester.Frame()
	if got := a.UIState().Notifications; got.Unread != 1 || !got.HasUnreadError {
		t.Fatal(got)
	}
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(label, err)
		}
		tester.Frame()
	}
	click("收起通知")
	click("通知：有未读错误")
	if got := a.UIState().Notifications; got.Unread != 0 || got.HasUnreadError || !got.HasCurrentError {
		t.Fatal("reading history did not clear attention independently of the source", got)
	}
	result := a.invokeCommand("clipboard.copy", "test", copyExample{Kind: "notification", Target: "reading"})
	if result.Error != nil || tester.Clipboard() != "无效历史组件阅读位置" {
		t.Fatal("copy did not write the full raw notice", result.Error, tester.Clipboard())
	}
	stale := a.UIState().Notifications.HistoryToken
	fresh := recordNotice(a, "open", "test unread awaiting review", now)
	result = a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: "notification.history", Source: "test", Arguments: cmdexec.EncodeArgs(actionExample{Mode: "clear-read", ProjectionToken: stale})})
	if result.Error == nil || a.notices.Count() != 3 {
		t.Fatal("stale clear changed notifications", result)
	}
	tester.Frame()
	click("清除已读")
	if got := a.UIState().Notifications; got.Count != 1 || got.Unread != 1 || !got.HasCurrentError || !got.HasUnreadError || a.notices.At(0).ID != fresh.ID {
		t.Fatal("clear did not preserve unread or affected the failure source", got, a.notices.Save())
	}
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	a.resume.store.Close()
	var restored App
	restored.loadWorkspace()
	if restored.resume != nil && restored.resume.store != nil {
		defer restored.resume.store.Close()
	}
	if got := restored.UIState().Notifications; got.Count != 1 || got.Unread != 1 || got.ActiveID != "" || got.HasCurrentError || restored.notices.At(0).ID != fresh.ID {
		t.Fatal("notification read state did not restore without replaying active errors", got)
	}
}

func TestShellNotificationCopyFeedbackWithEmptyHistory(t *testing.T) {
	a, _, _ := operationFixture(t)
	tester := ui.NewTester(a.shellView, 1100, 720)
	if err := tester.Click("通知记录"); err != nil {
		t.Fatal(err)
	}
	a.notices = a.notices.Feedback("copied", "", tester.Now(), operation.Token)
	tester.Frame()
	if !tester.HasText("暂无通知记录") || !tester.HasText("已复制") {
		t.Fatal("copy feedback or empty history did not display")
	}
}

func TestShellNotificationHistoryClosesOnOutsideClick(t *testing.T) {
	a, _, _ := operationFixture(t)
	var outsideClicks int
	tester := ui.NewTester(func(c *ui.Context) {
		slots := shellui.Begin(c)
		slots.Content.Children(func() {
			if ui.Button(c, "Outside control").Clicked() {
				outsideClicks++
			}
		})
		slots.Status.Children(func() {
			f := a.projectShellStatus(c)
			report := shellui.RenderStatus(c, f.model)
			if len(report.Actions) > 0 {
				if err := a.consumeShellStatus(f, report); err != nil {
					t.Error(err)
				}
			}
		})
	}, 1100, 720)
	a.notices = a.notices.Restore([]notificationRecord{{ID: "reading", Kind: "application", Message: "无效历史组件阅读位置", At: tester.Now()}})
	tester.Frame()
	click := func(label string) {
		t.Helper()
		if err := tester.Click(label); err != nil {
			t.Fatal(label, err)
		}
		tester.Frame()
	}
	click("通知记录")
	before := a.notificationUIState()
	click("查看原始详情")
	if !tester.HasText("无效历史组件阅读位置") {
		t.Fatal("clicking inside did not keep the history open")
	}
	click("Outside control")
	if outsideClicks != 1 || tester.HasText("历史记录") || a.notificationUIState() != before {
		t.Fatal("click outside did not close the history and activate its destination without changing notice state", outsideClicks)
	}
	click("通知记录")
	if !tester.HasText("历史记录") {
		t.Fatal("the bell did not reopen history")
	}
	tester.ClickAt(550, 350)
	tester.Frame()
	if tester.HasText("历史记录") || outsideClicks != 1 {
		t.Fatal("clicking the empty workspace did not dismiss history")
	}
	click("通知记录")
	click("收起通知")
	if tester.HasText("历史记录") {
		t.Fatal("the bell did not close history")
	}
}

func recordNotice(a *App, kind, message string, now time.Time) notificationRecord {
	var entry notificationRecord
	a.notices, entry = a.notices.WithRecord(notificationRecord{ID: operation.Token(), Kind: kind, Message: message, At: now})
	return entry
}
