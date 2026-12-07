package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPageUIPackagesRejectBusinessOwnersExecutorsAndSharedValues(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/pageui/nested/helper.go", `import "xggit/internal/app";var owner *app.App`, "imports writable owner or executor"},
		{"internal/pageui/helper.go", `import "os";func helper(){_=os.WriteFile}`, "imports writable owner or executor"},
		{"internal/pageui/helper.go", `type Runtime struct{Hidden func()}`, "projection or report leaks authority"},
		{"internal/pageui/helper.go", `func(r *Runtime)RenderTag(c *ui.Context,p *App)Report{return Report{}}`, "API leaks writable authority"},
		{"internal/pageui/helper.go", `func helper(c *ui.Context){_=c.Services}`, "executes outside semantic report"},
		{"internal/pageui/helper.go", `func helper(c *ui.Context){c=c.Key("scene").Key("document")}`, "native key overwrites an earlier scope"},
		{"internal/pageui/helper.go", `type Source=App`, "aliases authority"},
		{"internal/pageview/helper.go", `type Header struct{Owner *App}`, "projection or report leaks authority"},
		{"internal/pageview/helper.go", `func(h Header)Tabs()[]Tab{return h.tabs}`, "shares projection container"},
		{"internal/app/helper.go", `type App struct{messageScroll ui.ScrollState}`, "Core owns native message scroll"},
		{"internal/app/tag_read_result.go", `func(a *App)tagReadCurrent(plan *tagRead)bool{return true}`, "source or lifecycle guard missing"},
		{"internal/app/tag_read_result.go", `func(a *App)installSnapshotTagResult(plan *tagRead,r tagReadResult)bool{installTagResult(plan,r);return true}`, "source or lifecycle guard missing"},
		{"internal/app/message_host.go", `func(a *App)projectMessage(c *ui.Context){a.ExecuteUICommand(UICommandRequest{})}`, "projection executes business"},
		{"internal/app/message_host.go", `func(a *App)commitMessageView(c *ui.Context){ui.Modal(c,nil,nil)}`, "host renders or publishes business"},
		{"internal/pageui/helper.go", `func(r *Runtime)RenderHeader(c *ui.Context,f pageview.Header)Report{return Report{}}`, "native install or original gesture scope missing"},
		{"internal/app/page_header_host.go", `func(a *App)projectPageHeader(c *ui.Context,s *session)pageHeaderFrame{return pageHeaderFrame{}}`, "source or lifecycle guard missing"},
		{"internal/app/page_header_host.go", `func(a *App)consumePageHeaderReport(f pageHeaderFrame,r pageui.Report)error{return nil}`, "source or lifecycle guard missing"},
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
			t.Fatal("review hid page capability", tc.source, Check(r, reviewed(r)))
		}
	}
}
