package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPageReadsShareOneStartCheckAndPublication(t *testing.T) {
	root, err := FindRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	const tag, blame, context, body, shared = "internal/app/tag_read_result.go", "internal/app/blame_result.go", "internal/app/search_context_result.go", "internal/app/filebody_result.go", pageReadFile
	for _, tc := range []struct{ file, old, new, want string }{
		{shared, "", "", ""},
		{shared, "a.taskBinding == r.resources.binding", "true", "guard missing current: a.taskBinding == r.resources.binding"},
		{shared, "r.slot.Seq == r.generation &&", "(r.slot.Seq == r.generation || r.execution == nil) &&", "guard missing current: r.slot.Seq == r.generation"},
		{shared, "	return !a.closing &&", "	if a.commands.active == nil {\n		return true\n	}\n	return !a.closing &&", "guard missing current"},
		{shared, "	if r.slot.Seq == previous {\n		return false\n	}\n", "", "guard missing start"},
		{shared, "a.runTask(r.execution, parent, r.slot,", "a.runTask(nil, parent, r.slot,", "guard missing start"},
		{shared, "Before: cmdkernel.Target{Owner: guard.Owner", "Before: cmdkernel.Target{Owner: r.guard.Owner", "guard missing publish"},
		{tag, "", "", ""},
		{tag, "return plan.current(a) &&", "return plan.generation != 0 &&", "guard missing tagReadCurrent: plan.current(a)"},
		{tag, `p.kind == "tag" &&`, "", `guard missing tagReadCurrent: p.kind == "tag"`},
		{tag, "		plan.discard()\n", "", "publication acts before its admission"},
		{tag, "!plan.publish(a, v)", "plan.task.Kernel.Commit(plan.task.Kernel.Guard, nil, nil) != nil", "bypasses the shared start or publication"},
		{tag, "	plan.record = ", "	plan.guard = a.liveOpenPageGuard(plan.owner, plan.page)\n	plan.record = ", "changes its identity in loadTag"},
		{tag, "pageRead: a.newPageRead(s, p, &p.primaryJob, e)", "pageRead: pageRead{owner: s, page: p, execution: e}", "is assembled by hand"},
		{tag, "func (a *App) publishTagResult", "func (a *App) publishTag", "lost publishTagResult"},
		{blame, "", "", ""},
		{blame, "|| p.blame.Reading(plan.generation)", "|| true", "publication acts before its admission"},
		{blame, "p, restoring := plan.page, plan.next.Unverified", "p, restoring := plan.page, false", "publication acts before its admission"},
		{context, "", "", ""},
		{context, "|| p.matchRow != plan.row ", "", "guard missing searchContextReadCurrent: p.matchRow == plan.row"},
		{context, "	if plan.hit.Line > 0 && !plan.cached {\n		a.beginSearchContextRead(plan, nil)", "	installSearchContextResult(plan, searchContextResult{})\n	if plan.hit.Line > 0 && !plan.cached {\n		a.beginSearchContextRead(plan, nil)", "installs outside its publication"},
		{body, "", "", ""},
		{body, "&& !fileBodyResultMatches(plan, result)", "&& false", "source or result guard missing"},
		{"internal/app/other.go", "", "package app\nfunc helper(){a.newPageRead(s, p, slot, nil)}", "is prepared outside a listed read"},
		{"internal/app/other.go", "", "package app\nfunc(r *pageRead)install(){}", "gains a method outside its file"},
	} {
		text := tc.new
		if tc.file != "internal/app/other.go" {
			raw, err := os.ReadFile(filepath.Join(root, tc.file))
			if err != nil {
				t.Fatal(err)
			}
			if text = string(raw); tc.old != "" {
				if strings.Count(text, tc.old) != 1 {
					t.Fatal("the example no longer matches the source", tc.file, tc.old)
				}
				text = strings.Replace(text, tc.old, tc.new, 1)
			}
		}
		dir := t.TempDir()
		writeSource(t, dir, "base.go", fixture)
		path := filepath.Join(dir, tc.file)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(dir)
		if err != nil {
			t.Fatal(err)
		}
		if tc.file == shared {
			reviewed := 0
			for _, f := range r.Functions {
				if strings.HasPrefix(f.Key, shared+":") {
					reviewed++
				}
			}
			if reviewed < 6 {
				t.Error("the shared read escapes function review", reviewed)
			}
		}
		var found []string
		for _, v := range r.Violations {
			if strings.HasPrefix(v, "page read ") || strings.Contains(v, "guard missing") || strings.Contains(v, "admission") {
				found = append(found, v)
			}
		}
		if issues := strings.Join(found, "\n"); tc.want == "" && issues != "" || !strings.Contains(issues, tc.want) {
			t.Errorf("%s: %q -> %q\nwant %q\n%s", tc.file, tc.old, tc.new, tc.want, issues)
		}
	}
}
