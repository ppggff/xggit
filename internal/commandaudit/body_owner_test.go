package commandaudit

import (
	"go/parser"
	"go/token"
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
		`func helper(p,q *page){p.installPageState(q.WithMode(1))}`,
		`func helper(p *page){p.installPageState(p.WithMode(1))}`,
		`func helper(p,q *page){p.pageState=q.pageState}`,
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

func TestPageValuePublisherCannotChangeExtraFieldsOrBinding(t *testing.T) {
	for _, v := range []struct {
		file, body string
		ok         bool
	}{
		{"query_failure.go", `func(p *page)installQueries(next history.Queries){p.queries=next}`, true},
		{"history_read_result.go", `func installHistoryResult(){p.timeline,rows=p.timeline.ReceiveRows(update.Advance,len(all),selectedID,p.CommitID(),checkpoint)}`, true},
		{"history_read_result.go", `func installHistoryResult(){p.timeline,rows=q.timeline.ReceiveRows(update.Advance,len(all),selectedID,p.CommitID(),checkpoint)}`, false},
		{"history_read_result.go", `func installHistoryResult(){p.timeline,rows=p.timeline.ReceiveRows(update.Advance,len(all),selectedID,q.CommitID(),checkpoint)}`, false},
		{"history_read_result.go", `func installHistoryResult(){q.timeline,rows=p.timeline.ReceiveRows(update.Advance,len(all),selectedID,p.CommitID(),checkpoint)}`, false},
		{"history_read_result.go", `func installHistoryResult(){p.timeline=p.timeline.WithRow(0)}`, false},
		{"query_failure.go", `func(p *page)installQueries(next history.Queries){p.queries=q.queries}`, false},
		// The former caches have moved to their owners. Their old field
		// spellings must no longer bypass the page writer checks.
		{"result_projection.go", `func resultProjection(){v.blame=next}`, false},
		{"collaboration_projection.go", `func listEntries(){c.search=next}`, false},
		{"collaboration_projection.go", `func collaborationViewState(){c.search=next}`, false},
		{"other.go", `func alias(){p.historyPageState=other.historyPageState}`, false},
		{"other.go", `func nested(){p.search.selection=1}`, false},
		{"other.go", `func steal(){q.copyDisplayedFiles(p)}`, false},
		{"other.go", `func anonymous(){_=page{1,2}}`, true},
		{"history_checkpoint.go", `func installRequestedHistory(){p.installQueries(history.RestoreQueries(v.FailedQuery,v.RequestedQuery))}`, true},
		{"history_checkpoint.go", `func installRequestedHistory(){p.installQueries(history.RestoreQueries(v.RequestedQuery,v.FailedQuery))}`, false},
		{"history_checkpoint.go", `func installRequestedHistory(){q.installQueries(history.RestoreQueries(v.FailedQuery,v.RequestedQuery))}`, false},
		{"history_checkpoint.go", `func installRequestedHistory(){p.queries=history.RestoreQueries(v.FailedQuery,v.RequestedQuery)}`, false},

		{"page_checkpoint.go", `func installPageIdentity(){p.installPageState(p.WithID("one"))}`, true},
		{"page_checkpoint.go", `func installPageIdentity(){p.installPageState(q.WithID("other"))}`, false},
		{"page_checkpoint.go", `func installPageIdentity(){p.installPageState(p.WithID("one").WithKind("other"))}`, false},
		{"page_state.go", `func (p *page) installPageState(next pages.State){p.pageState=pageState{State:next,repo:q.repo}}`, false},
		{"page_state.go", `func (p *page) bindPageRepository(repo *Repo){p.pageState=pageState{State:q.State,repo:repo}}`, false},
	} {
		file, err := parser.ParseFile(token.NewFileSet(), v.file, "package app\n"+v.body, 0)
		if err != nil {
			t.Fatal(err)
		}
		var report Report
		pagePartSource(&report, "internal/app/"+v.file, file)
		if (len(report.Violations) == 0) != v.ok {
			t.Fatal(v.body, report.Violations)
		}
	}
}
