// Package structure checks how the application is divided: which packages may
// import which, which feature owns every host file and every shared field, and
// how often code writes a field that another feature owns.
package structure

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"xggit/internal/appsource"
)

// File says which feature a host file belongs to and why it is in the host.
type File struct{ Name, Owner, Kind string }

// Field says which feature owns a field of the shared host structs, what the
// field holds, where it is saved, and how many writes come from code
// of another owner.
type Field struct {
	Struct, Name, Owner, Class, Saved string
	Outside                           int
}

// Kinds of host files. A split file still has to move into its owner's package;
// the others are what the host keeps for a feature or for itself.
var kinds = []string{"split", "mount", "coordination", "registry"}

// Owners are the features, plus the parts shared by features: the pages, the
// command kernel, text, and the application itself.
var owners = strings.Fields(`about activity app avatars blame body browse catalog cli clipboard collaboration
	compare connections detail export external favorites files history kernel keyboard logs
	navigator operations page pages palette panels presentation repositories restart search sequence
	settings sidebar tag tasks text theme undo updates versions workspace`)

// Classes of fields: chosen by the user, read from a source, computed from the
// two, or belonging to a running task or component.
var classes = []string{"state", "content", "derived", "runtime"}

// Shared lists the host structs whose fields several features still use.
var shared = []string{"App", "session", "page", "pageState", "historyPageState", "detailSlot", "uiCommandPanel", "definitionRuntime", "sequenceRuntime", "workspaceRuntime"}

// Values are the shared structs that change only by being replaced. Their
// fields are written by their own methods, which work on a copy.
var values = []string{"pageState"}

func rows(text string, columns int) ([][]string, error) {
	var out [][]string
	scan := bufio.NewScanner(strings.NewReader(text))
	for line := 1; scan.Scan(); line++ {
		row := strings.Fields(scan.Text())
		if len(row) == 0 || strings.HasPrefix(row[0], "#") {
			continue
		}
		if len(row) != columns {
			return nil, fmt.Errorf("line %d: %d columns, want %d", line, len(row), columns)
		}
		out = append(out, row)
	}
	return out, scan.Err()
}

func ParseFiles(text string) ([]File, error) {
	list, err := rows(text, 3)
	var out []File
	for _, r := range list {
		out = append(out, File{r[0], r[1], r[2]})
	}
	return out, err
}

func ParseFields(text string) ([]Field, error) {
	list, err := rows(text, 5)
	var out []Field
	for _, r := range list {
		owner, name, _ := strings.Cut(r[0], ".")
		n, err := strconv.Atoi(r[4])
		if err != nil {
			return nil, err
		}
		out = append(out, Field{owner, name, r[1], r[2], r[3], n})
	}
	return out, err
}

// CheckFiles compares the table with the host's files.
func CheckFiles(table []File, present []string) []string {
	var issues []string
	listed := map[string]bool{}
	for _, f := range table {
		if listed[f.Name] {
			issues = append(issues, "listed twice: "+f.Name)
		}
		listed[f.Name] = true
		if !slices.Contains(present, f.Name) {
			issues = append(issues, "listed but gone: "+f.Name)
		}
		if !slices.Contains(owners, f.Owner) {
			issues = append(issues, "unknown owner: "+f.Name+" "+f.Owner)
		}
		if !slices.Contains(kinds, f.Kind) {
			issues = append(issues, "unknown kind: "+f.Name+" "+f.Kind)
		}
	}
	for _, name := range present {
		if !listed[name] {
			issues = append(issues, "new host file has no owner: "+name)
		}
	}
	return issues
}

// Imports maps each internal package to what its production files import. Tests,
// scripts and the commands under cmd are not part of the check.
func Imports(root string) (map[string][]string, error) {
	graph := map[string][]string{}
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, filepath.Dir(name))
		if err != nil {
			return err
		}
		owner := "xggit/" + filepath.ToSlash(rel)
		for _, spec := range file.Imports {
			target, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			if !slices.Contains(graph[owner], target) {
				graph[owner] = append(graph[owner], target)
			}
		}
		return nil
	})
	return graph, err
}

