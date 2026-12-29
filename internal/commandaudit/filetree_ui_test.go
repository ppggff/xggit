package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileTreeBoundaryRejectsOwnersExecutorsAndSharedValues(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/filetreecommand/helper.go", `import "os";func f(){os.ReadFile("x")}`, "imports authority"},
		{"internal/filetreecommand/helper.go", `func f(p Actions){_=p.(interface{ Execute() })}`, "unwraps mounted port"},
		{"internal/filetreeui/nested/helper.go", `import a "xggit/internal/app";var owner *a.App`, "imports authority"},
		{"internal/filetreeui/helper.go", `import "os";func f(){os.ReadFile("x")}`, "imports authority"},
		{"internal/filetreeui/helper.go", `func(r *Runtime)Render(c *ui.Context,snapshot filetreeview.Snapshot,owner *App)Report{return Report{}}`, "API permits hidden authority"},
		{"internal/filetreeui/helper.go", `import "xggit/internal/filetreecommand";func f(){ _=filetreecommand.NewMenuReader(nil) }`, "UI binds command authority"},
		{"internal/filetreeview/helper.go", `func(s Snapshot)Reframe(v Values,style Style,icons []Icon,labels map[string]string)Snapshot{s.values=v;return s}`, "projection clone missing"},
		{"internal/filetreeui/helper.go", `type Hidden struct{Callback func()}`, "stores callback"},
		{"internal/filetreeui/helper.go", `type Report struct{Owner *ui.OutlineState[string]}`, "projection or report leaks authority field"},
		{"internal/filetreeui/helper.go", `func(p *pane)helper(){_=c.Window().Services()}`, "executes outside semantic port"},
		{"internal/filetreeview/helper.go", `func(s Snapshot)Node(key string)(Node,bool){return s.nodes[key],true}`, "projection clone missing"},
		{"internal/filetreeview/helper.go", `type Node struct{File *Repo}`, "projection or report leaks authority field"},
		{"internal/filetreeview/helper.go", `func(s Snapshot)Children(key string)[]string{return s.nodes[key].Children}`, "projection clone missing"},

		{"internal/feature/files/events.go", `func(m Events)Deliver(){m.Dispatch(action)}`, "original source or result guard missing Deliver"},
		{"internal/feature/files/events.go", `func(s State)AcceptsPose()bool{return true}`, "original source or result guard missing AcceptsPose"},
		{"internal/feature/files/row_menu.go", `func(s State)RowMenu(){s.Listed(target)}`, "original source or result guard missing RowMenu"},
		{"internal/app/filetree_host.go", `func(m mountedFileTreeCommands)Filter(){m.submitFiles("files.filter", args)}`, "original source or result guard missing Filter"},
		{"internal/feature/files/derived.go", `func(q FolderQuery)Current()bool{return q.browsed.Current()}`, "original source or result guard missing Current"},
		{"internal/feature/files/derived.go", `func(s State)NextFolder(){s.Unread()}`, "original source or result guard missing NextFolder"},
		{"internal/app/helper.go", `func bypass(p *page){p.files=files.State{}}`, "Page part changes outside its owner"},
		{"internal/app/helper.go", `func bypass(h filesHost){h.InstallFileList(v)}`, "for a command of its feature only"},
		{"internal/app/helper.go", `func bypass(h filesHost){h.SetFolderRead(v)}`, "for a command of its feature only"},
		{"internal/app/helper.go", `func bypass(h filesHost){use(h.ReleaseFileFocus)}`, "for a command of its feature only"},
		{"internal/feature/files/folders.go", `func(v *folding)load(){h.List().Worker(e,slot)(w)}`, "original source or result guard missing"},
		{"internal/feature/files/folders.go", `func(v *folding)publishFolder(){v.h.List().InstallFileList(s)}`, "original source or result guard missing"},
		{"internal/app/filetree_reading.go", `func (p *page)listedFiles(){return p.files.At(pos,anchor,true)}`, "unverified component pose"},
		{"internal/app/restore.go", `func capturePage(){reading.Files=ui.ListPosition{}}`, "pending snapshot retains former anchor"},
		{"internal/app/helper.go", `func(a *App)UIState(){a.maintainDirectoryReads()}`, "derived read escapes concrete lifecycle"},
		{"internal/app/helper.go", `func(a *App)helper(){callback:=a.installDirectoryDerivedRead}`, "derived read escapes concrete lifecycle"},
		{"internal/app/helper.go", `func(a *App)selectUserFile(){}`, "retired tree authority returned"},
		{"internal/app/helper.go", `func(a *App)syncDirectories(p *page){}`, "retired tree authority returned"},
		{"internal/app/helper.go", `type page struct{tree ui.OutlineState[string]}`, "page holds native writable tree"},
		{"internal/app/filetree_reading.go", `func(p *page)captureFilesComponentPose(){p.fileFilter="hidden"}`, "primitive capture writes business state"},
		{"internal/app/directory_derived_read.go", `func(a *App)maintainDirectoryReads(){a.runTask(a.commands.active,nil,&p.treeJob,location,"rebuild-directory",resources,cmdkernel.DiscardCanceledRead,work)}`, "task scheduler omits explicit owner"},
	} {
		t.Run(tc.want+"/"+tc.source, func(t *testing.T) {
			root := t.TempDir()
			writeSource(t, root, "base.go", fixture)
			path := filepath.Join(root, tc.file)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("package fixture\n"+tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			report, err := Scan(root)
			if err != nil {
				t.Fatal(err)
			}
			issues := strings.Join(Check(report, reviewed(report)), "\n")
			if !strings.Contains(issues, tc.want) {
				t.Fatal("review concealed file tree authority", issues)
			}
		})
	}
}
