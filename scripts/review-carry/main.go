// review-carry keeps the command review of functions that a package move only
// renamed. It type-checks the sources before and after the move and accepts a
// function when both have the same syntax and each name in it stands for the
// same declaration under the recorded renames; anything else needs a review.
//
//	./scripts/go.sh run ./scripts/review-carry -move names.json [-base HEAD] [-write]
package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"xggit/internal/appsource"
	"xggit/internal/commandaudit"
)

// Move records declarations that left From for To, which may be the same package
// when they were only renamed. Names maps each new name to its old one; fields and
// methods are written Type.member with the new type name, which is listed as
// well unless the type stayed.
type Move struct {
	From  string            `json:"from"`
	To    string            `json:"to"`
	Names map[string]string `json:"names"`
}

func main() {
	root := flag.String("root", ".", "repository root")
	list := flag.String("move", "", "comma separated move records")
	base := flag.String("base", "HEAD", "commit before the move")
	write := flag.Bool("write", false, "update reviews.json")
	flag.Parse()
	var moves []Move
	for name := range strings.SplitSeq(*list, ",") {
		b, err := os.ReadFile(name)
		if err != nil {
			fail(err)
		}
		var m Move
		if err := json.Unmarshal(b, &m); err != nil {
			fail(err)
		}
		moves = append(moves, m)
	}
	report, err := commandaudit.Scan(*root)
	if err != nil {
		fail(err)
	}
	file := filepath.Join(*root, "internal/commandaudit/reviews.json")
	policy, err := commandaudit.LoadPolicy(file)
	if err != nil {
		fail(err)
	}
	before, err := checkout(*root, *base)
	if err != nil {
		fail(err)
	}
	carried, open, lost, err := Carry(before, *root, report, policy, moves)
	os.RemoveAll(before)
	if err != nil {
		fail(err)
	}
	for _, key := range open {
		fmt.Println("needs review:", key)
	}
	for _, key := range lost {
		fmt.Println("gone or no longer checked:", key)
	}
	fmt.Printf("%d renamed only, %d need review, %d gone\n", len(carried), len(open), len(lost))
	if *write {
		b, err := os.ReadFile(file)
		if err != nil {
			fail(err)
		}
		text, err := rewrite(string(b), carried)
		if err != nil {
			fail(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			fail(err)
		}
	}
	if len(open) > 0 {
		os.Exit(1)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

// Carried is one review that stays valid under a new key or digest.
type Carried struct{ OldKey, NewKey, OldDigest, NewDigest string }

// Carry sorts every function that needs a review and has no matching one into
// those that only the moves changed and those to review. base holds the sources
// the reviews were made for. A moved or shared declaration that no longer says
// the same is listed with the functions to review. The last result lists
// reviews left without a function: it was deleted, or a rule bound to its old
// place no longer selects it.
func Carry(base, root string, report commandaudit.Report, policy commandaudit.Policy, moves []Move) ([]Carried, []string, []string, error) {
	for _, m := range moves {
		if err := m.check(); err != nil {
			return nil, nil, nil, err
		}
	}
	scanned, pending, paths := map[string]bool{}, map[string]commandaudit.Function{}, []string{}
	for _, f := range report.Functions {
		if !f.NeedsReview() {
			continue
		}
		scanned[f.Key] = true
		if policy.Functions[f.Key].Digest != f.Digest {
			pending[f.Key] = f
			paths = append(paths, packagePath(f.Key))
		}
	}
	for _, m := range moves {
		paths = append(paths, m.From, m.To)
	}
	var carried []Carried
	var open, lost []string
	kept := map[string]bool{}
	was, err := load(base, paths, nil)
	if err != nil {
		return nil, nil, nil, err
	}
	now, err := load(root, paths, moves)
	if err != nil {
		return nil, nil, nil, err
	}
	same := comparison{was: was, now: now, changed: map[string]bool{}}
	open = same.declarations(scanned)
	for key, f := range pending {
		fn := now.functions[key]
		if fn == nil {
			continue
		}
		old := was.byID[fn.id]
		if old == nil || kept[old.key] || policy.Functions[old.key].Digest != old.digest || !same.equal(old.decl, fn.decl) {
			continue
		}
		carried = append(carried, Carried{old.key, key, old.digest, f.Digest})
		kept[old.key] = true
		delete(pending, key)
	}
	slices.SortFunc(carried, func(a, b Carried) int { return strings.Compare(a.NewKey, b.NewKey) })
	for key := range pending {
		open = append(open, key)
	}
	slices.Sort(open)
	for key := range policy.Functions {
		if !scanned[key] && !kept[key] {
			lost = append(lost, key)
		}
	}
	slices.Sort(lost)
	return carried, open, lost, nil
}

func packagePath(key string) string {
	file, _, _ := strings.Cut(key, ":")
	return "xggit/" + path.Dir(file)
}

// owner returns the old name of a type, which a renamed member may not list when
// the type itself stayed.
func (m Move) owner(name string) string {
	if was := m.Names[name]; was != "" || m.From != m.To {
		return was
	}
	return name
}

// check rejects a record in which two new names stand for the same old one.
func (m Move) check() error {
	if m.From == "" || m.To == "" {
		return errors.New("a move needs two packages")
	}
	seen := map[string]string{}
	for now, was := range m.Names {
		owner, _, member := strings.Cut(now, ".")
		if !member {
			owner = ""
		}
		id := owner + "." + was
		if other := seen[id]; other != "" {
			return fmt.Errorf("%s and %s both stand for %s", other, now, was)
		}
		seen[id] = now
	}
	return nil
}

// sources are type-checked packages whose declarations are identified by where
// they stood before the moves: package path, declaring type and name.
type sources struct {
	moves     map[string]Move // by new package path
	infos     []*types.Info
	owners    map[types.Object]string // field -> declaring type
	indexed   map[*types.Package]bool
	functions map[string]*function // by review key
	byID      map[string]*function
	specs     map[string]ast.Spec // by the identity of the first name
}

type function struct {
	key, id, digest string
	decl            *ast.FuncDecl
}

func load(root string, paths []string, moves []Move) (*sources, error) {
	packages, err := appsource.LoadPackages(root, paths)
	if err != nil {
		return nil, err
	}
	s := &sources{map[string]Move{}, nil, map[types.Object]string{}, map[*types.Package]bool{}, map[string]*function{}, map[string]*function{}, map[string]ast.Spec{}}
	for _, m := range moves {
		if _, ok := s.moves[m.To]; ok {
			return nil, fmt.Errorf("two records for %s", m.To)
		}
		s.moves[m.To] = m
	}
	declared := map[string]bool{}
	for _, p := range packages {
		s.infos = append(s.infos, p.Info)
		for _, name := range p.Host.Scope().Names() {
			id := s.id(p.Host.Scope().Lookup(name))
			if declared[id] {
				return nil, fmt.Errorf("%s is declared twice", id)
			}
			declared[id] = true
			for _, field := range s.fields(p.Host.Scope().Lookup(name)) {
				id := s.id(field)
				if declared[id] {
					return nil, fmt.Errorf("%s is declared twice", id)
				}
				declared[id] = true
			}
		}
		for _, file := range p.Files {
			name := p.File(p.FileSet.Position(file.Pos()).Filename)
			for _, decl := range file.Decls {
				switch d := decl.(type) {
				case *ast.FuncDecl:
					f := &function{key: name + ":" + commandaudit.FunctionName(p.FileSet, d), id: s.id(p.Info.Defs[d.Name]), decl: d}
					if f.digest, err = commandaudit.Digest(p.FileSet, d); err != nil {
						return nil, err
					}
					s.functions[f.key] = f
					if s.byID[f.id] != nil {
						return nil, fmt.Errorf("%s is declared twice", f.id)
					}
					if f.id != "" { // init and blank functions have no identity
						s.byID[f.id] = f
					}
				case *ast.GenDecl:
					for _, spec := range d.Specs {
						if id := s.id(p.Info.Defs[specName(spec)]); id != "" {
							s.specs[id] = spec
						}
					}
				}
			}
		}
	}
	return s, nil
}

func specName(spec ast.Spec) *ast.Ident {
	switch s := spec.(type) {
	case *ast.TypeSpec:
		return s.Name
	case *ast.ValueSpec:
		return s.Names[0]
	}
	return nil
}

func (s *sources) object(id *ast.Ident) types.Object {
	for _, info := range s.infos {
		if o := info.Uses[id]; o != nil {
			return o
		}
		if o := info.Defs[id]; o != nil {
			return o
		}
	}
	return nil
}

func (s *sources) typed(e ast.Expr) types.TypeAndValue {
	for _, info := range s.infos {
		if v, ok := info.Types[e]; ok {
			return v
		}
	}
	return types.TypeAndValue{}
}

// embedded is the path of embedded fields that a selection goes through.
func (s *sources) embedded(e *ast.SelectorExpr) []int {
	for _, info := range s.infos {
		if v := info.Selections[e]; v != nil {
			return v.Index()[:len(v.Index())-1]
		}
	}
	return nil
}

// id identifies a package level declaration, or a member of one. Anything else,
// such as a local variable, has none.
func (s *sources) id(o types.Object) string {
	if o == nil {
		return ""
	}
	if o.Pkg() == nil {
		return "." + o.Name() // predeclared
	}
	owner := ""
	switch v := o.(type) {
	case *types.Var:
		if v.IsField() {
			s.index(v.Pkg())
			if owner = s.owners[v.Origin()]; owner == "" {
				return ""
			}
		}
	case *types.Func:
		if recv := v.Signature().Recv(); recv != nil {
			t := recv.Type()
			if p, ok := t.(*types.Pointer); ok {
				t = p.Elem()
			}
			named, ok := t.(*types.Named)
			if !ok {
				return ""
			}
			owner = named.Obj().Name()
		}
	}
	if owner == "" && o.Pkg().Scope().Lookup(o.Name()) != o {
		return ""
	}
	from, name := o.Pkg().Path(), o.Name()
	if v, ok := o.(*types.Var); ok && v.Embedded() {
		// An embedded field is named after its type and follows its renames.
		return from + "." + owner + "." + s.typeName(v.Type())
	}
	if m, ok := s.moves[from]; ok {
		if owner == "" {
			if was := m.Names[name]; was != "" {
				from, name = m.From, was
			}
		} else if was := m.owner(owner); was != "" {
			if member := m.Names[owner+"."+name]; member != "" {
				name = member
			}
			from, owner = m.From, was
		}
	}
	if owner != "" {
		name = owner + "." + name
	}
	return from + "." + name
}

func (s *sources) typeName(t types.Type) string {
	switch t := t.(type) {
	case *types.Pointer:
		return s.typeName(t.Elem())
	case *types.Named:
		return s.id(t.Obj())
	case *types.Alias:
		return s.id(t.Obj())
	}
	return t.String()
}

// fields lists the named fields a struct type declares itself.
func (s *sources) fields(o types.Object) []*types.Var {
	t, ok := o.(*types.TypeName)
	if !ok || t.IsAlias() {
		return nil
	}
	st, ok := t.Type().Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	s.index(t.Pkg())
	return slices.DeleteFunc(slices.Collect(st.Fields()), func(f *types.Var) bool {
		return f.Embedded() || f.Name() == "_" || s.owners[f] != t.Name()
	})
}

func (s *sources) index(pkg *types.Package) {
	if s.indexed[pkg] {
		return
	}
	s.indexed[pkg] = true
	for _, name := range pkg.Scope().Names() {
		if t, ok := pkg.Scope().Lookup(name).(*types.TypeName); ok && !t.IsAlias() {
			if st, ok := t.Type().Underlying().(*types.Struct); ok {
				for f := range st.Fields() {
					if s.owners[f] == "" {
						s.owners[f] = name
					}
				}
			}
		}
	}
}

// comparison decides whether syntax means the same in two versions: the same
// tree, in which each name stands for the same declaration.
type comparison struct {
	was, now *sources
	changed  map[string]bool // moved declarations that differ
}

// declarations compares every type, variable and constant that both versions
// have, and every moved function that the command gate does not check, and
// lists those that differ. A moved one must also be found.
func (c *comparison) declarations(checked map[string]bool) []string {
	moved := map[string]bool{}
	for _, m := range c.now.moves {
		for now, was := range m.Names {
			if owner, _, member := strings.Cut(now, "."); member {
				was = cmp.Or(m.Names[owner], owner) + "." + was
			}
			moved[m.From+"."+was] = true
		}
	}
	differ := map[string]bool{}
	// A changed declaration also changes those that mention it.
	for before := -1; before != len(differ); {
		before = len(differ)
		for id, spec := range c.now.specs {
			old := c.was.specs[id]
			if differ[id] || old == nil && !moved[id] || old != nil && c.equal(old, spec) {
				continue
			}
			differ[id] = true
			if moved[id] {
				c.changed[id] = true
				if v, ok := spec.(*ast.ValueSpec); ok {
					for _, name := range v.Names {
						c.changed[c.now.id(c.now.object(name))] = true
					}
				}
			}
		}
		for id, f := range c.now.byID {
			old := c.was.byID[id]
			// A method goes with its type and is recorded only when renamed.
			if differ[id] || !moved[id] && (f.decl.Recv == nil || !moved[id[:strings.LastIndex(id, ".")]]) || checked[f.key] || old != nil && c.equal(old.decl, f.decl) {
				continue
			}
			differ[id], c.changed[id] = true, true
		}
	}
	var list []string
	for id := range differ {
		list = append(list, "declaration "+id)
	}
	for id, f := range c.now.byID {
		old := c.was.byID[id]
		if old == nil || f.decl.Recv == nil || old.decl.Name.Name == f.decl.Name.Name {
			continue
		}
		if implicitCalls[f.decl.Name.Name] {
			list = append(list, "method now called through interfaces "+id)
		}
		if implicitCalls[old.decl.Name.Name] {
			list = append(list, "method no longer called through interfaces "+id)
		}
	}
	return list
}

// implicitCalls are methods that the standard library looks for by name.
var implicitCalls = map[string]bool{
	"String": true, "GoString": true, "Format": true, "Error": true, "Unwrap": true, "Is": true, "As": true,
	"MarshalJSON": true, "UnmarshalJSON": true, "MarshalText": true, "UnmarshalText": true, "MarshalBinary": true, "UnmarshalBinary": true,
	"IsZero": true, "Read": true, "Write": true, "Close": true, "Flush": true, "WriteTo": true, "ReadFrom": true, "WriteString": true, "LogValue": true,
}

func (c *comparison) equal(was, now ast.Node) bool {
	return c.same(reflect.ValueOf(was), reflect.ValueOf(now))
}

// same compares two syntax trees. Of the positions only their presence counts:
// it marks variadic calls and alias declarations.
func (c *comparison) same(a, b reflect.Value) bool {
	switch a.Kind() {
	case reflect.Interface, reflect.Pointer:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		if a.Kind() == reflect.Interface {
			x, y := a.Interface(), b.Interface()
			if e, ok := x.(ast.Expr); ok {
				f := y.(ast.Expr)
				old, new := c.was.typed(e), c.now.typed(f)
				if !sameValue(old.Value, new.Value) || !c.sameType(old.Type, new.Type) {
					return false
				}
				x, y = c.was.unqualified(e), c.now.unqualified(f)
			}
			a, b = reflect.ValueOf(x), reflect.ValueOf(y)
			return a.Type() == b.Type() && c.same(a, b)
		}
		switch x := a.Interface().(type) {
		case *ast.CommentGroup, *ast.Object:
			return true
		case *ast.Ident:
			return c.sameName(x, b.Interface().(*ast.Ident))
		case *ast.StructType:
			return c.sameFields(x.Fields.List, b.Interface().(*ast.StructType).Fields.List)
		case *ast.SelectorExpr:
			if !slices.Equal(c.was.embedded(x), c.now.embedded(b.Interface().(*ast.SelectorExpr))) {
				return false
			}
		}
		return c.same(a.Elem(), b.Elem())
	case reflect.Struct:
		for i := range a.NumField() {
			if !c.same(a.Field(i), b.Field(i)) {
				return false
			}
		}
		return true
	case reflect.Slice:
		if a.Len() != b.Len() {
			return false
		}
		for i := range a.Len() {
			if !c.same(a.Index(i), b.Index(i)) {
				return false
			}
		}
		return true
	default:
		if x, ok := a.Interface().(token.Pos); ok {
			return x.IsValid() == b.Interface().(token.Pos).IsValid()
		}
		return a.Equal(b)
	}
}

// sameFields compares struct fields. A renamed field must keep its place in
// JSON: one that the move exports opts out, one already exported keeps its key.
func (c *comparison) sameFields(was, now []*ast.Field) bool {
	if len(was) != len(now) {
		return false
	}
	for i, old := range was {
		field := *now[i]
		if !slices.Equal(c.was.jsonKeys(old), c.now.jsonKeys(&field)) {
			return false
		}
		if old.Tag == nil && field.Tag != nil {
			if tag, _ := strconv.Unquote(field.Tag.Value); !onlyJSON.MatchString(tag) {
				return false
			}
			field.Tag = nil
		}
		if !c.same(reflect.ValueOf(old), reflect.ValueOf(&field)) {
			return false
		}
	}
	return true
}

var onlyJSON = regexp.MustCompile(`^json:"[^"]*"$`)

// jsonKeys returns the key of each name in a field declaration, or "" where
// encoding skips it. An embedded struct without a key has its fields encoded.
func (s *sources) jsonKeys(f *ast.Field) []string {
	tag := ""
	if f.Tag != nil {
		text, _ := strconv.Unquote(f.Tag.Value)
		tag = reflect.StructTag(text).Get("json")
	}
	if tag == "-" {
		return make([]string, max(1, len(f.Names)))
	}
	key, options, _ := strings.Cut(tag, ",")
	names := f.Names
	if len(names) == 0 {
		t := types.Unalias(s.typed(f.Type).Type)
		if p, ok := t.(*types.Pointer); ok {
			t = types.Unalias(p.Elem())
		}
		if _, ok := t.Underlying().(*types.Struct); ok {
			return []string{"embedded " + tag}
		}
		if named, ok := t.(*types.Named); ok {
			names = []*ast.Ident{ast.NewIdent(named.Obj().Name())}
		}
	}
	var keys []string
	for _, name := range names {
		if !name.IsExported() {
			keys = append(keys, "")
			continue
		}
		keys = append(keys, cmp.Or(key, name.Name)+","+options)
	}
	return keys
}

// sameType compares types by the declarations they name.
func (c *comparison) sameType(a, b types.Type) bool {
	if a == nil || b == nil {
		return a == b
	}
	a, b = types.Unalias(a), types.Unalias(b)
	if reflect.TypeOf(a) != reflect.TypeOf(b) {
		return false
	}
	switch x := a.(type) {
	case *types.Named:
		y := b.(*types.Named)
		id := c.was.id(x.Obj())
		if id != c.now.id(y.Obj()) || c.changed[id] || id == "" && x.Obj().Name() != y.Obj().Name() || x.TypeArgs().Len() != y.TypeArgs().Len() {
			return false
		}
		for i := range x.TypeArgs().Len() {
			if !c.sameType(x.TypeArgs().At(i), y.TypeArgs().At(i)) {
				return false
			}
		}
		return true
	case *types.Pointer:
		return c.sameType(x.Elem(), b.(*types.Pointer).Elem())
	case *types.Slice:
		return c.sameType(x.Elem(), b.(*types.Slice).Elem())
	case *types.Array:
		y := b.(*types.Array)
		return x.Len() == y.Len() && c.sameType(x.Elem(), y.Elem())
	case *types.Map:
		y := b.(*types.Map)
		return c.sameType(x.Key(), y.Key()) && c.sameType(x.Elem(), y.Elem())
	case *types.Chan:
		y := b.(*types.Chan)
		return x.Dir() == y.Dir() && c.sameType(x.Elem(), y.Elem())
	case *types.Signature:
		y := b.(*types.Signature)
		return x.Variadic() == y.Variadic() && c.sameType(x.Params(), y.Params()) && c.sameType(x.Results(), y.Results())
	case *types.Tuple:
		y := b.(*types.Tuple)
		if x.Len() != y.Len() {
			return false
		}
		for i := range x.Len() {
			if !c.sameType(x.At(i).Type(), y.At(i).Type()) {
				return false
			}
		}
		return true
	case *types.Struct:
		y := b.(*types.Struct)
		if x.NumFields() != y.NumFields() {
			return false
		}
		for i := range x.NumFields() {
			if x.Field(i).Embedded() != y.Field(i).Embedded() || !c.sameType(x.Field(i).Type(), y.Field(i).Type()) {
				return false
			}
		}
		return true
	case *types.Interface:
		y := b.(*types.Interface)
		if x.NumMethods() != y.NumMethods() {
			return false
		}
		for i := range x.NumMethods() {
			if x.Method(i).Name() != y.Method(i).Name() || !c.sameType(x.Method(i).Type(), y.Method(i).Type()) {
				return false
			}
		}
		return true
	case *types.TypeParam:
		return x.Index() == b.(*types.TypeParam).Index()
	default:
		return a.String() == b.String()
	}
}

// unqualified drops the package from a qualified name: a move adds and removes it.
func (s *sources) unqualified(e ast.Expr) ast.Expr {
	if sel, ok := e.(*ast.SelectorExpr); ok {
		if id, ok := sel.X.(*ast.Ident); ok {
			if _, ok := s.object(id).(*types.PkgName); ok {
				return sel.Sel
			}
		}
	}
	return e
}

func (c *comparison) sameName(a, b *ast.Ident) bool {
	x, y := c.was.object(a), c.now.object(b)
	if x == nil || y == nil {
		return x == nil && y == nil && a.Name == b.Name
	}
	if reflect.TypeOf(x) != reflect.TypeOf(y) {
		return false
	}
	if v, ok := x.(*types.Var); ok && v.IsField() != y.(*types.Var).IsField() {
		return false
	}
	id := c.was.id(x)
	if other := c.now.id(y); id != "" || other != "" {
		return id == other && !c.changed[id] && !c.changed[id[:strings.LastIndex(id, ".")]]
	}
	// Equal syntax gives equal scopes, so equal names are the same local
	// variable, or the same member of an unnamed type.
	return a.Name == b.Name
}

func sameValue(a, b constant.Value) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Kind() == b.Kind() && constant.Compare(a, token.EQL, b)
}

// checkout extracts a commit into a new directory.
func checkout(root, commit string) (string, error) {
	dir, err := os.MkdirTemp("", "review-carry-")
	if err != nil {
		return "", err
	}
	archive := filepath.Join(dir, "sources.tar")
	for _, args := range [][]string{{"git", "-C", root, "archive", "-o", archive, commit}, {"tar", "-xf", archive, "-C", dir}} {
		if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
			os.RemoveAll(dir)
			return "", fmt.Errorf("%s: %w: %s", args[0], err, out)
		}
	}
	return dir, nil
}

// rewrite updates keys and digests in place so that untouched entries, their
// order and every recorded reason stay as they are.
func rewrite(text string, carried []Carried) (string, error) {
	for _, c := range carried {
		head := "\n    " + quote(c.OldKey) + ": {"
		i := strings.Index(text, head)
		if i < 0 || strings.Count(text, head) != 1 {
			return "", fmt.Errorf("no single entry for %s", c.OldKey)
		}
		end := i + strings.Index(text[i:], "\n    }")
		entry := text[i:end]
		if strings.Count(entry, quote(c.OldDigest)) != 1 {
			return "", fmt.Errorf("unexpected digest for %s", c.OldKey)
		}
		entry = strings.Replace(entry, head, "\n    "+quote(c.NewKey)+": {", 1)
		entry = strings.Replace(entry, quote(c.OldDigest), quote(c.NewDigest), 1)
		text = text[:i] + entry + text[end:]
	}
	return text, nil
}

func quote(s string) string { return `"` + s + `"` }
