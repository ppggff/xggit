package theme

import (
	"testing"
	"xggit/internal/themeedit"
)

func TestRestoredNameValidatesLegacyAndCustomThemes(t *testing.T) {
	owned := map[string]themeedit.Definition{"custom:yes": {Version: 1, ID: "custom:yes", Name: "One", Base: "gitweb"}, "custom:bad": {Version: 1, ID: "custom:bad", Name: "Bad", Base: "absent"}}
	for _, tc := range []struct {
		input, want string
		ok          bool
	}{{"dark", "", true}, {"system", "system", true}, {"gitweb", "gitweb", true}, {"custom:yes", "custom:yes", true}, {"custom:bad", "", false}, {"absent", "", false}} {
		if name, ok := RestoredName(tc.input, owned); name != tc.want || ok != tc.ok {
			t.Fatal(tc, name, ok)
		}
	}
}
