package commandaudit

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

const pageReadFile = "internal/app/page_read.go"

// Every listed reader has one preparation, start and target check. Body
// readers also share publication. The other three carry typed results with
// separate command and snapshot ports checked in the workspace audits.
type pageReadRoute struct {
	prepare, start, current string
	publish, install, field string
	command, snapshot       string
	target                  []string
}

var pageReads = map[string]pageReadRoute{
	tagReadFile: {prepare: "prepareTagRead", start: "beginTagRead", current: "tagReadCurrent", publish: "publishTagResult", field: "tagContent",
		target: []string{"readtarget.SameRepository(p.repo, plan.repo)", "p.Kind() == pagekind.Tag", "p.tag.DocumentTarget(p.SourceRevision()) == plan.target"}},
	"internal/app/blame_read_result.go": {prepare: "loadBlame", start: "beginBlameRead", current: "blameReadCurrent", publish: "publishBlameResult", install: "showBlame",
		target: []string{"(plan.execution != nil || plan.next.Unverified)", "p.Kind() == pagekind.Blame", "readtarget.SameRepository(p.repo, plan.repo)", "p.SourceRevision() == plan.next.Revision", "p.CurrentPath() == plan.next.Path"}},
	"internal/app/search_read_result.go": {prepare: "newSearchRead", start: "beginSearchRead", current: "searchReadCurrent", publish: "publishSearchResult", install: "showResults",
		target: []string{"(plan.execution != nil || plan.Next.Saved)", "p.search.Owns(plan.generation)", "readtarget.SameRepository(p.repo, plan.repo)", "p.Kind() == pagekind.Search", "p.SourceRevision() == plan.Revision"}},
	"internal/app/search_context_result.go": {prepare: "searchContext", start: "beginNearbyRead", current: "nearbyCurrent", publish: "publishNearby", install: "WithNearby",
		target: []string{"readtarget.SameRepository(p.repo, plan.repo)", "p.SourceRevision() == plan.revision", "resultProjectionToken(p) == plan.projection", "p.search.Asks(plan.wanted)"}},
	"internal/app/filebody_result.go": {prepare: "prepareFileBodyRead", start: "beginFileBodyRead", current: "fileBodyReadCurrent", publish: "publishFileBody", install: "installFileBodyResult",
		target: []string{"readtarget.SameComparison(p.repo, plan.repo, plan.input.Comparison, plan.input.Scope)", "fileBodyPoseKey(p) == plan.sourceKey"}},
	"internal/app/history_read_result.go": {
		prepare: "prepareHistoryRead", start: "beginHistoryRead", current: "historyReadCurrent",
		command: "publishCommandHistoryResult", snapshot: "installSnapshotHistoryResult",
		target: []string{"plan.current(a)", "!plan.installed", "plan.page.primary.Owns(plan.generation)", "a.externalPageReadCurrent(plan.external, plan.owner, plan.page)", "plan.sourceCurrent()"},
	},
	"internal/app/detail_read_result.go": {
		prepare: "prepareDetailRead", start: "beginDetailRead", current: "detailReadCurrent",
		command: "publishCommandDetailResult", snapshot: "installSnapshotDetailResult",
		target: []string{"plan.ownsPage(a)", "(direct || plan.bound(a))", "(plan.slot != &p.detailJob || p.detail.Owns(plan.generation))",
			"p.timeline.Selected().Revision() == plan.selection", "plan.poseCurrent()", "a.externalPageReadCurrent(plan.external, plan.owner, p)", "readtarget.SameComparison(p.repo, plan.repo, plan.Comparison, plan.Scope)"},
	},
	"internal/app/page_restore_read.go": {
		prepare: "beginPageRestore", start: "beginPageRestore", current: "pageRestoreReadCurrent",
		command: "publishCommandPageRestore", snapshot: "publishSnapshotPageRead",
		target: []string{"plan.current(a)", "plan.handoff == nil", "plan.snapshot != nil", "plan.page.primary.Reading(plan.generation)"},
	},
}

