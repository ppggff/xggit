// Package filetreecommand defines file-tree actions and read-only row menus.
package filetreecommand

import "xggit/internal/filetreeview"

// Client has no state-writing or execution API. A choice is reported through
// the normal file tree command route with the original frame token and path.
type Client struct {
	describe func(string) []filetreeview.MenuItem
}

func NewMenuReader(describe func(string) []filetreeview.MenuItem) Client {
	return Client{describe: describe}
}

func (c Client) Menu(path string) []filetreeview.MenuItem {
	if c.describe == nil {
		return nil
	}
	return c.describe(path)
}
