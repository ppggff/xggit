package commandaudit

import (
	"fmt"
	"strings"
	"testing"
)

func TestValueRulesKeepToValues(t *testing.T) {
	for _, c := range []struct{ file, source, want string }{
		{"internal/preferencefile/file.go", "package preferencefile\nimport \"os\"\nvar _ = os.WriteFile", "value rules import authority: internal/preferencefile/file.go:os"},
		{"internal/preferencefile/file.go", "package preferencefile\nimport \"xggit/internal/gitread\"\nvar _ = gitread.NewBindingFactory", "shared package reaches past its values: internal/preferencefile/file.go:NewBindingFactory"},
		{"internal/preferences/bindings.go", "package preferences\nimport \"xggit/internal/workspacesnapshot\"\ntype Settings = workspacesnapshot.AppOptIns[bool]", ""},
		{"internal/preferences/bindings.go", "package preferences\nimport \"xggit/internal/workspacesnapshot\"\ntype Workspace = workspacesnapshot.State", "shared package reaches past its values: internal/preferences/bindings.go:State"},
		{"internal/historyorder/extra.go", `package historyorder
import "os/exec"
var start = exec.Command`, "value rules import authority: internal/historyorder/extra.go:os/exec"},
		{"internal/preferences/extra.go", "package preferences\nimport \"os\"\nfunc Write() { os.WriteFile(\"x\", nil, 0600) }\n", "value rules import authority: internal/preferences/extra.go:os"},
		{"internal/bookmark/extra.go", "package bookmark\nimport \"xggit/internal/exampleui\"\nvar _ exampleui.Action\n", "value rules import authority: internal/bookmark/extra.go"},
		{"internal/preferences/extra.go", "package preferences\nimport . \"strings\"\nvar _ = ToLower\n", "value rules import authority: internal/preferences/extra.go:strings"},
		{"internal/avatar/settings.go", "package avatar\nimport \"path/filepath\"\nfunc Look() { filepath.Glob(\"*\") }\n", "value rules read the disk: internal/avatar/settings.go:Glob"},
		{"internal/avatar/settings.go", "package avatar\nimport \"path/filepath\"\nfunc Look(p string) bool { return filepath.IsAbs(p) }\n", ""},
		{"internal/sourceaccess/extra.go", "package sourceaccess\nimport \"xggit/internal/exampleui\"\nvar _ exampleui.Action\n", "value rules import authority: internal/sourceaccess/extra.go:xggit/internal/exampleui"},
		{"internal/sourceaccess/extra.go", "package sourceaccess\nimport \"xggit/internal/gitread\"\nvar _ = gitread.NewBindingFactory\n", "shared package reaches past its values: internal/sourceaccess/extra.go:NewBindingFactory"},
		{"internal/sourceaccess/extra.go", "package sourceaccess\nimport git \"xggit/internal/gitread\"\nvar _ git.Executor\n", "value rules import authority: internal/sourceaccess/extra.go:xggit/internal/gitread"},
		{"internal/sourceaccess/extra.go", "package sourceaccess\nimport \"xggit/internal/gitread\"\nvar _ gitread.Executor\n", ""},
		{"internal/rowset/extra.go", "package rowset\nimport \"xggit/internal/gitread\"\nvar _ gitread.Executor\n", "value rules import authority: internal/rowset/extra.go:xggit/internal/gitread"},
		{"internal/tablecolumns/extra.go", "package tablecolumns\nimport \"fmt\"\nfunc Show() { fmt.Println(1) }\n", "shared package reaches past its values: internal/tablecolumns/extra.go:Println"},
		{"internal/refname/extra.go", "package refname\nimport \"xggit/internal/gitread\"\nfunc Open() { gitread.NewBindingFactory() }\n", "shared package reaches past its values: internal/refname/extra.go:NewBindingFactory"},
		{"internal/feature/operations/publication.go", "package operations\nfunc Publication(){println(1)}", "record projection calls an unreviewed helper"},
		{"internal/feature/operations/publication.go", "package operations\nimport \"encoding/json\"\nvar _ = json.NewDecoder", "shared package reaches past its values"},
		{"internal/feature/operations/publication.go", "package operations\nfunc hidden(){}", "record projection adds a helper"},
		{"internal/feature/parameters.go", "package feature\nfunc ValidateParameters(){ println(1) }\n", "parameter registration calls an unreviewed helper"},
		{"internal/feature/parameters.go", "package feature\nimport \"os\"\nfunc ValidateParameters(){_ = os.Args}\n", "value rules import authority: internal/feature/parameters.go:os"},
		{"internal/feature/parameters.go", "package feature\nvar store map[string]int\n", "shared package declares a mutable global: internal/feature/parameters.go"},
		{"internal/feature/parameters.go", "package feature\nfunc other(){}\n", "parameter registration adds a helper"},
		{"internal/feature/elsewhere.go", "package feature\nfunc ValidateParameters(){}\n", "parameter registration outside its owner"},
		{"internal/commandschema/extra.go", "package commandschema\nimport \"xggit/internal/cmdexec\"\nvar _ *cmdexec.Execution\n", "value rules import authority: internal/commandschema/extra.go:xggit/internal/cmdexec"},
		{"internal/commandjson/extra.go", "package commandjson\nimport \"os\"\nvar _=os.ReadFile\n", "value rules import authority: internal/commandjson/extra.go:os"},
		{"internal/commandjson/extra.go", "package commandjson\nimport \"xggit/internal/commandschema\"\nvar _ commandschema.Spec\n", "value rules import authority: internal/commandjson/extra.go:xggit/internal/commandschema"},
		{"internal/commandschema/extra.go", "package commandschema\nvar fields []string\n", "shared package declares a mutable global: internal/commandschema/extra.go"},
		{"internal/searchterm/extra.go", "package searchterm\nvar last string\n", "shared package declares a mutable global: internal/searchterm/extra.go"},
		{"internal/filecontent/extra.go", "package filecontent\nfunc Later(f func()) { go f() }\n", "shared package starts work of its own: internal/filecontent/extra.go"},
		{"internal/filecontent/extra.go", "package filecontent\nimport \"context\"\nfunc Later(ctx context.Context, f func()) { context.AfterFunc(ctx, f) }\n", "shared package reaches past its values: internal/filecontent/extra.go:AfterFunc"},
		{"internal/filecontent/extra.go", "package filecontent\nimport \"os\"\nfunc Read() { os.ReadFile(\"x\") }\n", "value rules import authority: internal/filecontent/extra.go:os"},
		{"internal/searchterm/extra.go", "package searchterm\nimport \"strings\"\nfunc Low(s string) string { return strings.ToLower(s) }\n", ""},
		// Reading pictures is the other half of the package.
		{"internal/avatar/avatar.go", "package avatar\nimport \"os\"\nfunc Read() { os.ReadFile(\"x\") }\n", ""},
	} {
		if got := violations(t, map[string]string{
			c.file:                                 c.source,
			"internal/commandschema/spec.go":       "package commandschema\ntype Spec struct{}\n",
			"internal/workspacesnapshot/schema.go": "package workspacesnapshot\ntype AppOptIns[T bool|*bool] struct{}\ntype State struct{}\n",
			"internal/cmdexec/command.go":          "package cmdexec\ntype Execution struct{}\n", "internal/gitread/git.go": "package gitread\ntype Executor struct{}\nfunc NewBindingFactory() {}\n"}); c.want == "" && (strings.Contains(got, "value rules") || strings.Contains(got, "shared package")) || !strings.Contains(got, c.want) {
			t.Errorf("%s\n%s", c.source, got)
		}
	}
}

func TestValueRulesAreReviewed(t *testing.T) {
	cases := []struct {
		file string
		want bool
	}{
		{"internal/preferences/values.go", true},
		{"internal/preferencefile/file.go", true},
		{"internal/bookmark/bookmark.go", true},
		{"internal/avatar/settings.go", true},
		{"internal/avatar/avatar.go", false},
		{"internal/sourceaccess/source.go", true},
		{"internal/rowset/x.go", true},
		{"internal/tablecolumns/x.go", true},
		{"internal/refname/x.go", true},
		{"internal/searchterm/x.go", true},
		{"internal/filecontent/x.go", true},
		{"internal/commandschema/x.go", true}, {"internal/commandjson/x.go", true},
	}
	files := map[string]string{}
	for i, tc := range cases {
		files[tc.file] = fmt.Sprintf("package x\nfunc Rule%d() int { return 1 }\n", i)
	}
	r := scanned(t, files)
	for _, tc := range cases {
		found := false
		for _, f := range r.Functions {
			found = found || strings.HasPrefix(f.Key, tc.file+":") && f.Boundary != ""
		}
		if found != tc.want {
			t.Error(tc.file, found)
		}
	}
}