// A read reports its own body, under the guard it started with. Only the read of
// a page that a command has just opened answers for that command instead, and
// then the command's own guard decides whether the result still belongs to it.
const (
	tagReadFile = "internal/app/tag_read_result.go"
	tagReceipt  = "v.commandEffects, v.commandGuard = []cmdkernel.Effect{opening.Loaded(content)}, opening.TaskGuard(p.primaryJob.Seq)"
)

// pageReadIdentity is what pageRead fixes when a read is prepared or started.
var pageReadIdentity = []string{"owner", "page", "repo", "slot", "guard", "execution", "task", "generation"}

// Only command entry points bind a new environment. Restores and child
// reads must keep their existing binding, even for the same repository.
var pageReadCommands = map[string]string{
	"internal/app/blame_read_result.go:loadBlame":         "read",
	"internal/app/search_context_result.go:searchContext": "read",
	"internal/app/search_read_result.go:searchText":       "plan",
	"internal/app/tag_read_result.go:loadTag":             "plan",
	"internal/app/filebody_result.go:readCommandFileBody": "plan",
	"internal/app/history_requests.go:historyMode":        "plan",
	"internal/app/detail_requests.go:readCommandDetail":   "plan",
	"internal/app/detail_read_result.go:readFileSide":     "plan",
}

// Check the conjunction in each predicate. A comparison hidden in an
// alternative branch must not count as a condition of successful delivery.
var readPredicates = map[string][]string{
	"authorized": {"r.owner != nil", "r.page != nil", "r.repo != nil", "r.slot != nil", "r.generation == 0", "pages.ReadAuthority(r.guard, snapshot, r.execution != nil, parent != nil)", "r.guard.Matches(a.liveOpenPageGuard(r.owner, r.page))"},
	"ownsSlot":   {"r.slot != nil", "r.generation != 0", "r.slot.Seq == r.generation"},
	"ownsPage":   {"!a.closing", "r.owner != nil", "r.page != nil", "r.guard.PageIncarnation != 0", "r.ownsSlot()", "r.guard.Matches(a.liveOpenPageGuard(r.owner, r.page))", "a.commands.active == r.execution", "a.commands.activeTask == r.task"},
	"bound":      {"r.resources.binding != nil", "a.taskBinding == r.resources.binding", "(r.execution == nil) == (r.task == nil)"},
	"current":    {"r.ownsPage(a)", "r.bound(a)"},
}

