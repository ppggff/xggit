package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// sharedUses names the packages that features and the application share, and
// everything each may use from other packages; nil is all of a package.
var sharedUses = map[string]map[string][]string{
	"historyorder": {},
	// The palette and the sequence planner share the shape of a command, never its executor.
	"commandjson":   {"bytes": {"Clone", "IndexByte", "TrimSpace"}, "encoding/json": {"RawMessage", "Unmarshal", "Valid"}, "fmt": {"Errorf"}, "unicode/utf8": {"Valid"}},
	"commandschema": {"xggit/internal/commandjson": {"Object"}, "bytes": {"Equal", "NewReader", "TrimSpace"}, "encoding/json": {"Delim", "Marshal", "NewDecoder", "RawMessage", "Unmarshal"}, "fmt": {"Errorf", "Sprintf"}, "io": {"EOF"}, "slices": nil, "strings": nil, "unicode": nil, "unicode/utf8": nil},
	// It may say what would run Git for a source, but not run it.
	"sourceaccess": {"crypto/sha256": {"Sum256"}, "encoding/json": {"Marshal"}, "fmt": {"Errorf", "Sprintf"}, "xggit/internal/gitread": {"SSHConfig", "Executor"}, "xggit/internal/repocatalog": nil},
	"rowset":       {"cmp": nil, "iter": nil, "maps": nil, "slices": nil},
	"viewstate":    {"math": nil},
	"tablecolumns": {"fmt": {"Errorf"}, "maps": nil, "slices": nil, "strconv": nil},
	"refname":      {"cmp": nil, "path/filepath": {"Base"}, "slices": nil, "strings": nil, "xggit/internal/gitread": {"Ref", "Worktree"}},
	"searchterm": {"fmt": {"Errorf", "Sprintf"}, "regexp": nil, "regexp/syntax": nil, "strconv": nil, "strings": nil, "unicode": nil,
		"xggit/internal/gitread": {"DecodeTerms", "HistoryTerm", "ValidateTerms"}, "xggit/internal/workspacesnapshot": {"AppListFind"}},
	// It reads one file for a page through the reader it is given, and keeps what it read.
	"filecontent": {"bytes": nil, "container/list": nil, "context": {"CancelFunc", "Canceled", "Context", "WithCancel", "WithTimeout", "WithValue", "WithoutCancel"}, "errors": {"Is"}, "fmt": {"Errorf", "Sprintf"}, "path/filepath": {"Ext"}, "slices": nil, "strings": nil, "sync": {"Mutex"}, "time": {"Minute"}, "unicode/utf8": nil,
		"github.com/egoist/mygo/ui/editor": {"FilePatch", "NewBuffer", "PatchHunk"}, "github.com/egoist/mygo/ui/markdown/parser": nil,
		"xggit/internal/detailread":    {"FileRequest", "FileSource", "Payload", "ReadFile", "Select", "Selection", "SelectionResult"},
		"xggit/internal/diagnostic":    {"Default"},
		"xggit/internal/filebodyview":  {"DocumentValues", "NewDocument"},
		"xggit/internal/filereading":   {"Model", "New"},
		"xggit/internal/gitread":       {"Binding", "BindingFromContext", "ClassifyDiagnosticError", "Comparison", "ErrObjectUnavailable", "File", "LineStats", "MergeChanges", "PendingMerge", "Repo", "SubmoduleInfo"},
		"xggit/internal/historyread":   {"FixedRevision"},
		"xggit/internal/patchread":     {"Parse"},
		"xggit/internal/previewexec":   {"ImageExtension", "RenderImageData"},
		"xggit/internal/previewrender": {"Renderer"},
		"xggit/internal/readtarget":    {"Mutable", "MutableComparison"},
		"xggit/internal/stdreader":     {"DiffHunkRange"},
	},
}

// sharedPackage returns the name of the shared package that rel is in.
func sharedPackage(rel string) string {
	name, _, nested := strings.Cut(strings.TrimPrefix(rel, "internal/"), "/")
	if _, ok := sharedUses[name]; ok && nested {
		return name
	}
	return ""
}

