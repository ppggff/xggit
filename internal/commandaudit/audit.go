// Package commandaudit inventories source boundaries without loading the app,
// running commands, or opening repositories. Its review gate is deliberately
// conservative: a changed interaction needs review, not automatic approval.
package commandaudit

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"xggit/internal/appsource"
)

type Function struct {
	Key      string   `json:"key"`
	Line     int      `json:"line"`
	Digest   string   `json:"digest,omitempty"` // only of functions that need a review
	Boundary string   `json:"boundary"`
	Calls    []string `json:"calls,omitempty"`
	Writes   []string `json:"writes,omitempty"`
	Commands []string `json:"commands,omitempty"`
}

type Command struct {
	Availability string `json:"availability,omitempty"`
	State        string `json:"state,omitempty"`
	Result       string `json:"result,omitempty"`
	Handler      string `json:"handler,omitempty"`
	Admission    string `json:"admission,omitempty"`
	Undo         string `json:"undo,omitempty"`
	ID           string `json:"id"`
	Title        string `json:"title"`
	File         string `json:"file"`
	Line         int    `json:"line"`
}

type Report struct {
	Version    int        `json:"version"`
	Functions  []Function `json:"functions"`
	Commands   []Command  `json:"commands"`
	Violations []string   `json:"violations,omitempty"`
}

type Review struct {
	Digest string `json:"digest"`
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
}

type CommandReview struct {
	Availability string `json:"availability,omitempty"`
	State        string `json:"state,omitempty"`
	Result       string `json:"result,omitempty"`
	Handler      string `json:"handler,omitempty"`
	Admission    string `json:"admission,omitempty"`
	Undo         string `json:"undo,omitempty"`
	Route        string `json:"route"`
	Reason       string `json:"reason"`
}

type Policy struct {
	Version   int                      `json:"version"`
	Functions map[string]Review        `json:"functions"`
	Commands  map[string]CommandReview `json:"commands"`
}

// FindRoot uses the working tree, not compiled debug paths, so tests also work
// when -trimpath removes the absolute source path from runtime.Caller.
func FindRoot(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if module, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil {
			app, appErr := os.Stat(filepath.Join(dir, "internal/app"))
			if strings.HasPrefix(strings.TrimSpace(string(module)), "module xggit\n") && appErr == nil && app.IsDir() {
				return dir, nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("xggit source root not found from %s", start)
		}
		dir = parent
	}
}

var eventMethods = map[string]bool{
	"Clicked": true, "DoubleClicked": true, "Chosen": true,
	"Changed": true, "Submitted": true, "Shortcut": true,
	"OnClick": true, "OnShortcut": true, "OnKey": true,
	"OnOpenFiles": true, "OnClose": true, "OnInput": true,
	"OnDrop": true, "OnEvent": true,
	"OnSubmit": true, "HandleInput": true,
}

func rendered(fset *token.FileSet, n ast.Node) string {
	var b bytes.Buffer
	_ = format.Node(&b, fset, n)
	return b.String()
}

// FunctionName is the function part of a review key.
func FunctionName(fset *token.FileSet, fn *ast.FuncDecl) string {
	if fn.Recv == nil {
		return fn.Name.Name
	}
	return rendered(fset, fn.Recv.List[0].Type) + "." + fn.Name.Name
}

// Digest identifies the reviewed text of a function. Positional whitespace is
// stripped by a second parse: moving a function must not require re-approval.
func Digest(fset *token.FileSet, fn *ast.FuncDecl) (string, error) {
	cleanSet := token.NewFileSet()
	clean, err := parser.ParseFile(cleanSet, "function.go", "package app\n"+rendered(fset, fn), 0)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(rendered(cleanSet, clean)))), nil
}

func literal(e ast.Expr) string {
	if v, ok := e.(*ast.BasicLit); ok && v.Kind == token.STRING {
		s, _ := strconv.Unquote(v.Value)
		return s
	}
	return ""
}

func callName(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		return callName(v.X) + "." + v.Sel.Name
	case *ast.CallExpr:
		return callName(v.Fun) + "()"
	default:
		return "(...)"
	}
}

func sorted(set map[string]bool) []string {
	var values []string
	for s := range set {
		values = append(values, s)
	}
	slices.Sort(values)
	return values
}

// Pure state planners expose concrete local data, never an implicit interface
// (any/error), foreign capability type, or generic authority parameter. Error
// results are allowed separately; accepting an error can call arbitrary Error().
func pureDataType(t ast.Expr) bool {
	switch v := t.(type) {
	case *ast.Ident:
		return v.Name != "any" && v.Name != "error"
	case *ast.ArrayType:
		return pureDataType(v.Elt)
	case *ast.Ellipsis:
		return pureDataType(v.Elt)
	case *ast.MapType:
		return pureDataType(v.Key) && pureDataType(v.Value)
	case *ast.StructType:
		for _, f := range v.Fields.List {
			if !pureDataType(f.Type) {
				return false
			}
		}
		return true
	case *ast.ParenExpr:
		return pureDataType(v.X)
	}
	return false
}

// fileListDataType also admits the two saved-page groups that a file list value
// reads and writes. They are plain stored fields without behavior.
func fileListDataType(t ast.Expr) bool {
	if sel, ok := t.(*ast.SelectorExpr); ok {
		id, ok := sel.X.(*ast.Ident)
		return ok && id.Name == "workspacesnapshot" && slices.Contains([]string{"AppFilesLayout", "AppFilesOrder"}, sel.Sel.Name)
	}
	return pureDataType(t)
}

// Read preparation may receive the command's context and frozen repository
// read handles. It must not receive arbitrary callbacks, UI/app authority, or
// an implicit interface hidden in otherwise data-only request/result fields.
func repositoryReadType(t ast.Expr, contextParameter bool) bool {
	switch v := t.(type) {
	case *ast.Ident:
		return v.Name != "any" && v.Name != "error"
	case *ast.SelectorExpr:
		pkg, ok := v.X.(*ast.Ident)
		if !ok {
			return false
		}
		if pkg.Name == "context" {
			return contextParameter && v.Sel.Name == "Context"
		}
		return pkg.Name == "gitread" && slices.Contains([]string{"Repo", "HistoryIndex", "Query", "Commit", "Comparison", "BlameLine", "Ref", "Worktree", "HistoryFilter", "HistoryTerm"}, v.Sel.Name) || pkg.Name == "graph" && v.Sel.Name == "Layout"
	case *ast.StarExpr:
		x, ok := v.X.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		pkg, ok := x.X.(*ast.Ident)
		return ok && pkg.Name == "gitread" && (x.Sel.Name == "Repo" || x.Sel.Name == "HistoryIndex")
	case *ast.ArrayType:
		return repositoryReadType(v.Elt, false)
	case *ast.Ellipsis:
		return repositoryReadType(v.Elt, contextParameter)
	case *ast.MapType:
		return repositoryReadType(v.Key, false) && repositoryReadType(v.Value, false)
	case *ast.StructType:
		for _, field := range v.Fields.List {
			if !repositoryReadType(field.Type, false) {
				return false
			}
		}
		return true
	case *ast.ParenExpr:
		return repositoryReadType(v.X, contextParameter)
	}
	return false
}

