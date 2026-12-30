package commandaudit

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPageRestoreRejectsPartialChecksAcrossPackages(t *testing.T) {
	root, err := FindRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	const policy = "internal/feature/pages/restore.go"
	const host = "internal/app/page_restore_read.go"
	for _, tc := range []struct{ file, match, replacement string }{
		{policy, "result.Request == request && ", ""},
		{policy, "result.Repo.Identity() == request.Common", "true"},
		{policy, "result.Commit.OID == request.Commit", "true"},
		{policy, "if live != saved {", "if false {"},
		{policy, "Artifact: artifact", "Artifact: saved.Artifact"},
		{host, "if !p.inputsRestored {", "if p.inputsRestored {"},
		{host, "plan.handoff.current(a)", "plan.current(a)"},
		{host, "plan.handoff = plan.restoredWorktree(a)", "plan.handoff = &plan.pageRead"},
		{host, "plan.handoff = nil", "plan.handoff = retained"},
		{host, "Side: saved.Side", "Side: p.Side()"},
		{host, "kind, current := a.restoredPageKind(plan)", "kind, current := plan.snapshot.Kind, true"},
		{host, "return plan != nil && pages.RestoreMatches(plan.request, result)", "return true"},
	} {
		data, err := os.ReadFile(filepath.Join(root, tc.file))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(data), tc.match) != 1 {
			t.Fatal(tc.match)
		}
		var issues []string
		for _, src := range []string{string(data), strings.Replace(string(data), tc.match, tc.replacement, 1)} {
			file, err := parser.ParseFile(token.NewFileSet(), tc.file, src, 0)
			if err != nil {
				t.Fatal(err)
			}
			var r Report
			pageRestoreSource(&r, tc.file, file)
			issues = append(issues, strings.Join(r.Violations, " "))
		}
		if issues[0] != "" || !strings.Contains(issues[1], "page restore") {
			t.Error(tc.match, issues)
		}
	}
}

func TestLocationSelectionCannotBorrowAnAmbientTask(t *testing.T) {
	for _, src := range []string{
		"func Independent(){c.ForTask()}", "func Independent(){c.endpoint(location,prior)}",
		"func endpoint(){app.Read()}", "func extra(){c.endpoint(location,nil)}",
	} {
		const name = "internal/feature/catalog/execution.go"
		f, err := parser.ParseFile(token.NewFileSet(), name, "package catalog\n"+src, 0)
		if err != nil {
			t.Fatal(err)
		}
		var r Report
		pageRestoreSource(&r, name, f)
		if len(r.Violations) == 0 {
			t.Fatal("unaudited dependency", src)
		}
	}
}

func TestPageRestoreRejectsCapturingTheTemporaryPageID(t *testing.T) {
	root, err := FindRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	const path = "internal/app/page_restore_read.go"
	data, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		t.Fatal(err)
	}
	const bind = "read := a.newPageRead(s, p, p.primaryReadSlot(), e)\n"
	const install = "if reader == pages.ReadSavedPage {"
	without := strings.Replace(string(data), bind, "", 1)
	early := strings.Replace(without, install, bind+install, 1)
	for _, source := range []string{early, without} {
		file, err := parser.ParseFile(token.NewFileSet(), path, source, 0)
		if err != nil {
			t.Fatal(err)
		}
		var r Report
		pageRestoreSource(&r, path, file)
		if !strings.Contains(strings.Join(r.Violations, " "), "before installing the saved page ID") {
			t.Fatal("the page ID must be installed before binding", r.Violations)
		}
	}
}
