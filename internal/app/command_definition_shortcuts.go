package app

// Cross-feature coordination. Offer the current catalogue to the keyboard without running its
// commands.

import (
	"xggit/internal/feature/keyboard"
	"xggit/internal/feature/palette"
)

func (a *App) userShortcutState() []keyboard.UserShortcut {
	book := a.commandBook.Book
	return keyboard.UserShortcuts(book.EntryCount(), func(i int) (string, string, string, bool) { return palette.ShortcutAt(book, i) })
}
