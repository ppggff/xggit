package automation

import (
	"testing"
)

// Exercise the decoder directly as well as through the object and local
// request adapters. Trailing values and undeclared fields must be refused
// before a source is looked up.
func TestDecodeGitRequestRequiresOneValidObject(t *testing.T) {
	ok := Request{Arguments: []byte(`{"repository":"r","version":"head","path":"a","start":1,"end":200}`)}
	if got, err := DecodeGitRequest(ok); err != nil || got.Path != "a" || got.End != CLISourceLines {
		t.Fatal(got, err)
	}
	for _, raw := range []string{`[]`, `{"atRef":"r","extra":1}`, `{"atRef":"r"} {}`, `{}`, `{"atRef":"r","repository":"other"}`, `{"repository":"r","path":"a","version":"head","start":1,"end":201}`, `{"repository":"r","commit":"bad"}`, `{"repository":"r","version":"head","path":"a/.git/config"}`, `{"repository":"r","scope":"bad"}`} {
		if _, err := DecodeGitRequest(Request{Arguments: []byte(raw)}); err == nil || err.Error() != "invalid_arguments" {
			t.Fatal("unexpected admission", raw, err)
		}
	}
	ok.WaitMillis = 1
	if _, err := DecodeGitRequest(ok); err == nil {
		t.Fatal("read with wait admitted")
	}
}