const (
	kernel    = "xggit/internal/cmdkernel"
	execution = "xggit/internal/cmdexec"
	feature   = "xggit/internal/feature"
	testHost  = "xggit/internal/featuretest" // carries out commands in the tests of features
)

// CheckImports enforces the direction host -> features -> feature contract ->
// command execution -> command kernel -> everything else. Shared packages may use
// none of these. Only tests may use the host that is made for them.
func CheckImports(graph map[string][]string) []string {
	var issues []string
	for owner, targets := range graph {
		for _, target := range targets {
			allowed := true
			switch {
			case target == testHost:
				allowed = false
			case owner == appsource.Path || owner == testHost && (target == feature || target == kernel || target == execution):
			case target == appsource.Path || strings.HasPrefix(target, appsource.Path+"/"):
				allowed = false
			case strings.HasPrefix(target, feature+"/"):
				allowed = featureOf(owner) != "" && featureOf(owner) == featureOf(target)
			case target == feature:
				allowed = featureOf(owner) != ""
			case within(target, kernel):
				allowed = within(owner, kernel) || within(owner, execution) || within(owner, feature)
			case within(target, execution):
				allowed = within(owner, execution) || within(owner, feature)
			}
			if !allowed {
				issues = append(issues, owner+" must not import "+target)
			}
		}
	}
	slices.Sort(issues)
	return issues
}

func within(path, owner string) bool {
	return path == owner || strings.HasPrefix(path, owner+"/")
}

func featureOf(path string) string {
	rest, ok := strings.CutPrefix(path, feature+"/")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(rest, "/")
	return name
}

// CheckFields compares the table with the shared structs, and each count with
// the writes found in the host.
func CheckFields(table []Field, files []File, host *appsource.Package) []string {
	var issues []string
	fileOwner := map[string]string{}
	for _, f := range files {
		fileOwner[f.Name] = f.Owner
	}
	known := map[string]Field{}
	for _, f := range table {
		id := f.Struct + "." + f.Name
		if _, ok := known[id]; ok {
			issues = append(issues, "listed twice: "+id)
		}
		known[id] = f
		if !slices.Contains(owners, f.Owner) {
			issues = append(issues, "unknown owner: "+id+" "+f.Owner)
		}
		if !slices.Contains(classes, f.Class) {
			issues = append(issues, "unknown class: "+id+" "+f.Class)
		}
		if f.Outside != 0 {
			issues = append(issues, "outside writes cannot be allowed: "+id)
		}
		if f.Saved != "-" {
			for name := range strings.SplitSeq(f.Saved, ",") {
				if !savedField(host.Host, f.Struct, name) {
					issues = append(issues, "no such saved field: "+id+" "+name)
				}
			}
			switch f.Class {
			case "derived":
				issues = append(issues, "saves what a computation provides: "+id)
			case "content", "runtime":
				issues = append(issues, "saves "+f.Class+" instead of state: "+id)
			}
		}
	}
	for _, name := range shared {
		if host.Host.Scope().Lookup(name) == nil && host.Host.Scope().Lookup("App") != nil {
			issues = append(issues, "no such shared struct: "+name)
		}
	}
	outside := Outside(table, fileOwner, host)
	listed := maps.Clone(known)
	visitSharedFields(host.Host, func(id string, field *types.Var) {
		f, ok := known[id]
		if !ok {
			issues = append(issues, "new shared field has no owner: "+id)
			return
		}
		// State is a value inside the controller, not the controller itself.
		if strings.HasSuffix(id, ".State") && strings.Count(id, ".") == 2 {
			parent := strings.TrimSuffix(id, ".State")
			if listed[parent].Owner != f.Owner {
				issues = append(issues, "feature state changes owner: "+id)
			}
			if f.Class != "state" {
				issues = append(issues, "feature value is not state: "+id)
			}
		} else if engineState(field) != nil && f.Class != "runtime" {
			issues = append(issues, "feature engine is not runtime: "+id)
		}
		delete(known, id)
		if n := outside[id]; n > 0 {
			issues = append(issues, fmt.Sprintf("%s is written %d times outside %s, was 0", id, n, f.Owner))
		}
	})
	for id := range known {
		issues = append(issues, "listed but gone: "+id)
	}
	slices.Sort(issues)
	return issues
}

