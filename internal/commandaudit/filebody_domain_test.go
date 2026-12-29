package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileBodyDomainAndHostRejectRetainedAuthorityAndSnapshotReplay(t *testing.T) {
	for _, tc := range []struct{ path, source, want string }{
		{"internal/feature/body/pose.go", `func(s State) WithPose(){s.full=true}`, "primitive placement writes business state"},
		{"internal/feature/body/pose.go", `func(s State) ReadingAt(){s.ReadCommand()}`, "primitive placement calls unbounded helper"},
		{"internal/feature/body/pose.go", `func(s State) ReadingAt(){_=func(){}}`, "primitive placement hides authority"},
		{"internal/app/filebody_reading.go", `func(p *page)acceptsBodyPose(report Report)bool{return true}`, "source or result guard missing"},
		{"internal/app/filebody_host.go", `func(a *App)consumeFileBodyReport(f Frame, report Report){a.registerNativeInput(input.Key,input.Element);if !f.page.bodySource.native.Owns(report.Mount){return}}`, "registers input or reading before mount validation"},
		{"internal/feature/body/events.go", `func(v Feedback)SplitValue(values *Values,layout int)(string,error){return "50",nil}`, "Diff resize requires current split document"},
		{"internal/app/filebody_host.go", `func(a *App)consumeFileBodyReport(){value,_:=feedback.SplitValue(&values,f.model.Options().Layout);a.invokeReadingPresentation(f.page,"layout.resize","button",value)}`, "Diff resize ignores checked value or error"},
		{"internal/app/other.go", `func(p *page)writePose(r Report){p.installBodyComponentPose(r)}`, "result capability escapes concrete owner"},
		{"internal/readingcontrol/helper.go", `import "github.com/egoist/mygo/ui/editor";type Text struct{state *editor.State}`, "retains native component state"},
		{"internal/readingcontrol/helper.go", `import "github.com/egoist/mygo/ui/editor";type Text struct{reading editor.ReadingState}`, "text index retains reading or native authority"},
		{"internal/readingcontrol/helper.go", `import "github.com/egoist/mygo/ui/editor";func(t *Text)Buffer()*editor.Buffer{return t.buffer}`, "API leaks writable state"},
		{"internal/readingcontrol/text.go", `func TextLifetime(run,scope,id string)*Text{return nil}`, "API leaks writable state"},
		{"internal/readingcontrol/helper.go", `import "github.com/egoist/mygo/ui/editor";func CloneReading(value editor.ReadingState)editor.ReadingState{return value}`, "detached value guard missing"},
		{"internal/filereading/nested/helper.go", `import "xggit/internal/gitread";func helper(){_=gitread.Open}`, "imports execution or UI authority"},
		{"internal/filereading/helper.go", `import "github.com/egoist/mygo/ui/editor";type Model struct{state *editor.State}`, "retains native component state"},
		{"internal/filereading/helper.go", `import "github.com/egoist/mygo/ui/editor";type native editor.State`, "aliases authority"},
		{"internal/filereading/helper.go", `type Model struct{hidden []func()}`, "retains callback authority"},
		{"internal/filereading/helper.go", `import "github.com/egoist/mygo/ui/editor";func(m *Model)Buffer()*editor.Buffer{return m.source}`, "API leaks writable state"},
		{"internal/filereading/helper.go", `func(m *Model)TextSnapshot(target string)(*editor.Buffer,bool){return m.source,true}`, "API leaks writable state"},
		{"internal/filereading/helper.go", `func(m *Model)TextSnapshot(target string)(editor.Snapshot,bool){return m.source.Snapshot(),true}`, "detached value guard missing"},
		{"internal/filereading/helper.go", `func(m *Model)Install(value filebodyview.Reading){m.reading=copyReading(value);helper()}`, "snapshot installation executes actions"},
		{"internal/filereading/helper.go", `func readerSnapshot(state *stdreader.State) stdreader.ReadingState{return state.SnapshotReading()}`, "detached value guard missing"},
		{"internal/filereading/helper.go", `func copyReading(reading filebodyview.Reading)filebodyview.Reading{return reading}`, "detached value guard missing"},
		{"internal/filereading/helper.go", `func(m *Model)Reading()filebodyview.Reading{return m.reading}`, "detached value guard missing"},
		{"internal/filereading/helper.go", `func(m *Model)CurrentHunk(p filebodyview.Reading, layout int) *editor.Buffer{return m.old}`, "API leaks writable state"},
		{"internal/filereading/helper.go", `func(m *Model)PlanPosition(s string,n int,p filebodyview.Reading,o DiffOptions)(Position,error){return Position{Reading:p},nil}`, "detached value guard missing"},
		{"internal/filereading/helper.go", `func DiffRow(d filebodyview.Document,side string,n int)*editor.Buffer{return nil}`, "API leaks writable state"},
		{"internal/filereading/helper.go", `func(m *Model)PlanHunk(i int,p filebodyview.Reading)(filebodyview.Reading,error){return p,nil}`, "detached value guard missing"},
		{"internal/filereading/helper.go", `func(m *Model)DiffView(p filebodyview.Reading,o DiffOptions)(DiffView,error){return m.cache,nil}`, "detached value guard missing"},
		{"internal/readingcontrol/helper.go", `import "xggit/internal/stdreader";type Helper struct{ranges stdreader.DiffRangeOptions}`, "unreviewed standard UI adapter capability"},
		{"internal/filereading/helper.go", `func helper(m *Model){m.source.Reset("edited")}`, "mutates text or native UI"},
		{"internal/app/app.go", `type page struct{code *editor.State}`, "page retains native reader"},
		{"internal/app/filebody_reading.go", `func(p *page)captureBodyComponentPose(){p.preview=1}`, "primitive capture writes business state"},
		{"internal/app/filebody_reading.go", `func(p *page)captureBodyComponentPose(){hidden(p)}`, "primitive capture calls unbounded helper"},
		{"internal/app/filebody_result.go", `func(a *App)publishFileBody(plan *fileBodyRead,result fileBodyResult)bool{a.installFileBodyResult(plan,result);return true}`, "source or result guard missing"},
		{"internal/app/view.go", `func configureDiffEOF(){}`, "retired reader authority returned"},
		{"internal/filebodyui/expansion.go", `func(n *native)helper(){n.diff.ExpandRegionAt(1,"up","above")}`, "executes business reading action"},
		{"internal/filebodyui/expansion.go", `func(n *native)installExpansionGeometry(frame filebodyview.Snapshot)bool{n.diff.ExpandRegionAt(1,"up","above");return true}`, "native expansion geometry guard missing"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			root := t.TempDir()
			writeSource(t, root, "base.go", fixture)
			path := filepath.Join(root, tc.path)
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
				t.Fatal("review hid file reading authority", r.Violations)
			}
		})
	}
}
