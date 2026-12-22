package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateCheckScheduleHasNoExecutionAuthority(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{`import "xggit/internal/updateexec"; var _ updateexec.Checker`, "imports authority"},
		{`import "net/http"; var _ http.Client`, "imports authority"},
		{`import exec "os/exec"; var _ exec.Cmd`, "imports authority"},
		{`import s "xggit/internal/selfupdate"; var _ = s.Open`, "imports authority"},
		{`import "xggit/internal/selfupdate"; var _ *selfupdate.Manager`, "uses selfupdate.Manager"},
		{`import "xggit/internal/durablefile"; func f(){_ = durablefile.Replace("a", "b")}`, "uses durablefile.Replace"},
		{`import "os"; func f(){_ = os.Remove("x")}`, "uses os.Remove"},
		{`import ("os"; "xggit/internal/selfupdate"); func f(){_, _ = os.Lstat("x"); _ = selfupdate.ValidVersion("1.0.0")}`, ""},
	} {
		t.Run(tc.source, func(t *testing.T) {
			root := t.TempDir()
			writeSource(t, root, "base.go", fixture)
			dir := filepath.Join(root, "internal/updatecheck")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "schedule.go"), []byte("package updatecheck\n"+tc.source), 0o644); err != nil {
				t.Fatal(err)
			}
			report, err := Scan(root)
			if err != nil {
				t.Fatal(err)
			}
			issues := strings.Join(report.Violations, "\n")
			if tc.want == "" && strings.Contains(issues, "update check schedule") || !strings.Contains(issues, tc.want) {
				t.Fatal("unexpected check schedule review", issues)
			}
		})
	}
}