// The branch cache shares storage across repository sessions. A previous
// window may borrow just the concrete, immutable commit positions. Keep
// each exception local to its declaration, without callback fields.
func historyStorageType(rel string, spec *ast.TypeSpec) bool {
	if spec.TypeParams != nil || spec.Assign.IsValid() {
		return false
	}
	var fields []string
	switch rel + ":" + spec.Name.Name {
	case "internal/historyread/window.go:PreviousWindow":
		fields = []string{"commits []gitread.Commit", "positions graph.CommitIndex"}
	case "internal/historyread/branch_cache.go:BranchBudget":
		fields = []string{"mu sync.Mutex", "entries []branchWindow"}
	case "internal/historyread/branch_cache.go:BranchWindows":
		fields = []string{"shared *BranchBudget", "local BranchBudget", "closed bool"}
	case "internal/historyread/branch_cache.go:branchWindow":
		// The immutable summary payload is private to this cache entry.
		// It must not become a general reader parameter or result.
		fields = []string{"owner *BranchWindows", "repo *gitread.Repo", "stamp string", "result WindowResult", "packed *gitread.PackedSummaries", "bytes int"}
	default:
		return false
	}
	body, ok := spec.Type.(*ast.StructType)
	if !ok || len(body.Fields.List) != len(fields) {
		return false
	}
	for i, field := range body.Fields.List {
		if len(field.Names) != 1 || field.Names[0].Name+" "+nodePublicationText(field.Type) != fields[i] {
			return false
		}
	}
	return true
}

func branchCacheResult(fn *ast.FuncDecl, result ast.Expr) bool {
	if fn.Recv.NumFields() != 1 || fn.Type.Params.NumFields() != 0 || fn.Type.Results.NumFields() != 1 {
		return false
	}
	receiver := nodePublicationText(fn.Recv.List[0].Type)
	return receiver == "*BranchBudget" && fn.Name.Name == "NewSession" && nodePublicationText(result) == "*BranchWindows" ||
		receiver == "*BranchWindows" && fn.Name.Name == "budget" && nodePublicationText(result) == "*BranchBudget"
}

func kernelSource(rel string) bool    { return strings.HasPrefix(rel, "internal/cmdkernel/") }
func executionSource(rel string) bool { return strings.HasPrefix(rel, "internal/cmdexec/") }

// application reports whether rel may hold commands, page state or tasks. Rules
// about them follow the code when it moves from the host into its own package.
func application(rel string) bool {
	return appsource.Owns("xggit/" + path.Dir(rel))
}

