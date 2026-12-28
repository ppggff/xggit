package commandaudit

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"reflect"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

func pageComponent(path string) bool {
	base := strings.TrimPrefix(path, "xggit/internal/")
	if base == path {
		return false
	}
	for _, part := range []string{"ui", "view", "command"} {
		if strings.HasSuffix(base, part) {
			// These panels own application-level configuration and navigation.
			// Their dedicated contracts validate catalog targets and action keys.
			switch strings.TrimSuffix(base, part) {
			case "activity", "command", "connection", "keyboard", "log", "management", "operations", "settings", "shell", "theme", "updates":
				return false
			}
			return true
		}
	}
	return false
}

func routeField(name string) bool {
	switch strings.ToLower(name) {
	case "page", "pageid", "repository", "repositoryid", "sourceid":
		return true
	}
	return false
}

// A projected model may describe many pages. Check only the value types that
// travel back from page controls, including nested action lists and aliases.
func eventRoute(t types.Type, seen map[types.Type]bool) string {
	t = types.Unalias(t)
	if seen[t] {
		return ""
	}
	seen[t] = true
	switch n := t.(type) {
	case *types.Named:
		if n.Obj().Pkg() == nil || !strings.HasPrefix(n.Obj().Pkg().Path(), "xggit/internal/") {
			return ""
		}
		return eventRoute(n.Underlying(), seen)
	case *types.Pointer:
		return eventRoute(n.Elem(), seen)
	case *types.Slice:
		return eventRoute(n.Elem(), seen)
	case *types.Array:
		return eventRoute(n.Elem(), seen)
	case *types.Map:
		return eventRoute(n.Elem(), seen)
	case *types.Struct:
		for f := range n.Fields() {
			if routeField(f.Name()) {
				return f.Name()
			}
			if path := eventRoute(f.Type(), seen); path != "" {
				return f.Name() + "." + path
			}
		}
	}
	return ""
}

// An event may carry an object, row, or path. The command's repository and
// page come from the host frame, also when the host uses a local alias.
func boundRoute(info *types.Info, expr ast.Expr, field string, defs localTargetValues, visiting map[types.Object]bool) bool {
	expr = ast.Unparen(expr)
	if v := info.Types[expr].Value; v != nil && v.Kind() == constant.String && constant.StringVal(v) == "" {
		return true
	}
	switch n := expr.(type) {
	case *ast.SelectorExpr:
		sel := info.Selections[n]
		if sel == nil || sel.Kind() != types.FieldVal {
			return false
		}
		if obj := sel.Obj(); obj.Pkg() != nil && obj.Pkg().Path() == "xggit/internal/markdownview" && obj.Name() == field {
			return true
		}
		key := rosterField(info, n)
		// The file tree's host port copies the owner captured in the projected
		// frame. A free-standing command or event owner has no such authority.
		if owner, ok := n.X.(*ast.SelectorExpr); ok && rosterField(info, owner) == "cmdkernel.Guard.Owner" {
			if guard, ok := owner.X.(*ast.SelectorExpr); ok && rosterField(info, guard) == "fileTreeFrame.guard" {
				return field == "Page" && key == "cmdkernel.Owner.PageID" ||
					field == "Repository" && key == "cmdkernel.Owner.RepoIdentity"
			}
		}
		if field == "Arguments" {
			return key == "UICommandRequest.Arguments"
		}
		if field == "Page" {
			return false
		}
		return key == "historyFrame.ownerKey" || key == "collaborationMount.repository"
	case *ast.CallExpr:
		fn := resolvedTargetFunc(info, n.Fun)
		if field == "Page" {
			method, ok := ast.Unparen(n.Fun).(*ast.SelectorExpr)
			if !ok || len(n.Args) != 0 || fn == nil || fn.Pkg() == nil || fn.Name() != "ID" || fn.Pkg().Path() != "xggit/internal/feature/pages" || fn.Signature().Recv() == nil || typeName(fn.Signature().Recv().Type()) != "xggit/internal/feature/pages.State" {
				return false
			}
			selection := info.Selections[method]
			if selection == nil || selection.Kind() != types.MethodVal {
				return false
			}
			recv := types.Unalias(selection.Recv())
			if p, ok := recv.(*types.Pointer); ok {
				recv = types.Unalias(p.Elem())
			}
			return typeName(recv) == "xggit/internal/app.page"
		}
		if field == "Arguments" {
			if fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == executionPackage && rosterFunction(fn) == "EncodeArgs" {
				return true
			}
			// A literal marshaled payload is also checked field by field. A
			// dynamic key could carry a page ID supplied by the widget.
			sel, ok := n.Fun.(*ast.SelectorExpr)
			if !ok || len(n.Args) != 1 {
				return false
			}
			marshal, _ := info.Uses[sel.Sel].(*types.Func)
			if marshal == nil || marshal.Pkg().Path() != "encoding/json" || marshal.Name() != "Marshal" {
				return false
			}
			if boundArguments(info.TypeOf(n.Args[0])) {
				return true
			}
			lit, ok := ast.Unparen(n.Args[0]).(*ast.CompositeLit)
			if !ok {
				return false
			}
			if commandRouteType(info.TypeOf(lit)) {
				return true
			}
			if _, ok := info.TypeOf(lit).Underlying().(*types.Map); !ok {
				return false
			}
			for _, el := range lit.Elts {
				kv, ok := el.(*ast.KeyValueExpr)
				if !ok || info.Types[kv.Key].Value == nil {
					return false
				}
			}
			return true
		}
		if fn == nil || fn.Pkg() == nil {
			return false
		}
		return field == "Repository" && (appsource.Owns(fn.Pkg().Path()) && (rosterFunction(fn) == "App.repositoryCommandKey" || rosterFunction(fn) == "App.collaborationSpace") || fn.Pkg().Path() == "xggit/internal/gitread" && fn.Name() == "Identity")
	case *ast.Ident:
		obj := info.ObjectOf(n)
		if visiting[obj] || len(defs[obj]) == 0 {
			return false
		}
		visiting[obj] = true
		defer delete(visiting, obj)
		for _, e := range defs[obj] {
			if !boundRoute(info, e, field, defs, visiting) {
				return false
			}
		}
		return true
	}
	return false
}

