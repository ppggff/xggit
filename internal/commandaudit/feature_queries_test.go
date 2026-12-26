package commandaudit

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"xggit/internal/appsource"
)

func TestQueriesOnlyRead(t *testing.T) {
	refused := []string{
		`h.Store().Clear(); return nil, nil`,
		`h.Open(); return nil, nil`,
		`return h, nil`,
		`return h.Store(), nil`,
		`s := h.Store(); return s, nil`,
		`keep(h); return nil, nil`,
		`f := h.Store().ReceiptSnapshot; _ = f; return nil, nil`,
		`return func() { h.Open() }, nil`,
		`go h.Store(); return nil, nil`,
		`defer h.Store(); return nil, nil`,
		`v, _ := h.Store().ReceiptSnapshot(""); v.Count = 1; return v, nil`,
		`v, _ := h.Store().ReceiptSnapshot(""); v.Count++; return v, nil`,
		`last = args.Target; return nil, nil`,
		`return last, nil`,
	}
	allowed := []string{
		`if v, ok := h.Store().ReceiptSnapshot(args.Target); ok { return Answer{args.Target, v.Summary(), v}, nil }; return nil, &Failure{Message: "gone"}`,
		`return len(args.Target), nil`,
		`return string(args.Target), nil`,
	}
	source := &strings.Builder{}
	source.WriteString(`package operations
import ("xggit/internal/feature"; "xggit/internal/operation")
type Host interface { Store() *operation.Store; Open() }
type Args struct { Target string }
type Answer struct { Target string; Summary int; History *operation.ReceiptHistory }
type Failure struct { Message string }
var last string
func keep(h Host) {}
func change(h Host, args Args) (any, *Failure) { h.Open(); return h, nil }
var _ = feature.NewCommand(1, change)
`)
	for i, body := range slices.Concat(refused, allowed) {
		fmt.Fprintf(source, "var _ = feature.NewQuery(1, case%d)\nfunc case%d(h Host, args Args) (any, *Failure) { %s }\n", i, i, body)
	}
	hidden := []string{
		`feature.NewQuery(1, variable)`,
		`feature.NewQuery(1, func(h Host, args Args) (any, *Failure) { return nil, nil })`,
		`func() int { answer := change; return feature.NewQuery(1, answer) }()`,
	}
	source.WriteString("var variable = change\n")
	first := strings.Count(source.String(), "\n") + 1
	for _, query := range hidden {
		fmt.Fprintf(source, "var _ = %s\n", query)
	}
	root := t.TempDir()
	for file, text := range map[string]string{
		"go.mod":                                    "module xggit\n\ngo 1.27\n",
		"internal/app/app.go":                       "package app\n",
		"internal/operation/store.go":               "package operation\ntype Store struct{}\ntype ReceiptHistory struct{ Count int }\nfunc (s *Store) ReceiptSnapshot(string) (*ReceiptHistory, bool) { return nil, false }\nfunc (s *Store) Clear() {}\nfunc (h *ReceiptHistory) Summary() int { return 0 }\n",
		"internal/feature/feature.go":               "package feature\nfunc NewQuery[H, A, E any](d int, answer func(H, A) (any, E)) int { return 0 }\nfunc NewCommand[H, A, E any](d int, prepare func(H, A) (any, E)) int { return 0 }\n",
		"internal/feature/operations/operations.go": source.String(),
		"internal/feature/cli/queries.go": `package cli
 import "xggit/internal/feature"
 type Host interface{Before() any; Specifications() any; Result(string)(int,bool); Status() int; Context(int) int; Coordinate(); Inputs() int}
 type ContextArgs struct{}
 func(ContextArgs) request()(int,bool){return 1,true}
 func observe(h Host,a ContextArgs)(any,error){ n,_:=a.request(); v,_:=h.Result("1");return []any{h.Before(),h.Specifications(),v,h.Status(),h.Context(n)},nil }
 func prepare(h Host,a int)(any,error){return h.Inputs(),nil}
 func execute(h Host,a int)(any,error){h.Coordinate();return nil,nil}
 func lend(h Host,a int)(any,error){return h.Context,nil}
 var _=feature.NewQuery(1,observe)
 var _=feature.NewQuery(2,prepare)
 var _=feature.NewQuery(3,execute)
 var _=feature.NewQuery(4,lend)`,
		"internal/feature/discussion/queries.go": `package discussion
 import "xggit/internal/feature"
 type Host interface{Lookup() Observation; Resources() int; Coordinate()}
 type Observation struct{}
 func (Observation)Answer()int{return 1}
 func read(h Host,a int)(any,error){return h.Lookup().Answer(),nil}
 func store(h Host,a int)(any,error){return h.Resources(),nil}
 func write(h Host,a int)(any,error){h.Coordinate();return nil,nil}
 var _=feature.NewQuery(1,read)
 var _=feature.NewQuery(2,store)
 var _=feature.NewQuery(3,write)`,
	} {
		path := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	packages, err := appsource.LoadOwned(root)
	if err != nil {
		t.Fatal(err)
	}
	var r Report
	checkFeatureQueries(&r, packages)
	issues := strings.Join(r.Violations, "\n") + "\n"
	for i, body := range refused {
		if !strings.Contains(issues, fmt.Sprintf(":case%d\n", i)) {
			t.Error("accepted", body)
		}
	}
	for i, body := range allowed {
		if strings.Contains(issues, fmt.Sprintf(":case%d\n", len(refused)+i)) {
			t.Error("refused", body)
		}
	}
	for i, query := range hidden {
		if !strings.Contains(issues, fmt.Sprintf("operations.go:%d\n", first+i)) {
			t.Error("accepted", query)
		}
	}
	if strings.Contains(issues, ":observe\n") || !strings.Contains(issues, ":prepare\n") || !strings.Contains(issues, ":execute\n") || !strings.Contains(issues, ":lend\n") {
		t.Fatal("CLI queries must see observations only", issues)
	}
	if strings.Contains(issues, ":read\n") || !strings.Contains(issues, ":store\n") || !strings.Contains(issues, ":write\n") {
		t.Fatal("discussion queries must see observations only", issues)
	}
	if strings.Contains(issues, ":change\n") {
		t.Error("judged a command that is not a query")
	}
}
