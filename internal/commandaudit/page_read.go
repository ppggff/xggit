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

// pageReads lists the reads that run through pageRead: for each, the functions
// that prepare it, start it, compare its target, publish it and install it, the
// page field it fills when no function does, and what its target has to match.
var pageReads = map[string]struct {
	prepare, start, current, publish, install, field string
	target                                           []string
}{
	tagReadFile: {"prepareTagRead", "beginTagRead", "tagReadCurrent", "publishTagResult", "", "tagContent",
		[]string{"readtarget.SameRepository(p.repo, plan.repo)", "p.Kind() == pagekind.Tag", "p.tag.DocumentTarget(p.SourceRevision()) == plan.target"}},
	"internal/app/blame_read_result.go": {"beginBlameRead", "beginBlameRead", "blameReadCurrent", "publishBlameResult", "showBlame", "",
		[]string{"(plan.execution != nil || plan.next.Unverified)", "p.Kind() == pagekind.Blame", "readtarget.SameRepository(p.repo, plan.repo)", "p.SourceRevision() == plan.next.Revision", "p.CurrentPath() == plan.next.Path"}},
	"internal/app/search_read_result.go": {"newSearchRead", "beginSearchRead", "searchReadCurrent", "publishSearchResult", "showResults", "",
		[]string{"(plan.execution != nil || plan.Next.Saved)", "p.search.Owns(plan.generation)", "readtarget.SameRepository(p.repo, plan.repo)", "p.Kind() == pagekind.Search", "p.SourceRevision() == plan.Revision"}},
	"internal/app/search_context_result.go": {"readNearby", "beginNearbyRead", "nearbyCurrent", "publishNearby", "WithNearby", "",
		[]string{"readtarget.SameRepository(p.repo, plan.repo)", "p.SourceRevision() == plan.revision", "resultProjectionToken(p) == plan.projection", "p.search.Asks(plan.wanted)"}},
	"internal/app/filebody_result.go": {"prepareFileBodyRead", "beginFileBodyRead", "fileBodyReadCurrent", "publishFileBody", "installFileBodyResult", "",
		[]string{"readtarget.SameComparison(p.repo, plan.repo, plan.input.Comparison, plan.input.Scope)", "fileBodyPoseKey(p) == plan.sourceKey"}},
}

// A read reports its own body, under the guard it started with. Only the read of
// a page that a command has just opened answers for that command instead, and
// then the command's own guard decides whether the result still belongs to it.
const (
	tagReadFile = "internal/app/tag_read_result.go"
	tagReceipt  = "v.commandEffects, v.commandGuard = []cmdkernel.Effect{opening.Loaded(content)}, opening.TaskGuard(p.primaryJob.Seq)"
)

// pageReadIdentity is what pageRead fixes when a read is prepared or started.
var pageReadIdentity = []string{"owner", "page", "repo", "slot", "guard", "task", "generation"}

func pageReadSource(r *Report, rel string, file *ast.File) {
	if !application(rel) {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "page read "+reason+": "+rel) }
	read, listed := pageReads[rel]
	if listed {
		for _, name := range []string{read.prepare, read.start, read.current, read.publish} {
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
		ast.PreorderStack(decl, nil, func(n ast.Node, stack []ast.Node) bool {
			switch x := n.(type) {
			case *ast.CompositeLit:
				if x.Type != nil && nodePublicationText(x.Type) == "pageRead" && !(rel == pageReadFile && name == "newPageRead") {
					issue("is assembled by hand in " + name)
				}
			case *ast.SelectorExpr:
				if x.Sel.Name == "newPageRead" && !(listed && name == read.prepare) {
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
		if rel == pageReadFile {
			for _, guard := range map[string][]string{
				"newPageRead": {"owner: s, page: p, repo: p.repo, slot: slot, guard: a.historyOwnerGuard(s, p), execution: e"},
				"start":       {"previous := r.slot.Seq", "a.runTask(r.execution, parent, r.slot, location, operation, r.resources, cmdkernel.DiscardCanceledRead, work)", "if r.slot.Seq == previous {", "r.generation, r.task = r.slot.Seq, r.slot.Command"},
				"discard":     {"if r.generation == 0 || r.slot.Seq != r.generation {"},
				"publish":     {"if r.execution == nil {", "if !ready {", "e, guard := r.execution, r.task.Kernel.Guard", "Before: cmdkernel.Target{Owner: guard.Owner,", "After: cmdkernel.Target{Owner: guard.Owner,", "effects, live := []cmdkernel.Effect{fact}, guard", "effects, live = v.commandEffects, v.commandGuard", "r.task.Kernel.Commit(live, effects, "},
			}[name] {
				if !strings.Contains(nodePublicationText(fn.Body), guard) {
					issue("guard missing " + name + ": " + guard)
				}
			}
			if name == "current" {
				held := requiredFacts(fn)
				for _, fact := range []string{"!a.closing", "r.owner != nil", "r.page != nil", "r.resources.binding != nil", "r.generation != 0", "(r.execution == nil) == (r.task == nil)", "r.slot.Seq == r.generation", "r.guard.Matches(a.liveOpenPageGuard(r.owner, r.page))", "a.commands.active == r.execution", "a.commands.activeTask == r.task", "a.taskBinding == r.resources.binding"} {
					if !slices.Contains(held, fact) {
						issue("guard missing current: " + fact)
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
			for _, fact := range append([]string{"plan.current(a)"}, read.target...) {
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
			_, listed := pageReads[rel]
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
						if listed && (startsWork(o, read.Type()) || o.Pkg() != nil && o.Pkg().Path() == kernelPackage && (o.Name() == "Commit" || o.Name() == "CommitGuard")) {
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
