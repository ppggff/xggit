package commandaudit

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

// The two sides of each wire adapter must agree on the fields they own.
// All fields in a record have exactly one owner. A declared feature part
// also has to use the fields named by the feature's own saved form.
type wireOwnership struct {
	pkg       *appsource.Package
	functions map[string]wireFunction
	records   map[*types.Named]map[string]string
}
type wireFunction struct {
	pkg  *appsource.Package
	decl *ast.FuncDecl
	fn   *types.Func
}

func newWireOwnership(pkg *appsource.Package, owned ...*appsource.Package) *wireOwnership {
	a := &wireOwnership{pkg: pkg, functions: map[string]wireFunction{}, records: map[*types.Named]map[string]string{}}
	a.index(pkg)
	for _, owner := range owned {
		if strings.HasPrefix(owner.Path, featurePackage+"/") {
			a.index(owner)
		}
	}
	return a
}
func (a *wireOwnership) index(pkg *appsource.Package) {
	for _, file := range pkg.Files {
		if pkg != a.pkg && filepath.Base(pkg.FileSet.PositionFor(file.Pos(), false).Filename) != "checkpoint.go" {
			continue
		}
		for _, decl := range file.Decls {
			if f, ok := decl.(*ast.FuncDecl); ok && f.Recv == nil {
				fn, _ := pkg.Info.Defs[f.Name].(*types.Func)
				if fn != nil {
					a.functions[pkg.Path+"."+fn.Name()] = wireFunction{pkg, f, fn}
				}
			}
		}
	}
}
func (a *wireOwnership) source(fn *types.Func) wireFunction {
	if fn == nil || fn.Pkg() == nil || fn.Signature().Recv() != nil {
		return wireFunction{}
	}
	return a.functions[fn.Pkg().Path()+"."+fn.Name()]
}

func recordStruct(t types.Type) *types.Named {
	if t == nil {
		return nil
	}
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	named, _ := types.Unalias(t).(*types.Named)
	if named == nil {
		return nil
	}
	if _, ok := named.Underlying().(*types.Struct); !ok {
		return nil
	}
	return named
}
func recordFields(t *types.Named) []string {
	var fields []string
	for f := range t.Underlying().(*types.Struct).Fields() {
		if f.Exported() {
			fields = append(fields, f.Name())
		}
	}
	slices.Sort(fields)
	return fields
}
func (a *wireOwnership) fields(fn *types.Func, index int) []string {
	source := a.source(fn)
	params := source.fn.Signature().Params()
	var param *types.Var
	if index == params.Len() {
		param = source.fn.Signature().Results().At(0)
	} else {
		param = params.At(index)
	}
	found := map[string]bool{}
	ast.Inspect(source.decl.Body, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			id, ok := ast.Unparen(sel.X).(*ast.Ident)
			if ok && source.pkg.Info.Uses[id] == param && source.pkg.Info.Selections[sel] != nil && source.pkg.Info.Selections[sel].Kind() == types.FieldVal {
				if source.pkg == a.pkg && sel.Sel.Name == "streaming" && typeName(recordStruct(param.Type())) == appsource.Path+".workspaceRecord" {
					return true
				}
				found[sel.Sel.Name] = true
			}
		}
		return true
	})
	return slices.Sorted(maps.Keys(found))
}