// boundArguments reports a type of a feature that can hold neither a page nor a
// repository, whatever an event has put into it.
func boundArguments(t types.Type) bool {
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Pkg() == nil || !strings.HasPrefix(named.Obj().Pkg().Path(), "xggit/internal/feature/") {
		return false
	}
	shape, ok := named.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	// A type that writes itself can write its fields under other names.
	methods := types.NewMethodSet(types.NewPointer(named))
	for i := range methods.Len() {
		if strings.HasPrefix(methods.At(i).Obj().Name(), "Marshal") {
			return false
		}
	}
	for i := range shape.NumFields() {
		name, _, _ := strings.Cut(reflect.StructTag(shape.Tag(i)).Get("json"), ",")
		field := shape.Field(i).Type()
		if p, ok := field.(*types.Pointer); ok {
			field = p.Elem()
		}
		if _, plain := field.(*types.Basic); !plain || name == "" || routeField(name) || routeField(shape.Field(i).Name()) {
			return false
		}
	}
	return true
}

// A request can supply ownership fields even if it is named by a feature
// or embedded by a second request. Follow actual types, including aliases.
func commandRouteType(t types.Type) bool {
	return routeType(t, nil)
}
func routeType(t types.Type, ancestors []types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if ptr, ok := t.(*types.Pointer); ok {
		t = types.Unalias(ptr.Elem())
	}
	if named, ok := t.(*types.Named); ok && named.Obj().Pkg() != nil {
		pkg, name := named.Obj().Pkg().Path(), named.Obj().Name()
		if pkg == executionPackage && (name == "Address" || name == "Empty" || name == "Payload" || name == "Scoped") {
			return true
		}
		if pkg == "xggit/internal/collaboration" && name == "Request" {
			return true
		}
	}
	if contract, ok := t.Underlying().(*types.Interface); ok {
		for method := range contract.Methods() {
			if method.Pkg() != nil && method.Pkg().Path() == executionPackage && method.Name() == "commandPayload" {
				return true
			}
		}
		return false
	}
	shape, ok := t.Underlying().(*types.Struct)
	if !ok || slices.Contains(ancestors, t) {
		return false
	}
	for f := range shape.Fields() {
		if f.Embedded() && routeType(f.Type(), append(ancestors, t)) {
			return true
		}
	}
	return false
}