// Scan is syntax based, not a type checker or a proof of runtime reachability.
// All UI Context/Menu/InputEvent functions (including nested callbacks) and
// recognized event producers are reviewed, even if they only render content.
func Scan(root string) (Report, error) {
	r := Report{Version: 1}
	fset := token.NewFileSet()
	paths, err := filepath.Glob(filepath.Join(root, "internal/app/*.go"))
	if err != nil {
		return r, err
	}
	if len(paths) == 0 {
		return r, fmt.Errorf("no internal/app sources in %s", root)
	}
	dependencyViolations, err := applicationProcessDependencies(root)
	if err != nil {
		return r, err
	}
	r.Violations = append(r.Violations, dependencyViolations...)
	names, err := reservedPackageNames(root)
	if err != nil {
		return r, err
	}
	r.Violations = append(r.Violations, names...)

	for _, valueRoot := range []string{"internal/cmdkernel", "internal/cmdexec", "internal/feature", "internal/stdwidgets", "internal/stdreader", "internal/managementui", "internal/collaborationview", "internal/collaborationui", "internal/detailread", "internal/viewui", "internal/viewstate", "internal/previewresource", "internal/previewexec", "internal/markdownui", "internal/markdownview", "internal/activityui", "internal/activityview", "internal/settingsui", "internal/settingsview", "internal/connectionui", "internal/connectionview", "internal/logui", "internal/logview", "internal/themeui", "internal/themeview", "internal/operationsui", "internal/operationsview", "internal/updatesui", "internal/updatesview", "internal/commandui", "internal/commandview", "internal/navigationui", "internal/navigationview", "internal/navigationcommand", "internal/historyui", "internal/historyrow", "internal/historyview", "internal/historycommand", "internal/filetreeui", "internal/filetreeview", "internal/filetreecommand", "internal/filebodyview", "internal/filebodyui", "internal/filereading", "internal/readingcontrol", "internal/blameui", "internal/blameview", "internal/searchui", "internal/searchview", "internal/searchcommand", "internal/searchread", "internal/pageui", "internal/pageview", "internal/detailui", "internal/detailview", "internal/shellui", "internal/shellview", "internal/keyboardui", "internal/keyboardview", "internal/keyboardcommand"} {
		if err := filepath.WalkDir(filepath.Join(root, valueRoot), func(path string, entry os.DirEntry, err error) error {
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			if !entry.IsDir() && strings.HasSuffix(path, ".go") {
				paths = append(paths, path)
			}
			return nil
		}); err != nil {
			return r, err
		}
	}

	domainPaths, err := filepath.Glob(filepath.Join(root, "internal/diffreading/*.go"))
	if err != nil {
		return r, err
	}
	paths = append(paths, domainPaths...)
	themePaths, err := filepath.Glob(filepath.Join(root, "internal/themeedit/*.go"))
	if err != nil {
		return r, err
	}
	paths = append(paths, themePaths...)
	for _, domain := range []string{"operation", "sidebarstate", "titlebar", "connectionform", "fuzzymatch", "repopath", "pathlabel", "historyorder", "historyread", "repocatalog", "sourceaccess", "logconsole", "filelist", "readwait", "readtarget", "preferences", "preferencefile", "bookmark", "avatar", "rowset", "tablecolumns", "refname", "searchterm", "listfind", "filecontent", "commandschema", "commandjson"} {
		more, err := filepath.Glob(filepath.Join(root, "internal", domain, "*.go"))
		if err != nil {
			return r, err
		}
		paths = append(paths, more...)
	}
	detailPaths, err := filepath.Glob(filepath.Join(root, "internal/diagnostic/detail.go"))
	if err != nil {
		return r, err
	}
	paths = append(paths, detailPaths...)
	logExportPaths, err := filepath.Glob(filepath.Join(root, "internal/diagnostic/export*.go"))
	if err != nil {
		return r, err
	}
	paths = append(paths, logExportPaths...)
	storePaths, err := filepath.Glob(filepath.Join(root, "internal/diagnostic/store.go"))
	if err != nil {
		return r, err
	}
	paths = append(paths, storePaths...)
	diskPaths, err := filepath.Glob(filepath.Join(root, "internal/diagnostic/disk.go"))
	if err != nil {
		return r, err
	}
	paths = append(paths, diskPaths...)
	for _, pattern := range []string{"internal/diagnostic/maintenance*.go", "internal/diagnostic/retention.go", "internal/gitread/diagnostics.go"} {
		more, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			return r, err
		}
		paths = append(paths, more...)
	}
	for _, pattern := range []string{"internal/selfupdate/*.go", "internal/updatecheck/*.go", "internal/updatecontrol/*.go", "internal/updateexec/*.go", "internal/appexec/*.go", "internal/sessionstate/*.go", "internal/workspacesnapshot/*.go"} {
		more, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			return r, err
		}
		paths = append(paths, more...)
	}
	registry := newRegistrations()
	hasNavigationImport := false
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return r, err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		themeDomain := strings.HasPrefix(rel, "internal/themeedit/")
		fuzzyDomain := strings.HasPrefix(rel, "internal/fuzzymatch/")
		pathDomain := strings.HasPrefix(rel, "internal/repopath/") || strings.HasPrefix(rel, "internal/pathlabel/")
		processStartup(&r, rel, file)
		updateAuthority(&r, fset, rel, file)
		undoSource(&r, rel, file)
		updateCheckSource(&r, rel, file)
		updateControlSource(&r, rel, file)
		sidebarSource(&r, rel, file)
		retiredDispatchSource(&r, rel, file)
		registrySource(&r, rel, file)
		standardAdapterSource(&r, rel, file)
		uiValueSource(&r, rel, file)
		numberReadingSource(&r, rel, file)
		valueRulesSource(&r, rel, file)
		appUIHostSource(&r, rel, file)
		workspaceResultSource(&r, rel, file)
		if application(rel) && !hasNavigationImport {
			for _, imp := range file.Imports {
				if literal(imp.Path) == navigationPackage {
					hasNavigationImport = true
					break
				}
			}
		}
		auxiliaryPublicationSource(&r, rel, file)
		taskOwnershipSource(&r, rel, file)
		repositorySnapshotSource(&r, rel, file)
		pageRestoreSource(&r, rel, file)
		previewResourceSource(&r, rel, file)
		markdownUISource(&r, rel, file)
		activityUISource(&r, rel, file)
		settingsUISource(&r, rel, file)
		managementUISource(&r, rel, file)
		connectionUISource(&r, rel, file)
		logUISource(&r, rel, file)
		logReadingSource(&r, rel, file)
		themeUISource(&r, rel, file)
		operationsUISource(&r, rel, file)
		updatesUISource(&r, rel, file)
		commandUISource(&r, rel, file)
		commandReadingSource(&r, rel, file)
		navigationUISource(&r, rel, file)
		historyUISource(&r, rel, file)
		historyRowSource(&r, rel, file)
		fileTreeUISource(&r, rel, file)
		fileBodyDocumentSource(&r, rel, file)
		fileBodyUISource(&r, rel, file)
		blameUISource(&r, rel, file)
		blameHostSource(&r, rel, file)
		partStateSource(&r, rel, file)
		pageSlotSource(&r, rel, file)
		nativeKeySource(&r, rel, file)
		searchSource(&r, rel, file)
		searchHostSource(&r, rel, file)
		pagePartSource(&r, rel, file)
		pageUISource(&r, rel, file)
		pageHostSource(&r, rel, file)
		pageReadSource(&r, rel, file)
		collaborationUISource(&r, rel, file)
		detailUISource(&r, rel, file)
		detailHostSource(&r, rel, file)
		shellUISource(&r, rel, file)
		shellHostSource(&r, rel, file)
		keyboardSource(&r, rel, file)
		keyboardHostSource(&r, rel, file)
		fileBodyDomainSource(&r, rel, file)
		fileBodyHostSource(&r, rel, file)
		historyHostSource(&r, rel, file)
		fileTreeHostSource(&r, rel, file)
		readingMountSource(&r, rel, file)
		focusComponentSource(&r, rel, file)
		sshOpeningSource(&r, rel, file)
		if strings.HasPrefix(rel, "internal/workspacesnapshot/") {
			for _, imp := range file.Imports {
				if literal(imp.Path) != "time" {
					r.Violations = append(r.Violations, "workspace wire schema imports runtime authority: "+rel+":"+literal(imp.Path))
				}
			}
		}
		if application(rel) {
			if err := registry.collect(&r, rel, file, fset); err != nil {
				return r, err
			}
		}
		updateIOPackage := strings.HasPrefix(rel, "internal/updateexec/") || strings.HasPrefix(rel, "internal/selfupdate/") || strings.HasPrefix(rel, "internal/appexec/")
		if updateIOPackage {
			for _, imp := range file.Imports {
				if path := literal(imp.Path); path == "github.com/egoist/mygo/ui" || appsource.Owns(path) {
					r.Violations = append(r.Violations, "update execution package imports UI authority: "+rel)
				}
			}
			for _, decl := range file.Decls {
				if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.TYPE {
					for _, spec := range gen.Specs {
						t := spec.(*ast.TypeSpec)
						if slices.Contains([]string{"Summary", "Metadata", "Transaction", "InstallOutcome", "RecoveryMetadata", "RevealResult", "LaunchResult"}, t.Name.Name) {
							st, ok := t.Type.(*ast.StructType)
							if !ok {
								r.Violations = append(r.Violations, "update value DTO hides authority: "+rel)
								continue
							}
							for _, field := range st.Fields.List {
								if t.Name.Name == "InstallOutcome" && len(field.Names) == 1 && field.Names[0].Name == "LastSaved" {
									if id, ok := field.Type.(*ast.Ident); ok && id.Name == "Transaction" {
										continue
									}
								}
								if t.Name.Name == "Transaction" && len(field.Names) == 1 && field.Names[0].Name == "Created" {
									if sel, ok := field.Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "Time" {
										if id, ok := sel.X.(*ast.Ident); ok {
											valid := false
											for _, imp := range file.Imports {
												if literal(imp.Path) == "time" {
													alias := "time"
													if imp.Name != nil {
														alias = imp.Name.Name
													}
													valid = alias == id.Name
												}
											}
											if valid {
												continue
											}
										}
									}
								}
								id, ok := field.Type.(*ast.Ident)
								if !ok || !slices.Contains([]string{"string", "bool", "int", "int64", "uint64", "uint32"}, id.Name) {
									r.Violations = append(r.Violations, "update value DTO leaks shared authority: "+rel+":"+t.Name.Name)
								}
							}
						}
					}
				}
			}
		}
		readDomain := strings.HasPrefix(rel, "internal/historyread/")
		catalogDataPlanner := rel == "internal/repocatalog/execution_targets.go" || rel == "internal/repocatalog/order_plan.go"
		listDomain := strings.HasPrefix(rel, "internal/filelist/")
		pureDomain := listDomain || strings.HasPrefix(rel, "internal/listfind/") || strings.HasPrefix(rel, "internal/sidebarstate/") || strings.HasPrefix(rel, "internal/titlebar/") || strings.HasPrefix(rel, "internal/logconsole/") || catalogDataPlanner || strings.HasPrefix(rel, "internal/diffreading/") || themeDomain || fuzzyDomain || pathDomain
		if pureDomain {
			dataType := pureDataType
			if listDomain {
				dataType = fileListDataType
			}
			// This domain accepts detached data only: neither imported authority
			// nor callback/interface/pointer capabilities can smuggle an App,
			// executor or shared mutable owner into the reading planner.
			allowed := map[string]bool{"fmt": true, "slices": true, "sort": true, "strconv": true}
			if strings.HasPrefix(rel, "internal/sidebarstate/") {
				allowed["maps"] = true
			}
			if themeDomain {
				allowed["maps"], allowed["strings"] = true, true
				allowed["bytes"], allowed["encoding/json"], allowed["io"] = true, true, true
			}
			if listDomain {
				allowed["encoding/json"], allowed["xggit/internal/workspacesnapshot"] = true, true
			}
			if fuzzyDomain {
				allowed["strings"], allowed["unicode"] = true, true
			}
			if catalogDataPlanner {
				allowed["strings"] = true
			}
			if pathDomain {
				allowed["path"], allowed["strings"], allowed["unicode/utf8"] = true, true, true
			}
			for _, imp := range file.Imports {
				if imp.Name != nil && imp.Name.Name == "." {
					r.Violations = append(r.Violations, "state domain dot import hides authority type: "+rel)
				}
				if !allowed[literal(imp.Path)] {
					r.Violations = append(r.Violations, "reading domain imports authority: "+rel+":"+literal(imp.Path))
				}
			}
			for _, decl := range file.Decls {
				if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
					r.Violations = append(r.Violations, "pure state domain declares mutable global: "+rel)
				}
			}
			ast.Inspect(file, func(n ast.Node) bool {
				if spec, ok := n.(*ast.TypeSpec); ok {
					if !pureDataType(spec.Type) || spec.TypeParams != nil {
						r.Violations = append(r.Violations, "state domain type hides writable authority: "+rel)
					}
					switch spec.Type.(type) {
					case *ast.FuncType, *ast.InterfaceType, *ast.ChanType, *ast.StarExpr:
						r.Violations = append(r.Violations, "state domain declares writable capability alias: "+rel)
					}
				}
				if signature, ok := n.(*ast.FuncType); ok {
					if signature.TypeParams != nil {
						r.Violations = append(r.Violations, "state domain generic parameter hides authority: "+rel)
					}
					if signature.Params != nil {
						for _, p := range signature.Params.List {
							if !dataType(p.Type) {
								r.Violations = append(r.Violations, "state domain accepts indirect authority: "+rel)
							}
						}
					}
					if signature.Results != nil {
						for _, p := range signature.Results.List {
							id, plainError := p.Type.(*ast.Ident)
							if plainError && id.Name == "error" {
								continue
							}
							if !dataType(p.Type) {
								r.Violations = append(r.Violations, "state domain returns indirect authority: "+rel)
							}
						}
					}
				}
				field, ok := n.(*ast.Field)
				if !ok {
					return true
				}
				ast.Inspect(field.Type, func(n ast.Node) bool {
					switch n.(type) {
					case *ast.FuncType, *ast.InterfaceType, *ast.ChanType, *ast.StarExpr:
						r.Violations = append(r.Violations, "reading domain accepts writable capability: "+rel)
					}
					return true
				})
				return true
			})
		}
		if readDomain {
			branchCache := rel == "internal/historyread/branch_cache.go"
			allowed := map[string]bool{"context": true, "encoding/hex": true, "fmt": true, "slices": true, "strconv": true, "strings": true, "xggit/internal/gitread": true, "xggit/internal/graph": true, "xggit/internal/repopath": true}
			if branchCache {
				allowed["sync"] = true
			}
			for _, imp := range file.Imports {
				if imp.Name != nil || !allowed[literal(imp.Path)] {
					r.Violations = append(r.Violations, "repository reader imports unsupported authority: "+rel+":"+literal(imp.Path))
				}
			}
			for _, decl := range file.Decls {
				if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
					r.Violations = append(r.Violations, "repository reader retains mutable global: "+rel)
				}
				if fn, ok := decl.(*ast.FuncDecl); ok {
					if fn.Type.TypeParams != nil {
						r.Violations = append(r.Violations, "repository reader accepts generic authority: "+rel)
					}
					if fn.Type.Params != nil {
						for _, p := range fn.Type.Params.List {
							if !repositoryReadType(p.Type, true) {
								r.Violations = append(r.Violations, "repository reader accepts unsupported authority: "+rel)
							}
						}
					}
					if fn.Type.Results != nil {
						for _, p := range fn.Type.Results.List {
							if id, ok := p.Type.(*ast.Ident); ok && id.Name == "error" {
								continue
							}
							pendingWindow := (rel == "internal/historyread/first_window.go" && fn.Name.Name == "First" || rel == "internal/historyread/message_window.go" && fn.Name.Name == "firstMessage" ||
								rel == "internal/historyread/summary.go" && (fn.Name.Name == "firstRemote" || fn.Name.Name == "Advance")) && nodePublicationText(p.Type) == "*PendingWindow"
							loadedFilter := rel == "internal/historyread/loaded_filter.go" && fn.Name.Name == "RememberLoadedFilter" && nodePublicationText(p.Type) == "*LoadedFilter"
							if !repositoryReadType(p.Type, false) && !pendingWindow && !loadedFilter && !(branchCache && branchCacheResult(fn, p.Type)) {
								r.Violations = append(r.Violations, "repository reader returns unsupported authority: "+rel)
							}
						}
					}
				}
			}
			ast.Inspect(file, func(n ast.Node) bool {
				if spec, ok := n.(*ast.TypeSpec); ok && (!repositoryReadType(spec.Type, false) || spec.TypeParams != nil) {
					if rel == "internal/historyread/first_window.go" && spec.Name.Name == "PendingWindow" && spec.TypeParams == nil {
						if body, ok := spec.Type.(*ast.StructType); ok && len(body.Fields.List) == 5 && nodePublicationText(body.Fields.List[0].Type) == "[]gitread.Commit" && nodePublicationText(body.Fields.List[1].Type) == "*gitread.HistoryIndex" && nodePublicationText(body.Fields.List[2].Type) == "*WindowResult" && nodePublicationText(body.Fields.List[3].Type) == "*BranchWindows" && nodePublicationText(body.Fields.List[4].Type) == "string" {
							return true
						}
					}
					if historyStorageType(rel, spec) {
						return true
					}
					r.Violations = append(r.Violations, "repository reader type hides authority: "+rel)
				}
				return true
			})
		}
		uiAliases := map[string]bool{}
		for _, imp := range file.Imports {
			if literal(imp.Path) == "github.com/egoist/mygo/ui" {
				alias := "ui"
				if imp.Name != nil {
					alias = imp.Name.Name
				}
				if alias == "." {
					return r, fmt.Errorf("dot UI import cannot be audited: %s", rel)
				}
				uiAliases[alias] = true
			}
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok {
				// Do not silently lose a new package-level callback. Requiring
				// a named adapter also gives it a stable review identity.
				globalUI := false
				ast.Inspect(decl, func(n ast.Node) bool {
					if sel, ok := n.(*ast.SelectorExpr); ok {
						if id, ok := sel.X.(*ast.Ident); ok && uiAliases[id.Name] && (sel.Sel.Name == "Context" || sel.Sel.Name == "Menu" || sel.Sel.Name == "InputEvent") {
							globalUI = true
						}
					}
					return true
				})
				if globalUI {
					// UI state type declarations are fine; executable global
					// initializers/callbacks need the named boundary instead.
					if gen, ok := decl.(*ast.GenDecl); ok && (gen.Tok == token.VAR || gen.Tok == token.CONST) {
						return r, fmt.Errorf("global UI initializer needs named reviewed adapter: %s:%d", rel, fset.Position(decl.Pos()).Line)
					}
				}
				continue
			}
			if fn.Body == nil {
				continue
			}
			name := FunctionName(fset, fn)
			key := rel + ":" + name
			checkFileTreeFrameLifetime(&r, rel, fn)
			if strings.HasPrefix(rel, "internal/diagnostic/") && (name == "*Store.Clear" || name == "*Store.Clean" || name == "*Store.archive" || fn.Name.Name == "cleanLogs") || strings.HasPrefix(rel, "internal/gitread/") && fn.Name.Name == "ClearDiagnostics" || application(rel) && name == "*App.diagnosticCommand" {
				r.Violations = append(r.Violations, "retired log execution declaration: "+key)
			}
			snapshotInstaller := rel == "internal/app/app.go" && name == "*App.load" || slices.Contains([]string{"loadWorkspace", "pageSnapshot", "capturePage", "captureReading", "restoreReadingPreview", "restoreCommandPanel", "workspaceSnapshot", "restorePanels", "restoreVersions", "restoreSession", "catalogPrepareRestore", "restoreCollaborationView", "savedCollaborationView", "applyPageInputs", "resumePageContent", "awaitRestore", "awaitBlame", "showBlame", "restorePageReading", "restoreHistoryReading", "savedSearchTarget"}, fn.Name.Name)
			retiredOpeners := map[string]bool{"restart": true, "updateHealth": true, "revealUpdateRecovery": true, "updateRecoveryAvailable": true, "cancelUpdate": true, "checkUpdates": true, "installUpdate": true, "applyUpdateCancellation": true, "taskNamedCancellationCleanup": true, "updateStateFiles": true, "configureToolbar": true, "recordToolbarUse": true, "toolbarSlotCount": true, "normalizeToolbarUsage": true, "resolveTitlebarSettings": true, "applyTitlebarSettings": true, "withTitlebarConfiguration": true, "applySettingsDraft": true, "installSettingsNumberReading": true, "refreshDiagnostics": true, "cleanDiagnostics": true, "resetDiagnosticFilters": true, "ClearDiagnostics": true, "beginSettings": true, "beginUpdates": true, "openOperations": true, "openSSHDialog": true, "openCommandPanel": true, "prepareCommandPanel": true}
			for _, name := range []string{"verifyStartupGit", "stopSSHDialogJobs", "exportFileStream", "writeExportStream", "diagnosticExport", "diagnosticBundle", "writeDiagnosticBundle", "beginDiagnostics", "prepareDiagnostics", "pulseDiagnostics", "applyDiagnosticFilter", "openDiagnosticDetail", "profileCommand", "validateProfileCommand", "configureSource", "beginProfileJob", "sourceCandidate", "replaceSourceSession", "catalogStoredDraft", "catalogApplyError", "catalogCommand", "validateCatalogCommand", "startCatalogSave", "catalogEditMetadata", "moveCatalogEntry", "activateCatalog", "reloadCatalogSessions", "closeCatalog", "saveConnection", "saveExecution", "finishProfile", "profileExecutors", "openCatalog", "startGitProbe", "applySettingsCommand", "probeSSH", "sshProbeCanceled", "applySettings", "changeThemeDraft", "themePrefs", "saveThemeDraft", "cancelThemeDraft", "selectThemeRole", "moveThemeRole", "selectThemeGroup", "filterThemeRoles", "versionFileCommand", "validateVersionFileCommand", "openVersionFiles", "loadVersionFiles", "activateVersionFile", "resetVersionFileSnapshot", "cancelVersionFiles", "closeVersionFiles", "openFixedFilePage", "makeVersionFileCandidates", "rankVersionFiles", "themeCommand", "importTheme", "editTheme", "exportFile", "writeExport"} {
				retiredOpeners[name] = true
			}
			if fn.Name.Name == "openConfigured" && (len(fn.Type.Params.List) != 3 || nodePublicationText(fn.Type.Params.List[0].Type) != "*cmdexec.Execution") {
				r.Violations = append(r.Violations, "retired catalog open mode: "+key)
			}
			if retiredOpeners[fn.Name.Name] {
				r.Violations = append(r.Violations, "retired panel opener declaration: "+key)
			}
			boundary := "execution"
			calls, writes := map[string]bool{}, map[string]bool{}
			restrictedSnapshotUses := map[string]bool{}
			titlebarUses := map[string]bool{}
			taskSettlementUses := map[string]bool{}
			validReadTaskCalls := map[ast.Node]bool{}
			expectedTaskPolicy := ""
			if taskReadScheduler(rel, fn.Name.Name) {
				expectedTaskPolicy = "DiscardCanceledRead"
			}
			if expectedTaskPolicy != "" {
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok || sel.Sel.Name != "runTask" {
						return true
					}
					if len(call.Args) == 8 && !call.Ellipsis.IsValid() {
						if nodePublicationText(call.Args[6]) == "cmdkernel."+expectedTaskPolicy {
							validReadTaskCalls[sel] = true
						}
					}
					return true
				})
			}

			var literals []string
			ast.Inspect(fn, func(n ast.Node) bool {
				switch v := n.(type) {
				case *ast.BasicLit:
					if v.Kind == token.STRING && v.Pos() > fn.Body.Lbrace {
						literals = append(literals, literal(v))
					}
				case *ast.Ident:
					if taskSettlementCapability(v.Name) {
						taskSettlementUses[v.Name] = true
					}
					if titlebarWriteCapability(v.Name) {
						titlebarUses[v.Name] = true
					}
					if snapshotInstaller && slices.Contains([]string{"commandJobRefs", "scanCommandJobs", "commandJobFor", "BindCancellation", "TaskCandidates", "PageCancellationTarget", "taskCancelGuard", "taskCancelFact", "beginTaskCancel", "applyTaskCancel", "cancelTaskFromUI", "cancelJobFromUI", "RebindCatalogSource", "resolveCatalogSourceLifecycle", "catalogSourceTaskGuard", "applyCatalogSource", "acceptCatalogSource", "publishCatalogSourceBinding", "prepareCatalogSourcePanel", "installCatalogSource", "coordinateCatalogSource", "prepareCatalogSourceInstallation", "startCatalogReload", "beginCatalogReloadReading", "installCatalogReload", "resolveCatalogSource", "applyCatalogWrite", "continueCatalogWrite", "installCatalogReload", "publishCatalogWrite", "resolveCatalogWrite", "applyCatalogActivation", "prepareCatalogActivation", "ActivateCatalogEntry", "resolveCatalogActivation", "installCatalogActivation"}, v.Name) {
						r.Violations = append(r.Violations, "snapshot captures execution capability: "+key+":"+v.Name)
					}
					if slices.Contains([]string{"commandJobRefs", "scanCommandJobs", "commandJobFor", "BindCancellation", "TaskCandidates", "PageCancellationTarget", "taskCancelGuard", "taskCancelFact", "beginTaskCancel", "applyTaskCancel", "RebindCatalogSource", "resolveCatalogSourceLifecycle", "catalogSourceTaskGuard", "applyCatalogSource", "acceptCatalogSource", "publishCatalogSourceBinding", "prepareCatalogSourcePanel", "installCatalogSource", "coordinateCatalogSource", "catalogSourceValid", "prepareCatalogSourceInstallation", "captureSessionReading", "prepareCatalogSourceReading", "startCatalogReload", "beginCatalogReloadReading", "coordinateCatalogReload", "resolveCatalogSource", "catalogSourceOwnersValid", "catalogSourcePageKey", "catalogReloadTaskTarget", "trackCatalogReloadTask", "loadDirectoryTree", "catalogWriteTaskGuard", "applyCatalogWrite", "continueCatalogWrite", "catalogReloadTargetValid", "installCatalogReload", "cloneCatalogPageReading", "coordinateCatalogWrite", "settleCatalogReloads", "loadTag", "catalogExecutor", "publishCatalogWrite", "catalogWriteValid", "resolveCatalogWrite", "observeCatalogActivationSteering", "rememberCommandExecution", "prepareCatalogActivation", "ActivateCatalogEntry", "resolveCatalogActivation", "catalogActivationValid", "applyCatalogActivation", "installCatalogActivation", "newRepositorySession", "coordinateCatalogActivation", "finishCatalogActivation", "cloneCatalogReading", "captureSessionState", "captureSessions", "prepareCatalogClosingSnapshot", "persistCatalogClosingSnapshot", "installCatalogClosingSnapshot", "releaseCatalogClosedSessions", "prepareCatalogClosure", "validateCatalogClosure", "applyCatalogClosure", "catalogClosureTargets"}, v.Name) {
						restrictedSnapshotUses[v.Name] = true
					}
				case *ast.CaseClause:
					for _, expr := range v.List {
						id := literal(expr)
						if (fn.Name.Name == "applyUICommand" || fn.Name.Name == "diagnosticCommand") && fn.Recv != nil && slices.Contains([]string{"activity.configure", "toolbar.configure", "diagnostics.clean", "diagnostics.cancel", "diagnostics.copy", "diagnostics.export", "diagnostics.open", "diagnostics.refresh", "diagnostics.close", "diagnostics.filter", "diagnostics.filters.clear", "diagnostics.follow", "diagnostics.select", "diagnostics.task", "diagnostics.detail.close", "diagnostics.section", "diagnostics.wrap"}, id) {
							r.Violations = append(r.Violations, "retired log state dispatch branch: "+key+":"+id)
						}
						if (fn.Name.Name == "applyUICommand" || fn.Name.Name == "executeNavigator") && slices.Contains([]string{"repo.source.configure", "repo.source.select"}, id) {
							r.Violations = append(r.Violations, "retired source execution dispatch branch: "+key+":"+id)
						}
						if (fn.Name.Name == "applyUICommand" || fn.Name.Name == "catalogCommand" || fn.Name.Name == "profileCommand" || fn.Name.Name == "validateCatalogCommand") && slices.Contains([]string{"catalog.add", "catalog.edit"}, id) {
							r.Violations = append(r.Violations, "retired catalog write dispatch branch: "+key+":"+id)
						}
						if (fn.Name.Name == "applyUICommand" || fn.Name.Name == "catalogCommand" || fn.Name.Name == "validateCatalogCommand") && id == "catalog.activate" {
							r.Violations = append(r.Violations, "retired catalog activation dispatch branch: "+key+":"+id)
						}
						if (fn.Name.Name == "applyUICommand" || fn.Name.Name == "catalogCommand" || fn.Name.Name == "profileCommand" || fn.Name.Name == "validateProfileCommand") && slices.Contains([]string{"connection.probe", "connection.configure", "connection.remove", "execution.configure", "execution.remove"}, id) {
							r.Violations = append(r.Violations, "retired shared profile dispatch branch: "+key+":"+id)
						}

						if (fn.Name.Name == "applyUICommand" || fn.Name.Name == "catalogCommand" || fn.Name.Name == "validateCatalogCommand") && slices.Contains([]string{"catalog.close", "catalog.remove", "catalog.restore"}, id) {
							r.Violations = append(r.Violations, "retired catalog closure dispatch branch: "+key+":"+id)
						}
						if (fn.Name.Name == "applyUICommand" || fn.Name.Name == "catalogCommand" || fn.Name.Name == "profileCommand") && slices.Contains([]string{"catalog.open", "catalog.filter", "catalog.select", "catalog.section", "catalog.profile.select"}, id) {
							r.Violations = append(r.Violations, "retired catalog panel dispatch branch: "+key+":"+id)
						}

						if (fn.Name.Name == "applyUICommand" || fn.Name.Name == "diagnosticCommand") && slices.Contains([]string{"git.probe", "git.configure", "settings.apply", "repo.ssh.probe", "commands.open", "repo.ssh.dialog", "settings.open", "operations.open", "app.updates", "app.about", "about.link", "diagnostics.settings", "diagnostics.operations", "updates.check", "updates.install", "updates.cancel", "updates.recovery.reveal", "app.restart"}, id) || fn.Name.Name == "executeNavigator" && slices.Contains([]string{"settings", "operations", "updates", "diagnostics", "restart"}, id) {
							r.Violations = append(r.Violations, "retired panel dispatch branch: "+key+":"+id)
						}
					}
				case *ast.SelectorExpr:
					if v.Sel.Name == "runTask" && expectedTaskPolicy != "" && !validReadTaskCalls[v] {
						r.Violations = append(r.Violations, "read scheduler changes cancellation policy or captures dispatcher: "+key)
					}
					if taskSettlementCapability(v.Sel.Name) {
						taskSettlementUses[v.Sel.Name] = true
					}
					if titlebarWriteCapability(v.Sel.Name) {
						titlebarUses[v.Sel.Name] = true
					}
					if snapshotInstaller && slices.Contains([]string{"commandJobRefs", "scanCommandJobs", "commandJobFor", "BindCancellation", "TaskCandidates", "PageCancellationTarget", "taskCancelGuard", "taskCancelFact", "beginTaskCancel", "applyTaskCancel", "cancelTaskFromUI", "cancelJobFromUI", "RebindCatalogSource", "resolveCatalogSourceLifecycle", "catalogSourceTaskGuard", "applyCatalogSource", "acceptCatalogSource", "publishCatalogSourceBinding", "prepareCatalogSourcePanel", "installCatalogSource", "coordinateCatalogSource", "prepareCatalogSourceInstallation", "startCatalogReload", "beginCatalogReloadReading", "installCatalogReload", "resolveCatalogSource", "applyCatalogWrite", "continueCatalogWrite", "installCatalogReload", "publishCatalogWrite", "resolveCatalogWrite", "applyCatalogActivation", "prepareCatalogActivation", "ActivateCatalogEntry", "resolveCatalogActivation", "installCatalogActivation"}, v.Sel.Name) {
						r.Violations = append(r.Violations, "snapshot captures execution capability: "+key+":"+v.Sel.Name)
					}
					if slices.Contains([]string{"commandJobRefs", "scanCommandJobs", "commandJobFor", "BindCancellation", "TaskCandidates", "PageCancellationTarget", "taskCancelGuard", "taskCancelFact", "beginTaskCancel", "applyTaskCancel", "RebindCatalogSource", "resolveCatalogSourceLifecycle", "catalogSourceTaskGuard", "applyCatalogSource", "acceptCatalogSource", "publishCatalogSourceBinding", "prepareCatalogSourcePanel", "installCatalogSource", "coordinateCatalogSource", "startCatalogReload", "beginCatalogReloadReading", "coordinateCatalogReload", "resolveCatalogSource", "catalogSourceOwnersValid", "catalogSourcePageKey", "catalogReloadTaskTarget", "trackCatalogReloadTask", "loadDirectoryTree", "catalogWriteTaskGuard", "applyCatalogWrite", "continueCatalogWrite", "catalogReloadTargetValid", "installCatalogReload", "cloneCatalogPageReading", "coordinateCatalogWrite", "settleCatalogReloads", "loadTag", "catalogExecutor", "publishCatalogWrite", "catalogWriteValid", "resolveCatalogWrite", "observeCatalogActivationSteering", "rememberCommandExecution", "prepareCatalogActivation", "ActivateCatalogEntry", "resolveCatalogActivation", "catalogActivationValid", "applyCatalogActivation", "installCatalogActivation", "newRepositorySession", "coordinateCatalogActivation", "finishCatalogActivation", "cloneCatalogReading", "captureSessionState", "captureSessions", "prepareCatalogClosingSnapshot", "persistCatalogClosingSnapshot", "installCatalogClosingSnapshot", "releaseCatalogClosedSessions", "prepareCatalogClosure", "validateCatalogClosure", "applyCatalogClosure", "catalogClosureTargets"}, v.Sel.Name) {
						restrictedSnapshotUses[v.Sel.Name] = true
					}
					if fn.Name.Name == "workspaceSnapshot" && rendered(fset, v) == "a.keyboard" {
						r.Violations = append(r.Violations, "snapshot saves unconsumed focus request: "+key)
					}
					if alias, ok := v.X.(*ast.Ident); ok && uiAliases[alias.Name] && (v.Sel.Name == "Context" || v.Sel.Name == "Menu" || v.Sel.Name == "InputEvent") {
						boundary = "interaction"
					}
				case *ast.CallExpr:
					called := callName(v.Fun)
					if strings.HasSuffix(called, ".openConfigured") && (len(v.Args) != 3 || v.Ellipsis.IsValid() || nodePublicationText(v.Args[0]) == "nil") {
						r.Violations = append(r.Violations, "retired catalog open mode call: "+key)
					}
					if fn.Name.Name == "sshOpenView" && called == "a.stopSSHWindow" || fn.Name.Name == "catalogFrame" && strings.HasSuffix(called, ".Stop") {
						r.Violations = append(r.Violations, "paint cancels business task: "+key)
					}
					parts := strings.Split(called, ".")
					if retiredOpeners[parts[len(parts)-1]] {
						r.Violations = append(r.Violations, "retired panel opener call: "+key+":"+called)
					}
					if snapshotInstaller {
						name := callName(v.Fun)
						for _, command := range []string{"ExecuteUICommand", "executeUICommand", "invokeCommand", "invokeRawCommand", "userOperation", "applyUICommand", "publishCatalogWrite", "resolveCatalogWrite", "applyCatalogActivation", "prepareCatalogActivation", "ActivateCatalogEntry", "resolveCatalogActivation", "installCatalogActivation"} {
							if strings.HasSuffix(name, "."+command) || name == command {
								r.Violations = append(r.Violations, "snapshot submits command instead of installing state: "+key+":"+name)
							}
						}
					}
					calls[callName(v.Fun)] = true
					if sel, ok := v.Fun.(*ast.SelectorExpr); ok && eventMethods[sel.Sel.Name] {
						boundary = "interaction"
					}
					if fn.Name.Name == "readingFindPanel" || fn.Name.Name == "readingGoToLinePanel" || fn.Name.Name == "readingField" {
						if sel, ok := v.Fun.(*ast.SelectorExpr); ok {
							if receiver, ok := sel.X.(*ast.Ident); ok && (receiver.Name == "f" || receiver.Name == "g") {
								switch sel.Sel.Name {
								case "Next", "Previous", "Close", "QueryInput", "Input", "SelectAll", "Go":
									r.Violations = append(r.Violations, "direct reader action outside command: "+key+":"+sel.Sel.Name)
								}
							}
						}
					}
				case *ast.KeyValueExpr:
					// Native menu callback factories may have no ui.Context
					// argument at all. Keep those in the interaction review too.
					if key, ok := v.Key.(*ast.Ident); ok && (key.Name == "Click" || key.Name == "OnInput" || key.Name == "OnSubmit") {
						boundary = "interaction"
					}
				case *ast.AssignStmt:
					for _, lhs := range v.Lhs {
						expr := rendered(fset, lhs)

						for _, blocked := range forbiddenViewWrites(fn.Name.Name) {
							if expr == blocked {
								r.Violations = append(r.Violations, "direct semantic write outside command: "+key+":"+expr)
							}
						}
						switch lhs.(type) {
						case *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr:
							writes[rendered(fset, lhs)] = true
						}
					}
				case *ast.IncDecStmt:
					writes[rendered(fset, v.X)] = true
				case *ast.UnaryExpr:
					if v.Op == token.AND {
						expr := rendered(fset, v.X)
						for _, blocked := range forbiddenViewWrites(fn.Name.Name) {
							if expr == blocked {
								r.Violations = append(r.Violations, "live semantic binding outside command: "+key+":"+expr)
							}
						}
					}
				}
				return true
			})
			if boundary == "interaction" {
				for name := range restrictedSnapshotUses {
					r.Violations = append(r.Violations, "UI receives internal snapshot capability: "+key+":"+name)
				}
			}
			if application(rel) && (snapshotInstaller || boundary == "interaction" || !titlebarExecutionOwner(rel, fn.Name.Name)) {
				for name := range titlebarUses {
					r.Violations = append(r.Violations, "outside execution captures titlebar writing authority: "+key+":"+name)
				}
			}
			if application(rel) {
				for name := range taskSettlementUses {
					if snapshotInstaller || boundary == "interaction" || !taskSettlementOwner(rel, fn.Name.Name, key, name) {
						r.Violations = append(r.Violations, "outside task owner captures settlement authority: "+key+":"+name)
					}
				}
			}
			f := Function{Key: key, Line: fset.Position(fn.Pos()).Line, Boundary: boundary, Calls: sorted(calls), Writes: sorted(writes), Commands: literals}
			if f.NeedsReview() {
				if f.Digest, err = Digest(fset, fn); err != nil {
					return r, err
				}
			}
			r.Functions = append(r.Functions, f)
		}
	}
	registry.resolve(&r)
	slices.SortFunc(r.Functions, func(a, b Function) int { return strings.Compare(a.Key, b.Key) })
	slices.SortFunc(r.Commands, func(a, b Command) int { return strings.Compare(a.ID, b.ID) })
	for i := range r.Functions {
		used := map[string]bool{}
		// Literal IDs help locate an entry. They are not proof that every
		// branch uses a command. Resolve them after the last declaration.
		for _, id := range r.Functions[i].Commands {
			if registry.ids[id] {
				used[id] = true
			}
		}
		r.Functions[i].Commands = sorted(used)
	}
	if hasNavigationImport {
		if err := checkAppRosters(&r, root); err != nil {
			return r, fmt.Errorf("check workspace navigation: %w", err)
		}
	}
	return r, nil
}