func pageReadSource(r *Report, rel string, file *ast.File) {
	if !application(rel) {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "page read "+reason+": "+rel) }
	read, listed := pageReads[rel]
	if listed {
		ports := []string{read.publish}
		if read.command != "" {
			ports = []string{read.command, read.snapshot}
		}
		for _, name := range append(ports, read.prepare, read.start, read.current) {
			if !slices.ContainsFunc(file.Decls, func(d ast.Decl) bool { fn, ok := d.(*ast.FuncDecl); return ok && fn.Name.Name == name }) {
				issue("lost " + name)
			}
		}
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		name := ""
		if fn != nil {
			name = fn.Name.Name
			if fn.Recv != nil && strings.TrimPrefix(nodePublicationText(fn.Recv.List[0].Type), "*") == "pageRead" && rel != pageReadFile {
				issue("gains a method outside its file " + name)
			}
		}
		bindAt := pageReadCommands[rel+":"+name]
		bound := false
		ast.PreorderStack(decl, nil, func(n ast.Node, stack []ast.Node) bool {
			switch x := n.(type) {
			case *ast.CompositeLit:
				if x.Type != nil && nodePublicationText(x.Type) == "pageRead" && !(rel == pageReadFile && name == "newPageRead") {
					issue("is assembled by hand in " + name)
				}
			case *ast.SelectorExpr:
				switch x.Sel.Name {
				case "bindCommand":
					call, ok := stack[len(stack)-1].(*ast.CallExpr)
					if !ok || call.Fun != x || bindAt == "" || bound || nodePublicationText(call) != bindAt+".bindCommand(a)" {
						issue("rebinds a read in " + name)
					}
					bound = true
				case "repositoryTaskResources":
					if !(rel == pageReadFile && name == "bindCommand" || rel == "internal/app/app.go" && name == "taskRepo") {
						issue("selects a second task environment in " + name)
					}
				}
				if !allowedPageHandoff(rel, name, x, stack) {
					issue("uses a handoff outside its original publication in " + name)
				}
				if x.Sel.Name == "newPageRead" && !(listed && name == read.prepare || rel == "internal/app/external_pages.go" && name == "readExternalPage") {
					issue("is prepared outside a listed read in " + name)
				}
				if rel == pageReadFile && x.Sel.Name == "install" && !(name == "publish" && installsInPublication(x, stack)) {
					issue("installs outside its publication in " + name)
				}
			case *ast.Ident:
				if listed && read.install != "" && x.Name == read.install && name != read.install && !(name == read.publish && installFunction(stack)) {
					issue("installs outside its publication in " + name)
				}
			case *ast.KeyValueExpr:
				if key, ok := x.Key.(*ast.Ident); ok && rel != pageReadFile && (key.Name == "commandEffects" || key.Name == "commandGuard") {
					issue("replaces the receipt of a read in " + name)
				}
			case *ast.AssignStmt:
				for _, lhs := range x.Lhs {
					sel, ok := lhs.(*ast.SelectorExpr)
					if ok && rel != pageReadFile && (sel.Sel.Name == "commandEffects" || sel.Sel.Name == "commandGuard") && !(rel == tagReadFile && name == read.publish && nodePublicationText(x) == tagReceipt) {
						issue("replaces the receipt of a read in " + name)
					}
					if listed && ok && read.field != "" && sel.Sel.Name == read.field && !(name == read.publish && installFunction(stack)) {
						issue("installs outside its publication in " + name)
					}
				}
			}
			return true
		})
		if fn == nil || fn.Body == nil {
			continue
		}
		if bindAt != "" && !bound {
			issue("does not bind the admitted command in " + name)
		}
		if rel == pageReadFile {
			for _, guard := range map[string][]string{
				"bindCommand":      {"r.resources = a.repositoryTaskResources(r.execution, r.slot, r.repo)"},
				"newPageRead":      {"owner: s, page: p, repo: p.repo, slot: slot, guard: a.liveOpenPageGuard(s, p), execution: e"},
				"start":            {"if r.slot == nil || r.generation != 0 || r.guard.PageIncarnation == 0 {", "previous := r.slot.Seq", "a.runTask(r.execution, parent, r.slot, location, operation, r.resources, cmdkernel.DiscardCanceledRead, work)", "if r.slot.Seq == previous {", "r.generation, r.task = r.slot.Seq, r.slot.Command"},
				"discard":          {"if !r.ownsSlot() {"},
				"nextPageRead":     {"r.slot, r.generation, r.task = slot, 0, nil", "return r"},
				"restoredWorktree": {"r.repo = r.page.repo", "r.guard.Owner = a.historyOwner(r.owner, r.page)", "return &r"},
				"inlineDetail":     {"r.generation, r.task = r.slot.Seq, parent"},
				"publish":          {"if r.execution == nil {", "if !ready {", "e, guard := r.execution, r.task.Kernel.Guard", "Before: cmdkernel.Target{Owner: guard.Owner,", "After: cmdkernel.Target{Owner: guard.Owner,", "effects, live := []cmdkernel.Effect{fact}, guard", "effects, live = v.commandEffects, v.commandGuard", "r.task.Kernel.Commit(live, effects, "},
			}[name] {
				if !strings.Contains(nodePublicationText(fn.Body), guard) {
					issue("guard missing " + name + ": " + guard)
				}
			}
			if required, ok := readPredicates[name]; ok {
				facts := requiredFacts(fn)
				for _, fact := range required {
					if !slices.Contains(facts, fact) {
						issue("guard missing " + name + ": " + fact)
					}
				}
			}
		}
		if !listed {
			continue
		}
		body := nodePublicationText(fn.Body)
		if name == read.start && !strings.Contains(body, "plan.start(a, parent, ") {
			issue("starts without the shared start in " + name)
		}
		if name == read.current {
			held := requiredFacts(fn)
			facts := read.target
			if read.publish != "" {
				facts = append([]string{"plan.current(a)"}, facts...)
			}
			for _, fact := range facts {
				if !slices.Contains(held, fact) {
					issue("guard missing " + name + ": " + fact)
				}
			}
		}
		if name == read.publish {
			if !strings.Contains(body, "plan.publish(a, ") {
				issue("publishes without the shared publication in " + name)
			}
			if name != "publishBlameResult" && !pageReadAdmitted(fn, read.current) { // blamePublicationAdmitted checks Blame.
				issue("publication acts before its admission in " + name)
			}
		}
	}
}

