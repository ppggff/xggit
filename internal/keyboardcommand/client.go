// Package keyboardcommand exposes only a registered semantic shortcut key.
package keyboardcommand

type Client struct{ press func(string) bool }

func NewClient(press func(string) bool) Client { return Client{press: press} }
func (c Client) Press(key string) bool         { return c.press != nil && c.press(key) }