func taskSettlementCapability(name string) bool {
	return slices.Contains([]string{"runTask", "completeTask", "applyTaskResult", "ApplyTaskResult", "RunRead", "taskWithOptions", "taskNamedCancellationCleanup", "SettleCanceledTransaction"}, name)
}
func taskReadScheduler(rel, name string) bool {
	return rel == "internal/app/file_selection_execution.go" && name == "BeginFile" || rel == "internal/app/external_pages.go" && name == "maintainExternalReads" || rel == pageReadFile && name == "start" || rel == "internal/app/app.go" && name == "localTask" ||
		rel == "internal/app/repository_snapshot_read.go" && name == "readRepositorySnapshot" ||
		rel == "internal/app/sidebar_reference_read.go" && name == "maintainSidebarReferenceReads" ||
		rel == "internal/app/directory_derived_read.go" && name == "maintainDirectoryReads" ||
		rel == "internal/app/comparison_pages.go" && name == "maintainComparisonHistoryRead" ||
		rel == "internal/app/catalog_reload_commands.go" && name == "startCatalogReload" ||
		rel == "internal/app/catalog_source_execution.go" && name == "applyCatalogSource" ||
		rel == "internal/app/catalog_write_commands.go" && name == "applyCatalogWrite"
}
func taskSettlementOwner(rel, name, key, capability string) bool {
	if capability == "RunRead" || capability == "ApplyTaskResult" {
		return rel == "internal/cmdexec/task_result.go" && name == capability ||
			capability == "RunRead" && key == "internal/app/app.go:*App.runTask" ||
			capability == "ApplyTaskResult" && key == "internal/app/task_completion.go:*App.completeTask"
	}
	if rel == "internal/app/cli_ui_show.go" && name == "applyCLIShow" {
		return capability == "runTask"
	}
	if rel == "internal/cmdkernel/facts.go" && name == "AllowsTask" {
		return capability == "SettleCanceledTransaction"
	}
	if rel == "internal/app/task_completion.go" {
		return name == "completeTask"
	}
	if rel == "internal/cmdexec/task_result.go" {
		return (name == "ApplyTaskResult" || name == "TaskPolicyRejection") && capability == "SettleCanceledTransaction"
	}
	if rel == "internal/app/app.go" {
		return slices.Contains([]string{"runTask", "taskWithOptions", "taskWithExecutor", "localTask", "taskRepo"}, name)
	}
	if key == "internal/app/feature_work.go:*App.runWork" {
		return true
	}
	if capability != "runTask" {
		return false
	}
	return taskReadScheduler(rel, name)
}

