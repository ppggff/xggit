package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDetailUIPackagesRejectAuthoritySharedValuesAndSlotEscapes(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/detailui/nested/helper.go", `import "xggit/internal/app";var owner *app.App`, "imports writable owner or executor"},
		{"internal/detailui/helper.go", `import "os";func helper(){_=os.WriteFile}`, "imports writable owner or executor"},
		{"internal/detailui/helper.go", `type Runtime struct{Hidden func()}`, "projection or report leaks authority"},
		{"internal/detailui/helper.go", `func New(callback func())*Runtime{return nil}`, "API leaks writable authority or callback"},
		{"internal/detailui/helper.go", `func helper(c *ui.Context){_=c.Services}`, "executes outside semantic report"},
		{"internal/detailui/helper.go", `type Source=App`, "aliases authority"},
		{"internal/detailview/helper.go", `type Values struct{Metadata *Control}`, "projection or report leaks authority"},
		{"internal/detailview/helper.go", `type Snapshot struct{Owner *App}`, "projection or report leaks authority"},
		{"internal/detailview/helper.go", `type ComparisonHistoryRow struct{Edges []func()}`, "projection or report leaks authority"},
		{"internal/detailview/helper.go", `func(s Snapshot)Parents()[]Parent{return s.parents}`, "native scope or detached value guard missing"},
		{"internal/app/detail_host.go", `import u "github.com/egoist/mygo/ui";func(a *App)projectCommitInfo(){_=u.Span{}}`, "native widget capability Span"},
		{"internal/feature/detail/commit_text.go", `import u "github.com/egoist/mygo/ui";func(x *Other)Info(){_=u.Span{}}`, "native widget capability Span"},
		{"internal/feature/detail/resize.go", `func ResizeControl(){if action.Size>10000{}}`, "source or lifecycle guard missing ResizeControl"},
		{"internal/feature/detail/resize.go", `func AcceptReport(){return report.Token==token}`, "source or lifecycle guard missing AcceptReport"},
		{"internal/feature/detail/resize.go", `func AcceptAction(){return action.Token==token}`, "source or lifecycle guard missing AcceptAction"},
		{"internal/detailview/snapshot.go", `func(s Snapshot)ReportTarget()ReportTarget{return ReportTarget{Scene:s.values.Scene}}`, "detached value guard missing ReportTarget"},
		{"internal/feature/detail/info_reading.go", `func AcceptInfo(){return pose.Ready}`, "source or lifecycle guard missing AcceptInfo"},
		{"internal/app/detail_component_reading.go", `func(p *page) infoReadingValue(){p.infoSource.owner==p;_=p.comparison().InfoDocument()}`, "source or lifecycle guard missing infoReadingValue"},
		{"internal/app/helper.go", `type App struct{infoScroll ui.ScrollState}`, "Core owns native info scroll"},
		{"internal/app/helper.go", `type App struct{saved detailui.Slots}`, "Core retains frame slots"},
		{"internal/app/helper.go", `import "xggit/internal/detailui";func helper(){_=detailui.New()}`, "native component import escapes assembly owners"},
		{"internal/app/workspace_layout.go", `func(a *App)workspace(c *ui.Context,s *session){a.saved=slots.Content}`, "slot escapes immediate assembly"},
		{"internal/app/workspace_layout.go", `func(a *App)workspace(c *ui.Context,s *session){slots.Content.Children(func(){p.infoOpen=true})}`, "slot closure writes business state"},
		{"internal/app/workspace_layout.go", `func(a *App)workspace(c *ui.Context,s *session){slot.Children(func(){a.loadFiles(p)})}`, "slot closure executes business helper"},
		{"internal/app/detail_host.go", `func(a *App)projectDetail(c *ui.Context,s *session,p *page){a.ExecuteUICommand(UICommandRequest{})}`, "projection executes business"},
		{"internal/app/workspace_layout.go", `func(a *App)workspace(c *ui.Context,s *session){ui.Column(c)}`, "host renders native UI"},
		{"internal/app/workspace_layout.go", `func(a *App)workspace(c *ui.Context,s *session){a.maintainPageRestores()}`, "page restore capability escapes concrete owner"},
		{"internal/detailui/helper.go", `func helper(c *ui.Context){ui.Text(c,"parent").OnClick(func(){})}`, "executes outside semantic report"},
		{"internal/app/detail_host.go", `func(a *App)consumeDetailReport(f detailFrame,r detailui.Report)error{return nil}`, "source or lifecycle guard missing"},
		{"internal/app/detail_component_reading.go", `func(p *page)archiveDisplayedInfoPose(d *page){d.infoY=p.infoY}`, "source or lifecycle guard missing"},
		{"internal/app/comparison_pages.go", `func(a *App)maintainComparisonHistoryRead(){a.runTask(a.commands.active,nil,&active.job,repo.Location(),"comparison-history",resources,cmdkernel.DiscardCanceledRead,work)}`, "task scheduler omits explicit owner"},
		{"internal/app/comparison_pages.go", `func(a *App)maintainComparisonHistoryRead(){a.runTask(nil,nil,&active.job,repo.Location(),"comparison-history",resources,cmdkernel.DiscardCanceledRead,work)}`, "comparison history publisher loses page or query guard"},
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
			t.Fatal("review hid detail capability", tc.source, Check(r, reviewed(r)))
		}
	}
}