// valueRules reports the packages and files that hold saved values and the
// rules for them, which features and the application share. Each function in
// them is reviewed, as it was while the application had it.
func valueRules(rel string) bool {
	return strings.HasPrefix(rel, "internal/preferences/") || strings.HasPrefix(rel, "internal/bookmark/") ||
		sharedPackage(rel) != "" || rel == "internal/avatar/settings.go" || rel == "internal/preferencefile/file.go"
}

// valueRulesSource keeps them to values: they cannot reach files, programs,
// the application or what is drawn.
func valueRulesSource(r *Report, rel string, file *ast.File) {
	if rel == "internal/preferencefile/file.go" {
		sharedSource(r, rel, file, map[string][]string{
			"encoding/json": {"MarshalIndent"}, "xggit/internal/bookmark": {"Bookmark"}, "xggit/internal/gitread": {"SSHConfig"},
			"xggit/internal/preferences": {"Values", "ControlValues", "ProgramValues", "ReadingValues", "UpdateValues"},
			"xggit/internal/themeedit":   {"Definition"}, "xggit/internal/typeface": {"Set"},
		})
		return
	}
	if rel == "internal/preferences/bindings.go" {
		sharedSource(r, rel, file, map[string][]string{
			"xggit/internal/workspacesnapshot": {"AppTextSettings", "AppDisplaySettings", "AppOptIns", "AppDraftControls"},
		})
		return
	}
	if rel == "internal/preferencefile/load.go" {
		sharedSource(r, rel, file, map[string][]string{"encoding/json": {"Unmarshal"}, "os": {"Getenv", "ReadFile", "UserConfigDir"}, "path/filepath": {"Join"}, "slices": {"Clone"}, "xggit/internal/bookmark": {"Bookmark"}, "xggit/internal/preferences": {"Defaults"}})
		return
	}
	if !valueRules(rel) {
		return
	}
	if name := sharedPackage(rel); name != "" {
		sharedSource(r, rel, file, sharedUses[name])
		return
	}
	allowed := []string{"maps", "path/filepath", "slices", "strings"}
	for _, name := range []string{"avatar", "diagnostic", "diffreading", "historyview", "titlebar", "typeface", "updatecheck"} {
		allowed = append(allowed, "xggit/internal/"+name)
	}
	for _, imp := range file.Imports {
		if imp.Name != nil || !slices.Contains(allowed, literal(imp.Path)) {
			r.Violations = append(r.Violations, "value rules import authority: "+rel+":"+literal(imp.Path))
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && nodePublicationText(sel.X) == "filepath" && sel.Sel.Name != "IsAbs" {
			r.Violations = append(r.Violations, "value rules read the disk: "+rel+":"+sel.Sel.Name)
		}
		return true
	})
}

// sharedSource keeps a shared package to what sharedUses names. It cannot start
// work of its own or hold what every page would see.
func sharedSource(r *Report, rel string, file *ast.File, allowed map[string][]string) {
	names := map[string][]string{}
	for _, imp := range file.Imports {
		path := literal(imp.Path)
		uses, ok := allowed[path]
		if imp.Name != nil || !ok {
			r.Violations = append(r.Violations, "value rules import authority: "+rel+":"+path)
		}
		if uses != nil {
			names[path[strings.LastIndex(path, "/")+1:]] = uses
		}
	}
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR && !blankOnly(gen) {
			r.Violations = append(r.Violations, "shared package declares a mutable global: "+rel)
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.GoStmt:
			// The cache reads a file once for everyone who waits for it.
			if rel == "internal/filecontent/cache.go" {
				break
			}
			r.Violations = append(r.Violations, "shared package starts work of its own: "+rel)
		case *ast.SelectorExpr:
			if uses, ok := names[nodePublicationText(x.X)]; ok && !slices.Contains(uses, x.Sel.Name) {
				r.Violations = append(r.Violations, "shared package reaches past its values: "+rel+":"+x.Sel.Name)
			}
		}
		return true
	})
}

// blankOnly reports whether a declaration only states what a type satisfies.
func blankOnly(gen *ast.GenDecl) bool {
	return !slices.ContainsFunc(gen.Specs, func(spec ast.Spec) bool {
		return slices.ContainsFunc(spec.(*ast.ValueSpec).Names, func(id *ast.Ident) bool { return id.Name != "_" })
	})
}
