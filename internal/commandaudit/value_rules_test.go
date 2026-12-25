package commandaudit

import (
	"strings"
	"testing"
)

func TestValueRulesKeepToValues(t *testing.T) {
	for _, c := range []struct{ file, source, want string }{
		{"internal/preferences/extra.go", "package preferences\nimport \"os\"\nfunc Write() { os.WriteFile(\"x\", nil, 0600) }\n", "value rules import authority: internal/preferences/extra.go:os"},
		{"internal/bookmark/extra.go", "package bookmark\nimport \"xggit/internal/exampleui\"\nvar _ exampleui.Action\n", "value rules import authority: internal/bookmark/extra.go"},
		{"internal/preferences/extra.go", "package preferences\nimport . \"strings\"\nvar _ = ToLower\n", "value rules import authority: internal/preferences/extra.go:strings"},
		{"internal/avatar/settings.go", "package avatar\nimport \"path/filepath\"\nfunc Look() { filepath.Glob(\"*\") }\n", "value rules read the disk: internal/avatar/settings.go:Glob"},
		{"internal/avatar/settings.go", "package avatar\nimport \"path/filepath\"\nfunc Look(p string) bool { return filepath.IsAbs(p) }\n", ""},
		{"internal/sourceaccess/extra.go", "package sourceaccess\nimport \"xggit/internal/exampleui\"\nvar _ exampleui.Action\n", "value rules import authority: internal/sourceaccess/extra.go:xggit/internal/exampleui"},
		{"internal/sourceaccess/extra.go", "package sourceaccess\nimport \"xggit/internal/gitread\"\nvar _ = gitread.NewBindingFactory\n", "source access reaches past its values: internal/sourceaccess/extra.go:NewBindingFactory"},
		{"internal/sourceaccess/extra.go", "package sourceaccess\nimport git \"xggit/internal/gitread\"\nvar _ git.Executor\n", "value rules import authority: internal/sourceaccess/extra.go:xggit/internal/gitread"},
		{"internal/sourceaccess/extra.go", "package sourceaccess\nimport \"xggit/internal/gitread\"\nvar _ gitread.Executor\n", ""},
		// Reading pictures is the other half of the package.
		{"internal/avatar/avatar.go", "package avatar\nimport \"os\"\nfunc Read() { os.ReadFile(\"x\") }\n", ""},
	} {
		if got := violations(t, map[string]string{c.file: c.source, "internal/gitread/git.go": "package gitread\ntype Executor struct{}\nfunc NewBindingFactory() {}\n"}); c.want == "" && (strings.Contains(got, "value rules") || strings.Contains(got, "source access")) || !strings.Contains(got, c.want) {
			t.Errorf("%s\n%s", c.source, got)
		}
	}
}

func TestValueRulesAreReviewed(t *testing.T) {
	for file, want := range map[string]bool{"internal/preferences/values.go": true, "internal/bookmark/bookmark.go": true, "internal/avatar/settings.go": true, "internal/avatar/avatar.go": false, "internal/sourceaccess/source.go": true} {
		r := scanned(t, map[string]string{file: "package x\nfunc Rule() int { return 1 }\n"})
		found := false
		for _, f := range r.Functions {
			found = found || strings.HasPrefix(f.Key, file+":") && f.Boundary != ""
		}
		if found != want {
			t.Error(file, found)
		}
	}
}
