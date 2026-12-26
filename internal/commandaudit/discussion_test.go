package commandaudit

import (
	"strings"
	"testing"
)

func TestDiscussionRequiresOriginalPublisher(t *testing.T) {
	packages := loadControllers(t, map[string]string{
		"internal/app/wrong.go": `package app
 import d "xggit/internal/feature/discussion"
 type page struct {notes d.State;local d.Local;management d.Management}
 func replace(p *page){p.notes=d.State{}}
 func viaAlias(p *d.Local){*p=d.Local{}}
 func escape(p *page)*d.Management{return &p.management}
 func steal(p *page){p.local.DisplayedSecret()}
 func skip(p *page){p.notes.Finished()}
 func install(p *page){p.management.Waiting()}
 func write(c *d.Change){c.Commit()}
 func unbound(){d.Resolve()}
 func fresh(){d.Todo()}
 func read(p *page){p.notes.View();p.local.Pending();p.management.VisibleClient()}`,
	})
	var r Report
	checkFeatureControllers(&r, packages)
	issues := strings.Join(r.Violations, "\n") + "\n"
	for _, name := range []string{"replace", "viaAlias", "escape", "steal", "skip", "install", "write", "unbound", "fresh"} {
		if !strings.Contains(issues, ":"+name+"\n") {
			t.Errorf("missed %s: %s", name, issues)
		}
	}
	if strings.Contains(issues, ":read\n") {
		t.Fatal("read-only projections rejected", issues)
	}
}
func TestDiscussionPageCannotBeReplacedByAnotherPage(t *testing.T) {
	for _, test := range []struct{ file, src string }{
		{"helper.go", "func bypass(p *page){p.notes=other}"},
		{"helper.go", "func bypass(p *page){p.notes=p.notes.WithView(v)}"},
		{"helper.go", "func bypass(){_ = page{notes:other}}"},
		{"page_collaboration_state.go", "func(p *page)installCollaborationView(){p.notes=q.notes.WithView(v)}"},
	} {
		// These expressions install fields on the host page. Even in a moved
		// sample, the feature package itself cannot import that type.
		r := scanned(t, map[string]string{
			"internal/app/host.go": `package app
 type page struct { notes panel }
 type panel struct{}
 func (panel) WithView(panel)panel{return panel{}}
 var q *page
 var other,v panel`,
			"internal/app/" + test.file: "package app\n" + test.src,
		})
		if !strings.Contains(strings.Join(r.Violations, "\n"), "Page part changes outside its owner") {
			t.Fatal(test.src)
		}
	}
}
