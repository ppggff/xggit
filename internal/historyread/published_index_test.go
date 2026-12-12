package historyread

import (
	"context"
	"testing"

	"xggit/internal/gitread"
)

func TestBranchWindowRowPositionsStayWithPublishedCommits(t *testing.T) {
	input := []gitread.Commit{{OID: "first", Parents: []string{"last"}}, {OID: "last"}}
	request := WindowRequest{ShareCommits: true}
	base, err := request.layoutWindow(context.Background(), WindowResult{Commits: input}, nil)
	if err != nil {
		t.Fatal(err)
	}
	shared := copyBranchWindow(base, true)
	view := shared.Graph.RowIndex()
	writable := copyBranchWindow(base, false)
	writable.Commits[0].OID = "changed"
	if &base.Graph.Rows[0] != &shared.Graph.Rows[0] || writable.Graph.Rows[0].Commit != &writable.Commits[0] {
		t.Fatal("incorrect sharing boundary")
	}
	if k, ok := writable.Graph.RowIndex().Lookup("changed"); !ok || k != 0 {
		t.Fatal("copy followed the published table")
	}
	if _, ok := view.Lookup("changed"); ok {
		t.Fatal("mutation escaped writable result")
	}
	if k, ok := view.Lookup("first"); !ok || k != 0 {
		t.Fatal("original branch index lost")
	}
	request.ShareCommits = false
	private, err := request.layoutWindow(context.Background(), WindowResult{Commits: []gitread.Commit{{OID: "initial"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	private.Commits[0].OID = "later"
	if _, ok := private.Graph.RowIndex().Lookup("later"); !ok {
		t.Fatal("writable request retained positions")
	}
}
