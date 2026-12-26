package commandaudit

import (
	"go/ast"
	"go/types"
	"maps"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

// The two sides of each wire adapter must agree on the fields they own.
// All fields in a record have exactly one owner. A declared feature part
// also has to use the fields named by the feature's own saved form.
type wireOwnership struct {
	pkg       *appsource.Package
	functions map[*types.Func]*ast.FuncDecl
	records   map[*types.Named]map[string]string
}

func newWireOwnership(pkg *appsource.Package) *wireOwnership {
	a := &wireOwnership{pkg: pkg, functions: map[*types.Func]*ast.FuncDecl{}, records: map[*types.Named]map[string]string{}}
	for _, file := range pkg.Files {
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil {
				a.functions[pkg.Info.Defs[fn.Name].(*types.Func)] = fn
			}
		}
	}
	return a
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
	param := fn.Signature().Params().At(index)
	found := map[string]bool{}
	ast.Inspect(a.functions[fn].Body, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			id, ok := ast.Unparen(sel.X).(*ast.Ident)
			if ok && a.pkg.Info.Uses[id] == param && a.pkg.Info.Selections[sel] != nil && a.pkg.Info.Selections[sel].Kind() == types.FieldVal {
				found[sel.Sel.Name] = true
			}
		}
		return true
	})
	return slices.Sorted(maps.Keys(found))
}

func (a *wireOwnership) check(r *Report, call *ast.CallExpr, part bool) {
	encode := checkpointCallee(a.pkg, call.Args[len(call.Args)-2])
	decode := checkpointCallee(a.pkg, call.Args[len(call.Args)-1])
	if encode == nil && decode == nil {
		return
	}
	valid := func(fn *types.Func) bool {
		return fn != nil && a.functions[fn] != nil && fn.Signature().Params().Len() == 2
	}
	if !valid(encode) || !valid(decode) {
		r.Violations = append(r.Violations, "workspace codec pair missing")
		return
	}
	record := recordStruct(encode.Signature().Params().At(1).Type())
	if record == nil || recordStruct(decode.Signature().Params().At(0).Type()) != record {
		r.Violations = append(r.Violations, "workspace codec records do not match: "+encode.Name())
		return
	}
	fields := a.fields(encode, 1)
	if len(fields) == 0 || !slices.Equal(fields, a.fields(encode, 0)) || !slices.Equal(fields, a.fields(decode, 0)) || !slices.Equal(fields, a.fields(decode, 1)) {
		r.Violations = append(r.Violations, "workspace codec fields do not match: "+encode.Name()+" "+decode.Name())
	}
	owners := a.records[record]
	if owners == nil {
		owners = map[string]string{}
		a.records[record] = owners
	}
	for _, field := range fields {
		if old := owners[field]; old != "" {
			r.Violations = append(r.Violations, "workspace codec duplicate owner: "+typeName(record)+"."+field+" "+old+" "+encode.Name())
		}
		owners[field] = encode.Name()
	}
	if !part {
		return
	}
	var form *types.Named
	switch target := call.Fun.(type) {
	case *ast.IndexExpr:
		form = recordStruct(a.pkg.Info.TypeOf(target.Index))
	case *ast.IndexListExpr:
		form = recordStruct(a.pkg.Info.TypeOf(target.Indices[0]))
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