// savedField reports whether the archive for a host struct has a field. App is
// saved in the workspace file, except for its preferences.
func savedField(pkg *types.Package, owner, name string) bool {
	if owner == "App" && name == "prefs" {
		return true
	}
	archive := map[string]string{"App": "workspaceState", "session": "savedSession", "uiCommandPanel": "workspaceState", "definitionRuntime": "workspaceState", "sequenceRuntime": "workspaceState", "workspaceRuntime": "workspaceState"}[owner]
	if archive == "" {
		archive = "savedPage"
	}
	o := pkg.Scope().Lookup(archive)
	if o == nil {
		return false
	}
	at := o.Type()
	for part := range strings.SplitSeq(name, ".") {
		if p, ok := at.Underlying().(*types.Pointer); ok {
			at = p.Elem()
		}
		// A feature's saved form is embedded, so its fields are promoted.
		o, _, _ := types.LookupFieldOrMethod(at, true, pkg, part)
		field, ok := o.(*types.Var)
		if !ok {
			return false
		}
		at = field.Type()
	}
	return true
}

func structFields(pkg *types.Package, name string) []*types.Var {
	o := pkg.Scope().Lookup(name)
	if o == nil {
		return nil
	}
	st, ok := o.Type().Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	return slices.Collect(st.Fields())
}

// Feature engines own both the active resources and a separate State value.
// Follow the declared type so aliases do not hide writes to an engine's State.
func engineState(field *types.Var) *types.Var {
	named, ok := types.Unalias(field.Type()).(*types.Named)
	if !ok || named.Obj().Name() != "Engine" || named.Obj().Pkg() == nil || !strings.HasPrefix(named.Obj().Pkg().Path(), "xggit/internal/feature/") {
		return nil
	}
	obj, _, _ := types.LookupFieldOrMethod(named, true, named.Obj().Pkg(), "State")
	state, _ := obj.(*types.Var)
	return state
}

func visitSharedFields(pkg *types.Package, visit func(string, *types.Var)) {
	for _, name := range shared {
		for _, v := range structFields(pkg, name) {
			id := name + "." + v.Name()
			visit(id, v)
			if state := engineState(v); state != nil {
				visit(id+".State", state)
			}
		}
	}
}

// Outside counts, for each shared field, the writes from files of other owners.
// A write is an assignment to the field or into it, setting it in a literal,
// taking its address, or a call that can change it in place. It does not follow
// a copied map, slice or pointer: neither passing one to a function, nor a
// local alias, nor a method called on a field that is itself a pointer. A method
// that a feature package declares is not a write either: it is the owner's code
// that changes the owner's state, whoever calls it. Files for other platforms
// are not read.
func Outside(table []Field, fileOwner map[string]string, host *appsource.Package) map[string]int {
	ids, owner := map[types.Object]string{}, map[string]string{}
	for _, f := range table {
		owner[f.Struct+"."+f.Name] = f.Owner
	}
	visitSharedFields(host.Host, func(id string, v *types.Var) {
		ids[v] = id
		// An embedded value from another package is written through its fields.
		named, _ := types.Unalias(v.Type()).(*types.Named)
		if !v.Embedded() || named == nil || named.Obj().Pkg() == host.Host {
			return
		}
		if t, ok := named.Underlying().(*types.Struct); ok {
			for part := range t.Fields() {
				ids[part] = id
			}
		}
	})
	counts := map[string]int{}
	for _, file := range host.Files {
		name := path.Base(host.File(host.FileSet.Position(file.Pos()).Filename))
		ast.PreorderStack(file, nil, func(n ast.Node, stack []ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				// A promoted method writes the embedded value it belongs to.
				if s := host.Info.Selections[sel]; s != nil && s.Kind() == types.MethodVal && changes(s) && !featureMethod(s) {
					for _, v := range selected(s) {
						if field := ids[v]; field != "" && owner[field] != fileOwner[name] {
							counts[field]++
							break
						}
					}
				}
			}
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			field := ids[host.Info.Uses[id]]
			if field != "" && owner[field] != fileOwner[name] && writes(host.Info, id, stack, true) {
				counts[field]++
			}
			return true
		})
	}
	return counts
}

