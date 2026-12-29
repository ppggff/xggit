package commandaudit

import (
	"go/parser"
	"go/token"
	"testing"
)

func TestManagementRowsRemainDetached(t *testing.T) {
	for _, src := range []string{"type DraftRow struct{Body string}", "type DraftRow struct{Read func()}", "type DraftRow = string", "type GrantRow struct{Target *string}", "type RepositoryRow struct{Owner any}", "type Other struct{}", "func (d DraftRow) Change(){}", "import \"os\""} {
		file, err := parser.ParseFile(token.NewFileSet(), "rows.go", "package managementview\n"+src, 0)
		if err != nil {
			t.Fatal(err)
		}
		var r Report
		managementUISource(&r, "internal/managementview/rows.go", file)
		if (len(r.Violations) == 0) != (src == "type DraftRow struct{Body string}") {
			t.Fatal(src, r.Violations)
		}
	}
}