// Only an accepted search, history expansion or staged merge can transfer an
// existing read to a new task. The shallow notice and linked worktree
// handoff are separate, synchronous operations.
func allowedPageHandoff(rel, caller string, sel *ast.SelectorExpr, stack []ast.Node) bool {
	switch sel.Sel.Name {
	case "nextPageRead", "inlineDetail", "restoredWorktree":
	default:
		return true
	}
	call, ok := stack[len(stack)-1].(*ast.CallExpr)
	if !ok || call.Fun != sel {
		return false
	}
	text := nodePublicationText(call)
	under := func(guard string) bool {
		for _, n := range stack {
			if cond, ok := n.(*ast.IfStmt); ok && cond.Body.Pos() < sel.Pos() && sel.End() < cond.Body.End() && nodePublicationText(cond.Cond) == guard {
				return true
			}
		}
		return false
	}
	switch rel {
	case "internal/app/history_read_result.go":
		return caller == "beginHistoryRead" && text == "plan.nextPageRead(p.primaryReadSlot())" && under("history.ContinueWindow(next, published, plan.installed, err) && plan.current(a)")
	case "internal/app/search_read_result.go":
		return caller == "publishSearchResult" && text == "plan.nextPageRead(&p.searchJob)" && under("delivery.Context && plan.current(a)")
	case "internal/app/detail_read_result.go":
		if caller == "beginDetailRead" {
			return text == "plan.nextPageRead(&p.statsJob)" && under("result.ContinueMerge(published, pending) && plan.current(a)") ||
				text == "plan.inlineDetail(parent)" && under("plan.Read.Immediate(selected)")
		}
	case "internal/app/page_restore_read.go":
		return caller == "installRestoredPageRead" && text == "plan.restoredWorktree(a)"
	}
	return false
}

// installFunction reports whether the innermost function on the stack is the
// install function of a pageReadResult.
func installFunction(stack []ast.Node) bool {
	for i := len(stack) - 1; i > 0; i-- {
		if _, ok := stack[i].(*ast.FuncLit); !ok {
			continue
		}
		switch holder := stack[i-1].(type) {
		case *ast.KeyValueExpr:
			return nodePublicationText(holder.Key) == "install"
		case *ast.AssignStmt:
			return len(holder.Lhs) == 1 && nodePublicationText(holder.Lhs[0]) == "v.install"
		}
		return false
	}
	return false
}

// installsInPublication accepts a call of install without an execution, or in
// the change that the execution commits.
func installsInPublication(sel *ast.SelectorExpr, stack []ast.Node) bool {
	if call, ok := stack[len(stack)-1].(*ast.CallExpr); !ok || call.Fun != sel {
		return false
	}
	for i := len(stack) - 1; i > 0; i-- {
		switch n := stack[i].(type) {
		case *ast.FuncLit:
			call, ok := stack[i-1].(*ast.CallExpr)
			return ok && nodePublicationText(call.Fun) == "r.task.Kernel.Commit"
		case *ast.IfStmt:
			if nodePublicationText(n.Cond) == "r.execution == nil" {
				return true
			}
		}
	}
	return false
}

