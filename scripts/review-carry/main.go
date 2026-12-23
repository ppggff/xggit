// review-carry keeps the command review of functions that a package move only
// renamed. It type-checks the sources before and after the move and accepts a
// function when both have the same syntax and each name in it stands for the
// same declaration under the recorded renames; anything else needs a review.
//
//	./scripts/go.sh run ./scripts/review-carry -move names.json [-base HEAD] [-write]
package main

import (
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
	"slices"
	"strings"

	"xggit/internal/appsource"
	"xggit/internal/commandaudit"
)

// Move records declarations that left From for To. Names maps each new name to
// its old one; fields and methods are written Type.member with the new type name.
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
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

// Carried is one review that stays valid under a new key or digest.
type Carried struct{ OldKey, NewKey, OldDigest, NewDigest string }

// Carry sorts every scanned function without a matching review into those that
// only the moves changed and those that need a review. base holds the sources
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
	if len(pending) > 0 {
		was, err := load(base, paths, nil)
		if err != nil {
			return nil, nil, nil, err
		}
		now, err := load(root, paths, moves)
		if err != nil {
			return nil, nil, nil, err
		}
		same := comparison{was: was, now: now, changed: map[string]bool{}}
		open = same.declarations()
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

// check rejects a record in which two new names stand for the same old one.
func (m Move) check() error {
	if m.From == "" || m.To == "" || m.From == m.To {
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
	for _, p := range packages {
		s.infos = append(s.infos, p.Info)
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

func (s *sources) value(e ast.Expr) constant.Value {
	for _, info := range s.infos {
		if v, ok := info.Types[e]; ok {
			return v.Value
		}
	}
	return nil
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
		} else if was := m.Names[owner]; was != "" {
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
// have, and lists those that differ. A moved one must also be found.
func (c *comparison) declarations() []string {
	var differ []string
	moved := map[string]bool{}
	for _, m := range c.now.moves {
		for _, was := range m.Names {
			moved[m.From+"."+was] = true
		}
	}
	for id, spec := range c.now.specs {
		old := c.was.specs[id]
		if old == nil && !moved[id] || old != nil && c.equal(old, spec) {
			continue
		}
		differ = append(differ, "declaration "+id)
		if moved[id] {
			c.changed[id] = true
			if v, ok := spec.(*ast.ValueSpec); ok {
				for _, name := range v.Names {
					c.changed[c.now.id(c.now.object(name))] = true
				}
			}
		}
	}
	return differ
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
				if !sameValue(c.was.value(e), c.now.value(f)) {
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

// sameFields compares struct fields. A field that a move exports must opt out
// of JSON, which used to skip it.
func (c *comparison) sameFields(was, now []*ast.Field) bool {
	if len(was) != len(now) {
		return false
	}
	for i, old := range was {
		field := *now[i]
		if len(old.Names) > 0 && len(field.Names) > 0 && !old.Names[0].IsExported() && field.Names[0].IsExported() {
			if old.Tag != nil || field.Tag == nil || field.Tag.Value != "`json:\"-\"`" {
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
	id := c.was.id(x)
	if other := c.now.id(y); id != "" || other != "" {
		return id == other && !c.changed[id] && !c.changed[id[:strings.LastIndex(id, ".")]]
	}
	return a.Name == b.Name // local: equal syntax gives equal scopes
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
