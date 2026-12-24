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
var owners = strings.Fields(`about activity app blame body catalog cli collaboration compare connections
	detail export external files history kernel keyboard logs navigator operations page palette profile
	repositories restart search sequence settings sidebar tag text theme undo updates versions workspace`)

// Classes of fields: chosen by the user, read from a source, computed from the
// two, or belonging to a running task or component.
var classes = []string{"state", "content", "derived", "runtime"}

// Shared lists the host structs whose fields several features still use.
var shared = []string{"App", "session", "page", "readingSession", "readingTarget", "pageQueryState", "historyPageState", "pageCollaborationState", "detailSlot"}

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
)

// CheckImports enforces the direction host -> features -> feature contract ->
// command execution -> command kernel -> everything else. Shared packages may use
// none of these.
func CheckImports(graph map[string][]string) []string {
	var issues []string
	for owner, targets := range graph {
		if owner == appsource.Path {
			continue
		}
		for _, target := range targets {
			allowed := true
			switch {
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
		if f.Saved != "-" {
			for name := range strings.SplitSeq(f.Saved, ",") {
				if !savedField(host.Host, f.Struct, name) {
					issues = append(issues, "no such saved field: "+id+" "+name)
				}
			}
			if f.Class == "derived" {
				issues = append(issues, "saves what a computation provides: "+id)
			}
		}
	}
	outside := Outside(table, fileOwner, host)
	for _, name := range shared {
		for _, v := range structFields(host.Host, name) {
			id := name + "." + v.Name()
			f, ok := known[id]
			if !ok {
				issues = append(issues, "new shared field has no owner: "+id)
				continue
			}
			delete(known, id)
			if n := outside[id]; n > f.Outside {
				issues = append(issues, fmt.Sprintf("%s is written %d times outside %s, was %d", id, n, f.Owner, f.Outside))
			} else if n < f.Outside {
				issues = append(issues, fmt.Sprintf("lower the count of %s to %d", id, n))
			}
		}
	}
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
	archive := map[string]string{"App": "workspaceState", "session": "savedSession"}[owner]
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
		st, ok := at.Underlying().(*types.Struct)
		if !ok {
			return false
		}
		fields := slices.Collect(st.Fields())
		i := slices.IndexFunc(fields, func(v *types.Var) bool { return v.Name() == part })
		if i < 0 {
			return false
		}
		at = fields[i].Type()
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

// Outside counts, for each shared field, the writes from files of other owners.
// A write is an assignment to the field or into it, setting it in a literal,
// taking its address, or a call that can change it in place. It does not follow
// a copied map, slice or pointer: neither passing one to a function, nor a
// local alias, nor a method called on a field that is itself a pointer. Files
// for other platforms are not read.
func Outside(table []Field, fileOwner map[string]string, host *appsource.Package) map[string]int {
	ids, owner := map[types.Object]string{}, map[string]string{}
	for _, f := range table {
		owner[f.Struct+"."+f.Name] = f.Owner
	}
	for _, name := range shared {
		for _, v := range structFields(host.Host, name) {
			ids[v] = name + "." + v.Name()
			// An embedded value from another package is written through its fields.
			named, _ := types.Unalias(v.Type()).(*types.Named)
			if !v.Embedded() || named == nil || named.Obj().Pkg() == host.Host {
				continue
			}
			if t, ok := named.Underlying().(*types.Struct); ok {
				for part := range t.Fields() {
					ids[part] = ids[v]
				}
			}
		}
	}
	counts := map[string]int{}
	for _, file := range host.Files {
		name := path.Base(host.File(host.FileSet.Position(file.Pos()).Filename))
		ast.PreorderStack(file, nil, func(n ast.Node, stack []ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			field := ids[host.Info.Uses[id]]
			if field != "" && owner[field] != fileOwner[name] && writes(host.Info, id, stack) {
				counts[field]++
			}
			return true
		})
	}
	return counts
}

func writes(info *types.Info, id *ast.Ident, stack []ast.Node) bool {
	expr := ast.Expr(id)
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
				return pointer && !held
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