// checkPageReads follows types where pageReadSource only sees names: whatever a
// variable is called, no code outside page_read.go changes what a read was
// started with, and a listed read starts tasks and commits only through it.
func checkPageReads(r *Report, packages []*appsource.Package) {
	for _, pkg := range packages {
		if pkg.Path != appsource.Path {
			continue
		}
		checkReadingOperations(r, pkg)
		read, _ := pkg.Host.Scope().Lookup("pageRead").(*types.TypeName)
		if read == nil {
			continue
		}
		page := pkg.Host.Scope().Lookup("page")
		identity := map[types.Object]bool{}
		for f := range read.Type().Underlying().(*types.Struct).Fields() {
			identity[f] = slices.Contains(pageReadIdentity, f.Name())
		}
		for _, file := range pkg.Files {
			rel := pkg.File(pkg.FileSet.PositionFor(file.Pos(), false).Filename)
			if rel == pageReadFile {
				continue
			}
			route, listed := pageReads[rel]
			ast.PreorderStack(file, nil, func(n ast.Node, stack []ast.Node) bool {
				issue := func(reason string) {
					r.Violations = append(r.Violations, "page read "+reason+" in "+rosterOwner(stack)+": "+rel)
				}
				switch x := n.(type) {
				case *ast.Ident:
					switch o := pkg.Info.Uses[x].(type) {
					case *types.Var:
						if (identity[o] || o.Embedded() && o.Type() == read.Type()) && replaced(pkg.Info, x, stack) {
							issue("changes its identity")
						}
					case *types.Func:
						commit := o.Pkg() != nil && o.Pkg().Path() == kernelPackage && (o.Name() == "Commit" || o.Name() == "CommitGuard")
						if listed && (startsWork(o, read.Type()) || commit && !route.permitsCommit(o, stack)) {
							issue("bypasses the shared start or publication")
						}
					}
				case *ast.AssignStmt:
					for _, lhs := range x.Lhs {
						if star, ok := ast.Unparen(lhs).(*ast.StarExpr); ok && holdsPageRead(pkg.Info.TypeOf(star), read.Type()) {
							issue("changes its identity")
						} else if ok && page != nil && pkg.Info.TypeOf(star) == page.Type() {
							issue("replaces a whole page")
						}
					}
				}
				return true
			})
		}
	}
}

// A workspace reader may commit its typed result only in the original
// command publication. An alias or a call in a snapshot port is not a receipt.
func (route pageReadRoute) permitsCommit(f *types.Func, stack []ast.Node) bool {
	if f.Name() != "Commit" || route.command == "" || rosterOwner(stack) != route.command || len(stack) < 2 {
		return false
	}
	sel, ok := stack[len(stack)-1].(*ast.SelectorExpr)
	call, direct := stack[len(stack)-2].(*ast.CallExpr)
	if !ok || !direct || call.Fun != sel {
		return false
	}
	target := nodePublicationText(sel.X)
	return target == "plan.task.Kernel" || route.command == "publishCommandDetailResult" && target == "e.Kernel"
}

// startsWork reports a function that is given background work to run, other
// than the methods of pageRead.
func startsWork(f *types.Func, read types.Type) bool {
	sig := f.Signature()
	if recv := sig.Recv(); recv != nil {
		if p, ok := recv.Type().(*types.Pointer); ok && p.Elem() == read {
			return false
		}
	}
	for v := range sig.Params().Variables() {
		work, ok := v.Type().Underlying().(*types.Signature)
		if !ok || work.Results().Len() != 2 {
			continue
		}
		if _, ok := work.Results().At(0).Type().Underlying().(*types.Signature); ok {
			return true
		}
	}
	return false
}

