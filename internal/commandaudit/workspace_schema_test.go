package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceWireSchemaCannotImportRuntimeTypes(t *testing.T) {
	for _, dependency := range []string{"github.com/egoist/mygo/ui/editor", "xggit/internal/app", "xggit/internal/themeedit"} {
		root := t.TempDir()
		writeSource(t, root, "view.go", fixture)
		dir := filepath.Join(root, "internal/workspacesnapshot")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "schema.go"), []byte("package workspacesnapshot\nimport x \""+dependency+"\"\ntype State struct{ Value x.State }"), 0600); err != nil {
			t.Fatal(err)
		}
		report, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(report.Violations, "\n"), "workspace wire schema imports runtime authority") {
			t.Fatal("runtime schema dependency escaped", dependency)
		}
	}
}

func TestDomainRouteFactoriesAreAuditedOutsideCentralFile(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "feature.go", `package app; func featureRoute() commandRoute { return commandRoute{prepare: prepareFeature} }`)
	report, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Functions) != 1 || !strings.Contains(report.Functions[0].Key, "featureRoute") {
		t.Fatal("domain route factory escaped review")
	}
}
