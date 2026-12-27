package commandaudit

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestPublishedDocumentsCannotBeReplacedThroughAliases(t *testing.T) {
	packages := loadControllers(t, map[string]string{
		"internal/filereading/model.go":    "package filereading\ntype Model struct{}",
		"internal/filecontent/headers.go":  "package filecontent\ntype DiffHeaders struct{}",
		"internal/feature/body/outline.go": "package body\ntype Outline struct{}",
		"internal/feature/history/scan.go": "package history\ntype Matches struct{}",
		"internal/app/borrowed.go": `package app
 import (
"xggit/internal/filereading";"xggit/internal/filecontent";"xggit/internal/feature/body";"xggit/internal/feature/history")
 func document(m *filereading.Model){local:=m; *local=filereading.Model{}}
 func headers(h *filecontent.DiffHeaders){*h=filecontent.DiffHeaders{}}
 func matches(r *history.Matches){other:=r;*other=history.Matches{}}
 func outline(o *body.Outline){*o=body.Outline{}}
 `,
	})
	var r Report
	checkFeatureControllers(&r, packages)
	got := strings.Join(r.Violations, "\n") + "\n"
	for _, name := range []string{"document", "headers", "outline", "matches"} {
		if !strings.Contains(got, ":"+name+"\n") {
			t.Error("allowed replacement", name)
		}
	}
}

func TestDocumentChangesRequireTheBodyCommand(t *testing.T) {
	for _, item := range []string{
		`func helper(p *page){p.fileBody=p.fileBody.Cleared()}`,
		`func helper(p *page){p.installBodyState(p.fileBody.Cleared())}`,
		`func helper(p *page){publish:=p.installBodyState;publish(p.fileBody.Cleared())}`,
		`func helper(p *page){p.installTimeline(p.timeline.WithRow(1))}`,
		`func helper(p,q *page){p.installPageState(q.withMode(1))}`,
		`func helper(h bodyHost){h.LoadMore(1)}`,
		`func helper(h bodyHost){publish:=h.PublishBody;publish(v)}`,
		`func helper(h bodyHost){h.InstallReader(r,v)}`,
		`func helper(p *page){keep:=&p.fileBody;use(keep)}`,
	} {
		root := t.TempDir()
		writeSource(t, root, "base.go", "package fixture\n")
		writeFile(t, filepath.Join(root, "internal/app/helper.go"), "package app\n"+item)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(r.Violations, "\n"), "Page part") {
			t.Error(item, r.Violations)
		}
	}
}