func titlebarWriteCapability(name string) bool { return name == "coordinateToolbarUse" }
func titlebarExecutionOwner(rel, name string) bool {
	return rel == "internal/app/toolbar_use.go" || rel == "internal/app/panel_coordination.go" && name == "coordinateCommittedPanels"
}

func LoadPolicy(path string) (Policy, error) {
	var p Policy
	b, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	err = d.Decode(&p)
	if err == nil {
		var extra any
		if trailing := d.Decode(&extra); trailing != io.EOF {
			err = fmt.Errorf("review manifest has trailing JSON")
		}
	}
	return p, err
}

// Check never blesses a new source snapshot. Reviewers must assign a reason and
// update only the affected entry after checking routing and state contracts.
func Check(r Report, p Policy) []string {
	issues := slices.Clone(r.Violations)
	if p.Version != 1 || r.Version != 1 {
		return []string{"unsupported audit version"}
	}
	seen := map[string]bool{}
	kinds := map[string]bool{"command-entry": true, "component": true, "lifecycle": true, "mixed": true, "execution": true}
	for _, f := range r.Functions {
		if !f.NeedsReview() {
			continue
		}
		seen[f.Key] = true
		v, ok := p.Functions[f.Key]
		if !ok || v.Digest != f.Digest || !kinds[v.Kind] || strings.TrimSpace(v.Reason) == "" {
			issues = append(issues, "unreviewed/changed boundary: "+f.Key)
		}
	}
	for key := range p.Functions {
		if !seen[key] {
			issues = append(issues, "stale boundary review: "+key)
		}
	}
	seen = map[string]bool{}
	routes := map[string]bool{"dedicated": true, "query": true}
	for _, c := range r.Commands {
		seen[c.ID] = true
		v, ok := p.Commands[c.ID]
		if !ok || !routes[v.Route] || strings.TrimSpace(v.Reason) == "" || v.Handler != c.Handler || v.Admission != c.Admission || v.Undo != c.Undo || v.Availability != c.Availability || v.State != c.State || v.Result != c.Result {
			issues = append(issues, "unreviewed command route: "+c.ID)
		}
		if c.Handler != "" {
			expected := "dedicated"
			if c.State == "observation" {
				expected = "query"
			}
			if v.Route != expected {
				issues = append(issues, "registered handler and reviewed route disagree: "+c.ID)
			}
		}
	}
	for id := range p.Commands {
		if !seen[id] {
			issues = append(issues, "stale command review: "+id)
		}
	}
	slices.Sort(issues)
	return issues
}

// Structural regressions for the audited B1-B6 seams cannot be approved merely
// by refreshing function hashes. New UI still needs the broader review gate.
func forbiddenViewWrites(name string) []string {
	switch name {
	case "view", "workspace", "detailContentView":
		return []string{"a.prefs.Sidebar", "a.prefs.History", "a.prefs.Files"}
	case "matchesView":
		return []string{"v.split"}
	case "searchRecordsButton":
		return []string{"panel.open", "p.searchPanel"}
	case "mermaidViewWithCopier":
		return []string{"state.mode"}
	}
	return nil
}