func holdsPageRead(t, read types.Type) bool {
	if t == read {
		return true
	}
	if s, ok := t.Underlying().(*types.Struct); ok {
		for f := range s.Fields() {
			if f.Embedded() && f.Type() == read {
				return true
			}
		}
	}
	return false
}

// replaced reports whether the field itself changes or its address is taken.
// What a pointer field points at belongs to somebody else.
func replaced(info *types.Info, id *ast.Ident, stack []ast.Node) bool {
	expr := ast.Expr(id)
	for _, parent := range slices.Backward(stack) {
		switch p := parent.(type) {
		case *ast.SelectorExpr:
			if p.Sel != expr {
				if _, pointer := info.TypeOf(expr).Underlying().(*types.Pointer); pointer {
					return false
				}
				if s := info.Selections[p]; s != nil && s.Kind() == types.MethodVal {
					_, pointer := s.Obj().(*types.Func).Signature().Recv().Type().(*types.Pointer)
					return pointer
				}
			}
			expr = p
		case *ast.ParenExpr:
			expr = p
		case *ast.UnaryExpr:
			return p.Op == token.AND
		case *ast.IncDecStmt:
			return true
		case *ast.AssignStmt:
			return slices.Contains(p.Lhs, expr)
		case *ast.RangeStmt:
			return p.Key == expr || p.Value == expr
		default:
			return false
		}
	}
	return false
}

// pageReadAdmitted reports whether the first statement gives up a result that
// no longer belongs to the page.
func pageReadAdmitted(fn *ast.FuncDecl, current string) bool {
	if len(fn.Body.List) < 2 {
		return false
	}
	stmt, ok := fn.Body.List[0].(*ast.IfStmt)
	return ok && stmt.Init == nil && nodePublicationText(stmt.Cond) == "!a."+current+"(plan)" && len(stmt.Body.List) == 2 &&
		nodePublicationText(stmt.Body.List[0]) == "plan.discard()" && nodePublicationText(stmt.Body.List[1]) == "return false"
}

// requiredFacts lists what must hold for a predicate to return true: the parts
// of its last return, and the negation of what an earlier guard rejects.
func requiredFacts(fn *ast.FuncDecl) []string {
	var facts []string
	for i, stmt := range fn.Body.List {
		switch s := stmt.(type) {
		case *ast.IfStmt:
			if s.Init != nil || s.Else != nil || len(s.Body.List) != 1 || nodePublicationText(s.Body.List[0]) != "return false" {
				return nil
			}
			for _, part := range operands(s.Cond, token.LOR) {
				facts = append(facts, negated(part))
			}
		case *ast.ReturnStmt:
			if i != len(fn.Body.List)-1 || len(s.Results) != 1 {
				return nil
			}
			for _, part := range operands(s.Results[0], token.LAND) {
				facts = append(facts, nodePublicationText(part))
			}
		case *ast.AssignStmt:
			if s.Tok != token.DEFINE {
				return nil
			}
		default:
			return nil
		}
	}
	return facts
}

func operands(expr ast.Expr, op token.Token) []ast.Expr {
	if b, ok := expr.(*ast.BinaryExpr); ok && b.Op == op {
		return append(operands(b.X, op), operands(b.Y, op)...)
	}
	return []ast.Expr{expr}
}

func negated(expr ast.Expr) string {
	if u, ok := expr.(*ast.UnaryExpr); ok && u.Op == token.NOT {
		return nodePublicationText(u.X)
	}
	if b, ok := expr.(*ast.BinaryExpr); ok {
		if op := map[token.Token]string{token.NEQ: "==", token.EQL: "!=", token.LSS: ">=", token.GEQ: "<"}[b.Op]; op != "" {
			return nodePublicationText(b.X) + " " + op + " " + nodePublicationText(b.Y)
		}
	}
	return "!(" + nodePublicationText(expr) + ")"
}
