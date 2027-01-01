package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConnectionBoundaryRejectsWritableAuthorityAndStaleNativeIdentity(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/connectionui/nested/helper.go", `import a "xggit/internal/app";func helper(a *a.App){}`, "imports authority"},
		{"internal/connectionui/helper.go", `import e "xggit/internal/gitread";var repo *e.Repo`, "imports authority"},
		{"internal/connectionui/helper.go", `func New(hidden func())*Runtime{return nil}`, "API permits hidden"},
		{"internal/connectionui/helper.go", `type Hidden map[string]string;func Catalog(c *Context,s Snapshot,hidden Hidden)Report{return Report{}}`, "API permits hidden"},
		{"internal/connectionui/helper.go", `type Hidden struct{Owner error;Run func()}`, "stores callback"},
		{"internal/connectionui/helper.go", `type Hidden struct{Owner chan func()}`, "hides authority carrier"},
		{"internal/connectionui/helper.go", `func helper(c *Context){_=c.Services().WriteClipboard}`, "executes outside semantic port"},
		{"internal/connectionui/helper.go", `import u "github.com/egoist/mygo/ui";func helper(){_=u.ReadBitmapFile}`, "unreviewed SDK entry"},
		{"internal/connectionui/helper.go", `import u "github.com/egoist/mygo/ui";func helper(c *u.Context){u.Link(c,"guide","https://example.org")}`, "link widget bypasses the semantic port"},
		{"internal/connectionui/helper.go", `import u "github.com/egoist/mygo/ui";func helper(){_=u.Link}`, "unreviewed SDK entry"},
		{"internal/connectionui/helper.go", `func helper(){go helper()}`, "starts unowned async"},
		{"internal/connectionui/view.go", `func(r *Runtime)catalogList(c *Context){r.list.Key=func(i int)any{return helper(i)}}`, "identity callback carries authority"},
		{"internal/connectionui/view.go", `func(r *Runtime)Welcome(c *Context){ui.Button(c.Key(row.ID),row.Name)}`, "lacks fixed target identity"},
		{"internal/connectionui/view.go", `func(r *Runtime)menu(c *Context){ui.MenuButton(c,label,build)}`, "lacks fixed target identity"},
		{"internal/connectionview/helper.go", `type Values struct{Owner *App}`, "projection leaks authority field"},
		{"internal/connectionview/helper.go", `type Field struct{Choices map[string]string}`, "projection leaks authority field"},
		{"internal/connectionview/snapshot.go", `func cloneFields(fields []Field)[]Field{return fields}`, "shares container"},
		{"internal/connectionview/snapshot.go", `func cloneMenus(menus []Menu)[]Menu{return menus}`, "shares container"},
		{"internal/connectionview/snapshot.go", `func(s Snapshot)Rows()[]Row{return s.rows}`, "shares container"},
		{"internal/app/catalog_host.go", `func(a *App)welcome(c *Context){helper(a)}`, "assembly executes unbounded helper"},
		{"internal/app/connection_host.go", `func(a *App)sshOpenView(c *Context){a.connections.State=next}`, "assembly writes business"},
		{"internal/app/browse_host.go", `func(a *App)browseView(c *Context){a.browse.State=next}`, "assembly writes business"},
		{"internal/app/browse_host.go", `func(a *App)browseView(c *Context){a.chooseJob.Stop()}`, "assembly executes unbounded helper"},
		{"internal/app/connection_host.go", `func(a *App)welcome(c *Context){ui.Button(c,"open").OnClick(func(){a.invokeCommand(id,source,args)})}`, "assembly captures business closure"},
		{"internal/app/old.go", `func(a *App)catalogDraftField(){}`, "retired business text binding"},
		{"internal/app/helper.go", `func(a *App) helperView(c *Context){_=a.beginSSHOpening}`, "captures SSH opening"},
		{"internal/app/helper.go", `func(a *App) restorePanels(){a.coordinateSSHOpening(e)}`, "captures SSH opening"},
		{"internal/app/app.go", `func(a *App) openConfigured(e *cmdexec.Execution,path string,cfg *Config){a.connections.State=closed;a.prefs.SSHProfiles[id]=cfg;a.save()}`, "bypasses its own publication"},
		{"internal/app/app.go", `func(a *App) openConfigured(e *cmdexec.Execution,path string,cfg *Config){a.save()}`, "hides preference save failure"},
		{"internal/app/connections_pages.go", `func(a *App) coordinateSSHOpening(e *Exec){a.prefs=candidate}`, "loses original target/persistence guard"},
		{"internal/app/connections_pages.go", `func(a *App) coordinateSSHOpening(e *Exec){a.coordinatePanelClose(e,"ssh");a.rememberSSHServer(e,v.config)}`, "closes before durable save"},
		{"internal/app/connections_pages.go", `func(a *App) findSSHPage(){v.page=a.current()}`, "loses original target/persistence guard"},
		{"internal/feature/connections/ssh.go", `func OpenedPage(){accept()}`, "loses original target/persistence guard"},
		{"internal/app/connections_pages.go", `func(a *App) rememberSSHServer(e *Exec)bool{a.prefs.SSHProfiles=servers;return true}`, "loses original target/persistence guard"},
		{"internal/app/connections_pages.go", `func(a *App) rememberSSHServer(e *Exec)bool{connections.Remember(c);e.Kernel.RequireEffects(feature.SSHServerSaved);e.Kernel.CommitGuard(g,g,f,install);return true}`, "SSH server saved before preflight"},
		{"internal/app/connections_pages.go", `var openings []*sshOpening`, "retains global owner"},
		{"internal/app/helper.go", `func(a *App) helper(){a.rememberSSHServer(nil,cfg)}`, "captures SSH opening"},
	} {
		root := t.TempDir()
		writeSource(t, root, "base.go", fixture)
		path := filepath.Join(root, tc.file)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("package fixture\n"+tc.source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), tc.want) {
			t.Fatal("review concealed connection UI authority", tc.source, Check(r, reviewed(r)))
		}
	}
}
