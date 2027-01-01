package feature

import (
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
)

func TestExportsUseDeclaredAndConfirmedFacts(t *testing.T) {
	for _, size := range []int{40, 64} {
		prefix := strings.Repeat("0", size-1)
		if !ConcreteCommit(prefix+"F") || ConcreteCommit(prefix+"0") || ConcreteCommit(prefix+"g") {
			t.Fatal("commit identity", size)
		}
	}
	repo := cmdkernel.Owner{PageID: "p", RepoIdentity: "r"}
	receipt := cmdkernel.Receipt{Effects: []cmdkernel.Effect{{Kind: "thread.created", After: cmdkernel.Target{Owner: repo, ObjectIDs: []string{"thread"}, Path: "space"}}}}
	r := cmdexec.Result{RequestID: "request", CommandID: "thread.create", Status: "completed", Receipts: []cmdkernel.Receipt{receipt}}
	exports := Definition{Result: ResultCollaboration, Exports: PageExports()}.StepExports(false)
	out, _ := exports.Outputs(r)
	if len(out) != 5 || out["page"] != "p" || out["repository"] != "r" || out["commit"] != "" || out["path"] != "" {
		t.Fatal("storage or object identity escaped", out)
	}
	r.ActionID = "action"
	if out, _ := (Definition{}).StepExports(true).Outputs(r); len(out) != 3 {
		t.Fatal("query leaked subject", out)
	}
	if out, _ := RepositoryExports().Outputs(r); len(out) != 4 || out["repository"] != "r" {
		t.Fatal(out)
	}
	r.Receipts = nil
	r.Target = &cmdkernel.Target{Owner: repo, Path: "file"}
	v := FileExports()
	if out, _ := v.Outputs(r); len(out) != 3 {
		t.Fatal("unverified intention leaked", out)
	}
	v.Confirmed = true
	if out, _ := v.Outputs(r); out["path"] != "file" || out["page"] != "p" {
		t.Fatal(out)
	}
	r.Status = "failed"
	if out, _ := v.Outputs(r); len(out) != 3 {
		t.Fatal("failed intention leaked", out)
	}
	for _, bad := range []struct {
		query bool
		v     Exports
	}{
		{true, PageExports()},
		{false, Exports{Fields: commandschema.CommandID}},
		{false, Exports{Fields: commandschema.Commit}},
		{false, Exports{Content: v.Content}},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("invalid declaration installed")
				}
			}()
			_ = (Definition{Exports: bad.v}).StepExports(bad.query)
		}()
	}
}
