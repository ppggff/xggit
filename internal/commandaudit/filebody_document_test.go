package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileBodyDocumentRejectsOwnersNativeStatesAndSharedPatchValues(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{`import "xggit/internal/app";var owner *app.App`, "imports authority"},
		{`import "github.com/egoist/mygo/ui/editor";type Document struct{State *editor.DiffState}`, "projection leaks mutable state"},
		{`func CloneReading(reading Reading)Reading{return reading}`, "clone missing"},
		{`type Document struct{Read func()}`, "stores callback"},
		{`func(d Document)Patch()(editor.FilePatch,bool){return d.patch,true}`, "clone missing"},
		{`func(d Document)Headers()[]editor.PatchHunk{return d.headers}`, "clone missing"},
		{`func(d Document)EOFMarkers()[]EOFMarker{return d.eof}`, "clone missing"},
		{`import "github.com/egoist/mygo/ui/editor";func f(){_=editor.NewBuffer("hidden")}`, "uses native state authority"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			root := t.TempDir()
			writeSource(t, root, "base.go", fixture)
			file := filepath.Join(root, "internal/filebodyview/nested/model.go")
			if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte("package fixture\n"+tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			report, err := Scan(root)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(strings.Join(Check(report, reviewed(report)), "\n"), tc.want) {
				t.Fatal("review hid document authority")
			}
		})
	}
}
func TestFileBodyUIRejectsOwnersCallbacksAndLeakedNativeReaders(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{`import a "xggit/internal/app";var owner *a.App`, "imports authority"},
		{`type Report struct{State *editor.State}`, "report leaks native or business authority"},
		{`type Adapter struct{Execute func()}`, "stores callback"},
		{`func(n *native)helper(){n.code.ReadingControl().OpenFind()}`, "executes business reading action"},
		{`func(n *native)helper(){n.diff.ReadingControl(editor.DiffNew).SelectAllFind()}`, "executes business reading action"},
		{`func(n *native)helper(){n.code.GoTo(position)}`, "executes business reading action"},
		{`func(n *native)helper(){labels:=n.code.ReadingControl();_=labels.CloseFind}`, "executes business reading action"},
		{`func(n *native)helper(){labels:=n.frame.Options().ReaderLabels;_=labels.CloseFind;func(){labels:=n.code.ReadingControl();labels.CloseFind()}()}`, "executes business reading action"},
		{`func(r *Runtime)RenderText(c *ui.Context,frame filebodyview.Snapshot,owner *App)Report{return Report{}}`, "API hides authority"},
		{`func(n *native)render(){c.Window().Services()}`, "executes outside semantic port"},
		{`func(n *native)render(){open:=c.Window;_=open}`, "executes outside semantic port"},
		{`import "github.com/egoist/mygo/ui";func(n *native)render(){_=ui.Use[any](nil)}`, "uses unreviewed SDK authority"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			root := t.TempDir()
			writeSource(t, root, "base.go", fixture)
			file := filepath.Join(root, "internal/filebodyui/nested/helper.go")
			os.MkdirAll(filepath.Dir(file), 0700)
			os.WriteFile(file, []byte("package fixture\n"+tc.source), 0600)
			report, err := Scan(root)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(strings.Join(Check(report, reviewed(report)), "\n"), tc.want) {
				t.Fatal("review hid native reader authority")
			}
		})
	}
}

func TestCollaborationProjectionRejectsStoreAuthority(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "base.go", fixture)
	file := filepath.Join(root, "internal/collaborationview/model.go")
	os.MkdirAll(filepath.Dir(file), 0700)
	os.WriteFile(file, []byte(`package collaborationview; import "xggit/internal/collaboration"; type Model struct{Store *collaboration.Store}`), 0600)
	report, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(Check(report, reviewed(report)), "\n"), "collaboration UI acquires execution authority") {
		t.Fatal("projection store authority allowed")
	}
}