// reading are the parts of a page that a person moves between. Each becomes a
// package of its own, so their files already use nothing that another declares.
var reading = []string{"history", "search", "navigator", "sidebar", "body", "detail"}

// CheckCalls finds what a file that still has to move uses from another part of
// the page. What two of them share is declared in a file of the page or of the
// text, and an action that spans them in a coordination file. Fields are left
// to CheckFields.
func CheckCalls(files []File, host *appsource.Package) []string {
	home := map[string]string{}
	for _, f := range files {
		if f.Kind == "split" && slices.Contains(reading, f.Owner) {
			home[f.Name] = f.Owner
		}
	}
	name := func(at token.Pos) string { return filepath.Base(host.FileSet.Position(at).Filename) }
	seen := map[string]bool{}
	for _, file := range host.Files {
		from := name(file.Pos())
		if home[from] == "" {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			o := host.Info.Uses[id]
			if v, ok := o.(*types.Var); o == nil || o.Pkg() != host.Host || ok && v.IsField() {
				return true
			}
			if owner := home[name(o.Pos())]; owner != "" && owner != home[from] {
				seen[from+" uses "+o.Name()+" of "+owner] = true
			}
			return true
		})
	}
	return slices.Sorted(maps.Keys(seen))
}

// CheckValues finds code that changes a value struct in place: a write into
// one of its fields outside its methods, a pointer to the value, or a method
// that receives one. A method may write into its own copy, but not into what
// the copy shares with the original, and its result must be used. A slice or
// map that is given another name first is not followed.
func CheckValues(host *appsource.Package) []string {
	var issues []string
	owned := map[types.Object]string{}
	for _, name := range values {
		for _, v := range structFields(host.Host, name) {
			owned[v] = name
		}
	}
	valueType := func(t types.Type) string {
		n, _ := types.Unalias(t).(*types.Named)
		if n == nil || n.Obj().Pkg() != host.Host || !slices.Contains(values, n.Obj().Name()) {
			return ""
		}
		return n.Obj().Name()
	}
	for _, file := range host.Files {
		name := path.Base(host.File(host.FileSet.Position(file.Pos()).Filename))
		report := func(n ast.Node, what string) {
			issues = append(issues, fmt.Sprintf("%s:%d %s", name, host.FileSet.Position(n.Pos()).Line, what))
		}
		for _, decl := range file.Decls {
			own, self := "", types.Object(nil)
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv != nil {
				recv := host.Info.TypeOf(fn.Recv.List[0].Type)
				own = valueType(recv)
				if names := fn.Recv.List[0].Names; own != "" && len(names) == 1 {
					self = host.Info.Defs[names[0]]
				}
				if p, ok := recv.(*types.Pointer); ok && valueType(p.Elem()) != "" {
					report(fn, "changes "+valueType(p.Elem())+" through a pointer: "+fn.Name.Name)
				}
			}
			ast.PreorderStack(decl, nil, func(n ast.Node, stack []ast.Node) bool {
				if unary, ok := n.(*ast.UnaryExpr); ok && unary.Op == token.AND && valueType(host.Info.TypeOf(unary.X)) != "" {
					report(unary, "points to "+valueType(host.Info.TypeOf(unary.X)))
				}
				if call := unused(n); call != nil && valueType(host.Info.TypeOf(call)) != "" {
					report(call, "drops the changed "+valueType(host.Info.TypeOf(call)))
				}
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				s := host.Info.Selections[sel]
				if s == nil {
					return true
				}
				for _, v := range selected(s) {
					if value := owned[v]; value != "" && !(value == own && copied(host.Info, sel, stack, self)) && (writes(host.Info, sel, stack, false) || s.Kind() == types.MethodVal && changes(s)) {
						report(sel, "writes "+value+"."+v.Name()+" in place")
						break
					}
				}
				return true
			})
		}
	}
	slices.Sort(issues)
	return issues
}