func (a *wireOwnership) check(r *Report, call *ast.CallExpr, part bool, field string, projected bool) {
	encode := checkpointCallee(a.pkg, call.Args[len(call.Args)-2])
	decode := checkpointCallee(a.pkg, call.Args[len(call.Args)-1])
	if encode == nil && decode == nil {
		return
	}
	valid := func(fn *types.Func) bool {
		return fn != nil && a.source(fn).fn != nil && fn.Signature().Params().Len() == 2
	}
	validDecode := valid(decode)
	if projected {
		validDecode = decode != nil && a.source(decode).fn != nil && decode.Signature().Params().Len() == 1 && decode.Signature().Results().Len() == 1
	}
	if !valid(encode) || !validDecode {
		r.Violations = append(r.Violations, "workspace codec pair missing")
		return
	}
	record := recordStruct(encode.Signature().Params().At(1).Type())
	if record == nil || recordStruct(decode.Signature().Params().At(0).Type()) != record {
		r.Violations = append(r.Violations, "workspace codec records do not match: "+encode.Name())
		return
	}
	fields := a.fields(encode, 1)
	// A named member passes its entire value (which may be a slice).
	// An embedded part instead accesses each of its individual saved fields.
	whole := field != "" && slices.Equal(fields, []string{field}) && a.whole(encode, 0) && a.whole(decode, 1) && len(a.fields(encode, 0)) == 0 && len(a.fields(decode, 1)) == 0
	if len(fields) == 0 || !slices.Equal(fields, a.fields(decode, 0)) || !whole && (!slices.Equal(fields, a.fields(encode, 0)) || !slices.Equal(fields, a.fields(decode, 1))) {
		r.Violations = append(r.Violations, "workspace codec fields do not match: "+encode.Name()+" "+decode.Name())
	}
	a.record(r, record, fields, encode.Name())
	if !part && !projected {
		return
	}
	var form *types.Named
	switch target := call.Fun.(type) {
	case *ast.IndexExpr:
		form = recordStruct(a.pkg.Info.TypeOf(target.Index))
	case *ast.IndexListExpr:
		form = recordStruct(a.pkg.Info.TypeOf(target.Indices[0]))
	}
	if (field != "" || projected) && form != nil && form.Obj().Pkg().Path() != encode.Pkg().Path() {
		r.Violations = append(r.Violations, "workspace codec must belong to its saved feature: "+encode.Name())
	}
	if form == nil {
		r.Violations = append(r.Violations, "workspace saved type missing: "+encode.Name())
		return
	}
	// A nested form owns the one named record and all its fields.
	if len(fields) == 1 {
		field, _, _ := types.LookupFieldOrMethod(record, false, nil, fields[0])
		if field != nil {
			if nested := recordStruct(field.Type()); nested != nil && nested.Obj().Pkg() == record.Obj().Pkg() && !slices.Equal(recordFields(form), fields) {
				fields = recordFields(nested)
			}
		}
	}
	if !slices.Equal(recordFields(form), fields) {
		r.Violations = append(r.Violations, "workspace saved fields disagree with "+encode.Name()+": "+typeName(form)+" ["+strings.Join(fields, ",")+"]")
	}
}
func (a *wireOwnership) complete(r *Report) {
	for record, owners := range a.records {
		for _, field := range recordFields(record) {
			if owners[field] == "" {
				r.Violations = append(r.Violations, "workspace codec missing field: "+typeName(record)+"."+field)
			}
		}
	}
}

// A member address is a single field of the supplied checkpoint. Selector
// callbacks cannot switch owners, retain the record, or compute a new value.
func (a *wireOwnership) member(expr ast.Expr) string {
	f, ok := expr.(*ast.FuncLit)
	if !ok || len(f.Body.List) != 1 || len(f.Type.Params.List) != 1 || len(f.Type.Params.List[0].Names) != 1 {
		return ""
	}
	ret, ok := f.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return ""
	}
	addr, ok := ast.Unparen(ret.Results[0]).(*ast.UnaryExpr)
	if !ok || addr.Op != token.AND {
		return ""
	}
	sel, ok := ast.Unparen(addr.X).(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	id, ok := ast.Unparen(sel.X).(*ast.Ident)
	field := a.pkg.Info.Selections[sel]
	if !ok || a.pkg.Info.Uses[id] != a.pkg.Info.Defs[f.Type.Params.List[0].Names[0]] || !a.direct(field) {
		return ""
	}
	return sel.Sel.Name
}

func (a *wireOwnership) whole(fn *types.Func, index int) bool {
	source := a.source(fn)
	param := source.fn.Signature().Params().At(index)
	found := false
	ast.Inspect(source.decl.Body, func(n ast.Node) bool {
		if star, ok := n.(*ast.StarExpr); ok {
			if id, ok := ast.Unparen(star.X).(*ast.Ident); ok && source.pkg.Info.Uses[id] == param {
				found = true
			}
		}
		return true
	})
	return found
}