func TestCollaborationCloneReflectionCannotInvoke(t *testing.T) {
	for _, body := range []string{`reflect.ValueOf(nil).Call(nil)`, `reflect.ValueOf(nil).MethodByName("run")`, `reflect.MakeFunc(nil,nil)`, `reflect.ValueOf(nil).Interface()`} {
		root := t.TempDir()
		writeSource(t, root, "base.go", fixture)
		file := filepath.Join(root, "internal/collaborationview/model.go")
		os.MkdirAll(filepath.Dir(file), 0700)
		os.WriteFile(file, []byte(`package collaborationview; import "reflect"; func bypass(){`+body+`}`), 0600)
		report, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(report, reviewed(report)), "\n"), "collaboration UI acquires execution authority") {
			t.Fatal("clone acquired reflection authority", body)
		}
	}
}

func TestCollaborationInputCaptureRemainsDetached(t *testing.T) {
	for _, field := range []string{`Body *string`, `Editor ui.TextObservation`, `Request collaboration.Request`, `Repository string`, `Page string`, `DraftID string`, `Run func()`} {
		root := t.TempDir()
		writeSource(t, root, "base.go", fixture)
		file := filepath.Join(root, "internal/collaborationui/input.go")
		os.MkdirAll(filepath.Dir(file), 0700)
		os.WriteFile(file, []byte(`package collaborationui; type InputCapture struct{`+field+`}`), 0600)
		report, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(report, reviewed(report)), "\n"), "collaboration UI acquires execution authority") {
			t.Fatal("input capture leaked authority", field)
		}
	}
}

func TestCollaborationWidgetCannotChooseDestination(t *testing.T) {
	for _, src := range []string{"type Action struct{ Request collaboration.Request }", "type Input struct{ Page string }", "type Action struct{Route Route}", "type Input = collaboration.Request", "func x(){_ = collaboration.Request{}}"} {
		root := t.TempDir()
		writeSource(t, root, "base.go", fixture)
		name := filepath.Join(root, "internal/collaborationui/event.go")
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte("package collaborationui\n"+src), 0600); err != nil {
			t.Fatal(err)
		}
		report, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(report.Violations, "\n"), "collaboration UI acquires execution authority") {
			t.Fatal(src)
		}
	}
}
func TestPageDiscussionSingleWriter(t *testing.T) {
	for _, body := range []string{"p.collaboration.Editing = target", "p.todo.Query = other", "delete(p.collaboration.Expanded,key)"} {
		root := t.TempDir()
		writeSource(t, root, "base.go", fixture)
		writeSource(t, root, "example.go", "package app\nfunc x(){"+body+"}")
		report, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(report.Violations, "\n"), "page collaboration state written outside its owner") {
			t.Fatal(body)
		}
	}
}

func TestCollaborationProposalCannotSmuggleOwnersThroughTheSharedView(t *testing.T) {
	for _, v := range []struct{ path, pkg, body string }{
		{"collaborationui/view.go", "collaborationui", "type Input = collaborationview.Model"},
		{"collaborationui/view.go", "collaborationui", "type InputCapture = collaborationview.InputCapture"},
		{"collaborationview/actions.go", "collaborationview", "type Input struct{Page string}"},
		{"collaborationview/actions.go", "collaborationview", "type Input struct{ItemChange *collaboration.Request}"},
		{"collaborationview/actions.go", "collaborationview", "type Action struct{Input collaboration.Request}"},
	} {
		root := t.TempDir()
		writeSource(t, root, "base.go", fixture)
		path := filepath.Join(root, "internal", v.path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("package "+v.pkg+"\n"+v.body), 0600); err != nil {
			t.Fatal(err)
		}
		report, err := Scan(root)
		if err != nil || !strings.Contains(strings.Join(report.Violations, "\n"), "collaboration UI acquires execution authority") {
			t.Fatal(v, err)
		}
	}
}