// unused is the call whose result n throws away.
func unused(n ast.Node) *ast.CallExpr {
	var e ast.Expr
	switch n := n.(type) {
	case *ast.ExprStmt:
		e = n.X
	case *ast.AssignStmt:
		if name, ok := n.Lhs[0].(*ast.Ident); ok && name.Name == "_" && len(n.Lhs) == 1 && len(n.Rhs) == 1 {
			e = n.Rhs[0]
		}
	}
	call, _ := e.(*ast.CallExpr)
	return call
}

// copied reports whether a write at one of the fields of self stays in the
// copy that the method has: no slice, map or pointer lies on the way.
func copied(info *types.Info, at ast.Expr, stack []ast.Node, self types.Object) bool {
	for e := at; ; {
		sel, ok := e.(*ast.SelectorExpr)
		if !ok {
			name, _ := e.(*ast.Ident)
			if name == nil || self == nil || info.Uses[name] != self {
				return false
			}
			break
		}
		e = ast.Unparen(sel.X)
	}
	expr := at
	for _, parent := range slices.Backward(stack) {
		shared := func() bool {
			switch info.TypeOf(expr).Underlying().(type) {
			case *types.Slice, *types.Map, *types.Pointer:
				return true
			}
			return false
		}
		switch p := parent.(type) {
		case *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr, *ast.CallExpr:
			if shared() {
				return false
			}
			expr = p.(ast.Expr)
		case *ast.ParenExpr:
			expr = p
		default:
			return true
		}
	}
	return true
}

// selected lists the fields a selection passes through, embedded ones included.
func selected(s *types.Selection) []*types.Var {
	var out []*types.Var
	if s.Kind() == types.MethodExpr {
		return nil
	}
	t, index := s.Recv(), s.Index()
	if s.Kind() == types.MethodVal {
		index = index[:len(index)-1]
	}
	for _, i := range index {
		if p, ok := t.Underlying().(*types.Pointer); ok {
			t = p.Elem()
		}
		st, ok := t.Underlying().(*types.Struct)
		if !ok {
			break
		}
		out = append(out, st.Field(i))
		t = st.Field(i).Type()
	}
	return out
}

// changes reports whether a promoted method gets a pointer into the value that
// holds it. A field that is itself a pointer names something outside the value.
func changes(s *types.Selection) bool {
	if _, pointer := s.Obj().(*types.Func).Signature().Recv().Type().(*types.Pointer); !pointer {
		return false
	}
	path := selected(s)
	if len(path) == 0 {
		return false
	}
	_, held := path[len(path)-1].Type().Underlying().(*types.Pointer)
	return !held
}

// featureMethod reports a method declared in the package of a feature.
func featureMethod(s *types.Selection) bool {
	pkg := s.Obj().Pkg()
	return pkg != nil && strings.HasPrefix(pkg.Path(), "xggit/internal/feature/")
}

