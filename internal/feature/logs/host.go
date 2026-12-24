package logs

import (
	"context"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
	"xggit/internal/feature"
)

// Host is what the console needs from the application.
type Host interface {
	feature.Host
	Logs() *Engine
	// Store keeps the records of this run, or is nil.
	Store() *diagnostic.Store
	Environment() Environment
	// Exports is the slot in which the application writes files.
	Exports() *cmdexec.Slot
	// Raise closes the panels that would cover the console; linked is set when
	// it opens from the operation history, which then closes too.
	Raise(e *cmdexec.Execution, linked bool)
	Answer(*cmdexec.Execution) feature.Answer
	// Worker starts work of a command in one of the engine's slots.
	Worker(*cmdexec.Execution, *cmdexec.Slot) func(feature.Work)
	// Background starts work that belongs to no command.
	Background(name string, slot *cmdexec.Slot, work func(context.Context) (func(), error))
	// Post runs a function on the goroutine that owns the application.
	Post(func())
}

// Environment is what the application is doing, as far as the console depends
// on it.
type Environment struct {
	Window     bool          // there is a window to show results in
	Clock      bool          // a native window lets time pass; tests move it themselves
	Clipboard  bool          // the window can copy
	Saving     bool          // a file is being chosen or written
	Busy       bool          // a command is being carried out
	Repository func() string // describes the open repository, for reports
}

// shownFor checks the argument with which a command names the console it was offered
// for.
func (l *Engine) shownFor(h Host, token string) error {
	if token != "" && token != l.Token(h.Run()) {
		return fmt.Errorf("日志控制台状态已变化，请重新查询")
	}
	return nil
}

// admit refuses a command that cannot run now or was offered for another state.
func admit(h Host, command, token string) error {
	if reason := h.Logs().Unavailable(h, command); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	return h.Logs().shownFor(h, token)
}

// Unavailable is why a command cannot run now, or "". It also answers for the
// commands of the application that need the console: its settings, the way back
// to the operations, and searching in the opened record.
func (l *Engine) Unavailable(h Host, command string) string {
	now := h.Environment()
	if (command == openCommand || command == refreshCommand || command == cleanCommand) && !now.Window {
		return "此命令需要应用窗口"
	}
	if command == openCommand {
		return ""
	}
	if !l.State.Shown() && !(command == cancelCommand && Exporting(h)) {
		return "请先打开诊断控制台"
	}
	switch command {
	case cancelCommand:
		if !l.task.Busy && !l.follow.Busy && !Exporting(h) {
			return "当前没有日志任务"
		}
	case refreshCommand, cleanCommand:
		if l.task.Busy {
			return "请等待日志读取结束，或先取消"
		}
	case exportCommand:
		if now.Saving {
			return "请等待文件对话框结束"
		}
	case copyCommand:
		if !now.Clipboard {
			return "此命令需要应用窗口"
		}
	case "diagnostics.operations":
		if !l.State.console.FromOperations {
			return "当前日志未从操作历史打开"
		}
	case "diagnostics.detail.close":
		if !l.State.DetailOpen() {
			return "请先打开日志详情"
		}
	case "diagnostics.section", "diagnostics.wrap", "diagnostics.find", "diagnostics.find.move", "diagnostics.find.close":
		if !l.State.DetailOpen() || !l.record.loaded {
			return "请先打开已加载的日志详情"
		}
	}
	return ""
}

// Exporting reports whether a file of the console is being written.
func Exporting(h Host) bool {
	slot := h.Exports()
	root, ok := slot.Root()
	return slot.Busy && ok && root.CommandID == exportCommand
}