// Projections are also shared with live capture and installation. Only a
// literal copy in one direction and the inverse assignments in the other
// are legal. Even a type-correct swap would corrupt a pre-existing record.
func (a *wireOwnership) projection(read, write ast.Expr) bool {
	get, put := a.source(checkpointCallee(a.pkg, read)), a.source(checkpointCallee(a.pkg, write))
	for _, f := range []wireFunction{get, put} {
		if f.pkg != a.pkg || f.decl.Body == nil || !strings.HasSuffix(a.pkg.FileSet.PositionFor(f.decl.Pos(), false).Filename, "_checkpoint.go") {
			return false
		}
	}
	from, to := get.fn.Signature(), put.fn.Signature()
	if from.Params().Len() != 1 || from.Results().Len() != 1 || to.Params().Len() != 2 || to.Results().Len() != 0 || len(get.decl.Body.List) != 1 {
		return false
	}
	form := recordStruct(from.Results().At(0).Type())
	if form == nil || !types.Identical(from.Params().At(0).Type(), to.Params().At(0).Type()) || !types.Identical(from.Results().At(0).Type(), to.Params().At(1).Type()) {
		return false
	}
	ret, ok := get.decl.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return false
	}
	value, ok := ast.Unparen(ret.Results[0]).(*ast.CompositeLit)
	if !ok {
		return false
	}
	name := func(expr ast.Expr, param *types.Var) string {
		sel, ok := ast.Unparen(expr).(*ast.SelectorExpr)
		if !ok {
			return ""
		}
		id, ok := ast.Unparen(sel.X).(*ast.Ident)
		f := a.pkg.Info.Selections[sel]
		if !ok || a.pkg.Info.Uses[id] != param || !a.direct(f) {
			return ""
		}
		return sel.Sel.Name
	}
	keys := map[string]bool{}
	for _, elt := range value.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			return false
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok || name(kv.Value, from.Params().At(0)) != key.Name {
			return false
		}
		keys[key.Name] = true
	}
	if !slices.Equal(recordFields(form), slices.Sorted(maps.Keys(keys))) {
		return false
	}
	for _, stmt := range put.decl.Body.List {
		assign, ok := stmt.(*ast.AssignStmt)
		if !ok || assign.Tok != token.ASSIGN || len(assign.Lhs) != len(assign.Rhs) {
			return false
		}
		for i, expr := range assign.Lhs {
			key := name(expr, to.Params().At(0))
			if !keys[key] || name(assign.Rhs[i], to.Params().At(1)) != key {
				return false
			}
			delete(keys, key)
		}
	}
	return len(keys) == 0
}

// The streaming wrapper promotes only the original workspace state.
// Do not let other embedded members replace an explicitly selected field.
func (a *wireOwnership) direct(field *types.Selection) bool {
	if field == nil || field.Kind() != types.FieldVal {
		return false
	}
	index := field.Index()
	if len(index) == 1 {
		return true
	}
	t := recordStruct(field.Recv())
	if len(index) != 2 || t == nil || t.Obj().Pkg() != a.pkg.Host || t.Obj().Name() != "workspaceRecord" {
		return false
	}
	parent := t.Underlying().(*types.Struct).Field(index[0])
	inner := recordStruct(parent.Type())
	return parent.Embedded() && inner != nil && inner.Obj().Pkg() == a.pkg.Host && inner.Obj().Name() == "workspaceState"
}

func (a *wireOwnership) record(r *Report, record *types.Named, fields []string, name string) {
	owners := a.records[record]
	if owners == nil {
		owners = map[string]string{}
		a.records[record] = owners
	}
	for _, field := range fields {
		if old := owners[field]; old != "" {
			r.Violations = append(r.Violations, "workspace codec duplicate owner: "+typeName(record)+"."+field+" "+old+" "+name)
		}
		owners[field] = name
	}
}

func (a *wireOwnership) child(r *Report, call *ast.CallExpr) bool {
	saved, wire := a.member(call.Args[5]), a.member(call.Args[6])
	if saved != "Panels" || wire != saved || nodePublicationText(call.Args[7]) != "tables.panels" {
		return false
	}
	fn, ok := a.pkg.Info.TypeOf(call.Args[6]).(*types.Signature)
	if !ok || fn.Params().Len() != 1 {
		return false
	}
	record := recordStruct(fn.Params().At(0).Type())
	if record == nil {
		return false
	}
	a.record(r, record, []string{wire}, "panels")
	return true
}