// Hidden aliases and custom encoders must not smuggle event-provided page
// identities past the selector and composite-literal checks below.
func checkPayloadDeclaration(pkg *targetPackage, r *Report, decl ast.Decl) {
	// A local declaration, alias or anonymous type can put the same names
	// on the wire as a package-level request.
	ast.PreorderStack(decl, nil, func(spec ast.Node, stack []ast.Node) bool {
		var t types.Type
		switch node := spec.(type) {
		case *ast.TypeSpec:
			if obj := pkg.Info.Defs[node.Name]; obj != nil {
				t = types.Unalias(obj.Type())
			}
		case *ast.StructType:
			if len(stack) > 0 {
				if _, named := stack[len(stack)-1].(*ast.TypeSpec); named {
					return true
				}
			}
			t = pkg.Info.TypeOf(node)
		default:
			return true
		}
		if t == nil {
			return true
		}
		shape, ok := t.Underlying().(*types.Struct)
		if !ok || !commandRouteType(t) {
			return true
		}
		methods := types.NewMethodSet(types.NewPointer(t))
		for i := range methods.Len() {
			if strings.HasPrefix(methods.At(i).Obj().Name(), "Marshal") {
				pkg.diagnose(r, spec, "command payload overrides its encoding")
			}
		}
		for i := range shape.NumFields() {
			f := shape.Field(i)
			name, _, _ := strings.Cut(reflect.StructTag(shape.Tag(i)).Get("json"), ",")
			if name == "-" {
				continue
			}
			if name == "" {
				name = f.Name()
			}
			if routeField(name) && !(strings.EqualFold(name, "page") && f.Name() == "Page" || strings.EqualFold(name, "repository") && f.Name() == "Repository") {
				pkg.diagnose(r, spec, "command payload aliases an owner field: "+name)
			}
			_, dynamic := f.Type().Underlying().(*types.Interface)
			if f.Embedded() && (dynamic || !commandRouteType(f.Type())) {
				pkg.diagnose(r, spec, "command payload embeds an unchecked type")
			}
		}
		return true
	})
}

func checkEventRoutes(info *types.Info, n ast.Node, defs localTargetValues, issue func(ast.Node, string)) {
	check := func(field string, e ast.Expr) {
		if (field == "Page" || field == "Repository" || field == "Arguments") && !boundRoute(info, e, field, defs, map[types.Object]bool{}) {
			issue(e, "event supplies command "+field)
		}
	}
	switch n := n.(type) {
	case *ast.UnaryExpr:
		if n.Op != token.AND {
			return
		}
		field, ok := ast.Unparen(n.X).(*ast.SelectorExpr)
		if !ok {
			return
		}
		sel := info.Selections[field]
		if sel != nil && (commandRouteType(sel.Recv()) || receiverName(sel.Recv()) == "UICommandRequest") {
			switch name := field.Sel.Name; name {
			case "Page", "Repository", "Arguments":
				issue(n, "event takes address of command "+name)
			}
		}
	case *ast.CallExpr:
		fn := resolvedTargetFunc(info, n.Fun)
		if fn == nil || fn.Pkg() == nil {
			return
		}
		switch {
		case appsource.Owns(fn.Pkg().Path()) && rosterFunction(fn) == "App.invokeRawCommand":
			check("Arguments", n.Args[len(n.Args)-1])
		case discussionDraft(fn) && len(n.Args) == 4:
			check("Repository", n.Args[1])
			check("Page", n.Args[2])
		}
	case *ast.CompositeLit:
		if commandRouteType(info.TypeOf(n)) || rosterTypeName(info.TypeOf(n)) == "UICommandRequest" {
			for i, el := range n.Elts {
				if kv, ok := el.(*ast.KeyValueExpr); ok {
					check(kv.Key.(*ast.Ident).Name, kv.Value)
				} else {
					check(info.TypeOf(n).Underlying().(*types.Struct).Field(i).Name(), el)
				}
			}
		}
		if _, ok := info.TypeOf(n).Underlying().(*types.Map); ok {
			for _, el := range n.Elts {
				if kv, ok := el.(*ast.KeyValueExpr); ok {
					checkMapRoute(info, kv.Key, kv.Value, check)
				}
			}
		}
	case *ast.AssignStmt:
		for i, lhs := range n.Lhs {
			// A tuple or comma-ok assignment has one expression for every
			// destination. An opaque return cannot establish a host-owned route.
			value := n.Rhs[0]
			if len(n.Rhs) == len(n.Lhs) {
				value = n.Rhs[i]
			}
			switch dst := ast.Unparen(lhs).(type) {
			case *ast.SelectorExpr:
				if sel := info.Selections[dst]; sel != nil && (commandRouteType(sel.Recv()) || receiverName(sel.Recv()) == "UICommandRequest") {
					check(dst.Sel.Name, value)
				}
			case *ast.IndexExpr:
				checkMapRoute(info, dst.Index, value, check)
			}
		}
	}
}

func checkMapRoute(info *types.Info, key, value ast.Expr, check func(string, ast.Expr)) {
	if v := info.Types[key].Value; v != nil && v.Kind() == constant.String {
		switch constant.StringVal(v) {
		case "page":
			check("Page", value)
		case "repository":
			check("Repository", value)
		}
	}
}