// writes reports whether at is written where it stands. With ownersCode, a
// change made by a method of a feature is left out.
func writes(info *types.Info, at ast.Expr, stack []ast.Node, ownersCode bool) bool {
	expr := at
	for _, parent := range slices.Backward(stack) {
		switch p := parent.(type) {
		case *ast.SelectorExpr:
			if p.Sel == expr {
				expr = p
				continue
			}
			if s := info.Selections[p]; s != nil && s.Kind() == types.MethodVal {
				recv := s.Obj().(*types.Func).Signature().Recv().Type()
				_, pointer := recv.(*types.Pointer)
				_, held := info.TypeOf(expr).(*types.Pointer)
				return pointer && !held && !(ownersCode && featureMethod(s))
			}
			expr = p
		case *ast.IndexExpr:
			if p.X != expr {
				return false
			}
			expr = p
		case *ast.ParenExpr:
			expr = p
		case *ast.StarExpr:
			expr = p
		case *ast.UnaryExpr:
			return p.Op == token.AND
		case *ast.IncDecStmt:
			return true
		case *ast.AssignStmt:
			return slices.Contains(p.Lhs, expr)
		case *ast.KeyValueExpr:
			return p.Key == expr
		case *ast.CallExpr:
			name, _ := ast.Unparen(p.Fun).(*ast.Ident)
			builtin, _ := info.Uses[name].(*types.Builtin)
			return builtin != nil && slices.Contains([]string{"clear", "copy", "delete"}, builtin.Name()) && p.Args[0] == expr
		case *ast.RangeStmt:
			return p.Tok == token.ASSIGN && (p.Key == expr || p.Value == expr)
		default:
			return false
		}
	}
	return false
}

// CheckStates finds a feature's State with a field that the application could
// write past the feature's methods, also through a struct that it embeds.
func CheckStates(host *appsource.Package) []string {
	var issues []string
	for _, p := range host.Host.Imports() {
		if !strings.HasPrefix(p.Path(), "xggit/internal/feature/") {
			continue
		}
		o, ok := p.Scope().Lookup("State").(*types.TypeName)
		if !ok {
			continue
		}
		var visit func(types.Type, string)
		visit = func(t types.Type, at string) {
			if ptr, ok := t.Underlying().(*types.Pointer); ok {
				t = ptr.Elem()
			}
			s, ok := t.Underlying().(*types.Struct)
			if !ok {
				return
			}
			for v := range s.Fields() {
				if v.Exported() {
					issues = append(issues, at+"."+v.Name()+" can be written outside the feature")
				}
				if v.Embedded() {
					visit(v.Type(), at)
				}
			}
		}
		visit(o.Type(), p.Name()+".State")
	}
	slices.Sort(issues)
	return issues
}

// CheckServices counts the methods a feature actually requires from its host,
// including methods supplied by embedded interfaces.
func CheckServices(host *appsource.Package) []string {
	const limit = 12
	var issues []string
	for _, p := range host.Host.Imports() {
		if !strings.HasPrefix(p.Path(), "xggit/internal/feature/") {
			continue
		}
		for _, name := range p.Scope().Names() {
			obj, ok := p.Scope().Lookup(name).(*types.TypeName)
			if !ok || !obj.Exported() {
				continue
			}
			if iface, ok := obj.Type().Underlying().(*types.Interface); ok && iface.Complete().NumMethods() > limit {
				issues = append(issues, fmt.Sprintf("%s.%s exposes %d methods (limit %d including embedded interfaces)", p.Name(), name, iface.NumMethods(), limit))
			}
		}
	}
	slices.Sort(issues)
	return issues
}

// CheckRole requires the explanation on each host file to match its entry in
// files.txt. Read only the header so a string or a later comment cannot stand
// in for the file's role. Build directives may precede the package clause.
func CheckRole(f File, source []byte) error {
	header, err := parser.ParseFile(token.NewFileSet(), f.Name, source, parser.ImportsOnly|parser.ParseComments)
	if err != nil {
		return err
	}
	role := map[string]string{"mount": "Native mount", "coordination": "Cross-feature coordination", "registry": "Registration"}[f.Kind]
	prefix := "// " + role + ". "
	for _, group := range header.Comments {
		if group.Pos() <= header.Name.End() {
			continue
		}
		if len(header.Decls) > 0 && group.Pos() >= header.Decls[0].Pos() {
			break
		}
		if text, ok := strings.CutPrefix(group.List[0].Text, prefix); ok && role != "" && strings.TrimSpace(text) != "" {
			return nil
		}
	}
	return fmt.Errorf("%s must describe its role after the package clause (%s)", f.Name, role)
}
