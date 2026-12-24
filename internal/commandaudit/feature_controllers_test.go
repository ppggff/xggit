package commandaudit

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"xggit/internal/appsource"
)

// loadApplication type-checks one application file against packages that have
// the methods the rules name.
func loadApplication(t *testing.T, file, source string) []*appsource.Package {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{"go.mod": "module xggit\n\ngo 1.27\n", file: source}
	for name, rule := range controllerRules {
		dot := strings.LastIndex(name, ".")
		dir, typ := strings.TrimPrefix(name[:dot], "xggit/"), name[dot+1:]
		text := &strings.Builder{}
		fmt.Fprintf(text, "package %s\n", filepath.Base(dir))
		if typ != "Manager" {
			text.WriteString("import \"xggit/internal/selfupdate\"\n")
		} else {
			text.WriteString("func (m *Manager) Install() {}\nfunc (m *Manager) Capture() {}\n")
		}
		fmt.Fprintf(text, "type %s struct { State int; other *%s }\nfunc (c *%s) Unlisted() {}\n", typ, typ, typ)
		for _, method := range append(slices.Sorted(maps.Keys(rule.steps)), rule.asks...) {
			result, body := "", ""
			if method == "Manager" {
				result, body = "*selfupdate.Manager", "return nil"
			}
			fmt.Fprintf(text, "func (c *%s) %s() %s { %s }\n", typ, method, result, body)
		}
		if typ != "Manager" {
			text.WriteString("var _ *selfupdate.Manager\n")
		}
		files[dir+"/stub.go"] = text.String()
	}
	for name, text := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	packages, err := appsource.LoadOwned(root)
	if err != nil {
		t.Fatal(err)
	}
	return packages
}

func TestApplicationDrivesControllersOnlyInTheirLifecycle(t *testing.T) {
	refused := []string{
		`a.updates.StartChecking()`,
		`a.updatesHost().Updates().Stop()`,
		`a.restartHost().Restarts().Shutdown()`,
		`c := a; c.updates.Stop()`,
		`c := a; c.restarts.HandedOver()`,
		`(a.updates).Stop()`,
		`(*updates.Engine).Stop(nil)`,
		`a.updates.Unlisted()`,
		`f := a.restarts.Shutdown; _ = f`,
		`f := a.updates.Offers; _ = f`,
		`a.updates = b.updates`,
		`p := &a.restarts; p.Pending()`,
		`p := a.updatesHost().Updates(); p.Offers()`,
		`var s interface{ Stop() } = &a.updates; s.Stop()`,
		`stop(&a.updates)`,
		`stop(a.updatesHost().Updates())`,
		`a.updates.Manager().Install()`,
		`m := a.updates.Manager(); m.Capture()`,
		`f := a.updates.Manager().Install; _ = f`,
		`hold(a.updates.Manager()).Install()`,
	}
	allowed := []string{
		`a.updates.Offers()`,
		`a.updates.State = 1; b.updates.State++`,
		`a.updatesHost().Updates().Offers()`,
		`a.restarts.Pending()`,
		`m := a.updates.Manager(); m.Close(); m.Load()`,
		`hold(a.updates.Manager())`,
	}
	source := &strings.Builder{}
	source.WriteString(`package app
import ("xggit/internal/feature/restart"; "xggit/internal/feature/updates"; "xggit/internal/selfupdate")
type App struct { updates updates.Engine; restarts restart.Controller }
type updatesHost struct { a *App }
type restartHost struct { a *App }
func (a *App) updatesHost() updatesHost { return updatesHost{a} }
func (a *App) restartHost() restartHost { return restartHost{a} }
func (h updatesHost) Updates() *updates.Engine { return &h.a.updates }
func (h restartHost) Restarts() *restart.Controller { return &h.a.restarts }
func (a *App) initUpdates() { a.updates.Start(); a.updates.Load() }
func stop(s interface{ Stop() }) {}
func hold(m *selfupdate.Manager) *selfupdate.Manager { return m }
`)
	for i, body := range append(append([]string{}, refused...), allowed...) {
		fmt.Fprintf(source, "func case%d(a, b *App) { %s }\n", i, body)
	}
	var r Report
	checkFeatureControllers(&r, loadApplication(t, "internal/app/updates_pages.go", source.String()))
	issues := strings.Join(r.Violations, "\n") + "\n"
	for i, body := range refused {
		if !strings.Contains(issues, fmt.Sprintf(":case%d\n", i)) {
			t.Error("accepted", body)
		}
	}
	for i, body := range allowed {
		if strings.Contains(issues, fmt.Sprintf(":case%d\n", len(refused)+i)) {
			t.Error("refused", body)
		}
	}
	for _, name := range []string{"*App.initUpdates", "updatesHost.Updates"} {
		if strings.Contains(issues, name) {
			t.Error("refused", name, issues)
		}
	}
	if !strings.Contains(issues, "restartHost.Restarts") {
		t.Error("a controller is shared outside the file that keeps it")
	}
}

// The rules name methods and functions of this repository, so that a renamed
// one cannot leave a rule that watches nothing.
func TestControllerRulesNameWhatExists(t *testing.T) {
	declares := func(pattern, receiver, name string) bool {
		files, err := filepath.Glob(filepath.Join("../..", pattern))
		if err != nil {
			t.Fatal(err)
		}
		if receiver != "" {
			receiver = `\(\w+ ` + regexp.QuoteMeta(receiver) + `\) `
		}
		declaration := regexp.MustCompile(`(?m)^func ` + receiver + name + `\(`)
		return slices.ContainsFunc(files, func(file string) bool {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			return declaration.Match(data)
		})
	}
	for name, rule := range controllerRules {
		dot := strings.LastIndex(name, ".")
		for _, method := range append(slices.Collect(maps.Keys(rule.steps)), rule.asks...) {
			if !declares(strings.TrimPrefix(name[:dot], "xggit/")+"/*.go", "*"+name[dot+1:], method) {
				t.Error("no method", name, method)
			}
		}
		owners := slices.Concat(slices.Collect(maps.Values(rule.steps))...)
		if rule.keeper != "" {
			owners = append(owners, rule.keeper)
		}
		for _, owner := range owners {
			file, function, _ := strings.Cut(owner, ":")
			receiver, method, ok := strings.Cut(function, ".")
			if !ok {
				receiver, method = "", function
			}
			if !declares("internal/app/"+file, receiver, method) {
				t.Error("no function", owner)
			}
		}
	}
}
