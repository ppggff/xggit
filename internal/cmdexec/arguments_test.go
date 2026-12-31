package cmdexec

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func TestCommandArgumentEncodingPreservesEveryField(t *testing.T) {
	var args legacyWireSample
	value := reflect.ValueOf(&args).Elem()
	for i := 0; i < value.NumField(); i++ {
		field := value.Field(i)
		if value.Type().Field(i).Tag.Get("json") == "-" {
			continue
		}
		switch field.Kind() {
		case reflect.String:
			field.SetString("field<&>\u2028\xff")
		case reflect.Pointer:
			field.Set(reflect.New(field.Type().Elem()))
		case reflect.Slice:
			field.Set(reflect.MakeSlice(field.Type(), 1, 1))
		default:
			t.Fatal("new field needs a sample", value.Type().Field(i).Name)
		}
	}
	args.DomainRaw = json.RawMessage(`{"private":true}`)
	args.Present = map[string]bool{"line": true}
	for _, line := range []string{"42", ""} {
		args.Line = line
		wire, err := json.Marshal(&args)
		if err != nil {
			t.Fatal(err)
		}
		keyInput, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		if line == "" {
			wire, err = json.Marshal(struct {
				legacyWireSample
				Line string `json:"line"`
			}{legacyWireSample: args})
			if err != nil {
				t.Fatal(err)
			}
		}
		data, key := EncodeControlArgs(args)
		if !bytes.Equal(data, wire) || !bytes.Equal(EncodeArgs(args), wire) || key != fmt.Sprintf("%x", sha256.Sum256(keyInput)) {
			t.Fatal("typed command and control differ from the original encoding")
		}
	}
	argsBuffers := argumentPool[legacyWireSample]()
	buf := argsBuffers.Get().(*legacyWireSample)
	if !reflect.ValueOf(*buf).IsZero() {
		t.Fatal("argument pool retained a request")
	}
	argsBuffers.Put(buf)
}

// Frozen sample for byte-for-byte comparison with the old encoder. Never
// used to construct an application command or shared with other packages.
type legacyWireSample struct {
	DomainRaw       json.RawMessage   `json:"-"`
	TreeChanges     []DirectoryChange `json:"treeChanges,omitempty"`
	ColumnOrder     []string          `json:"columnOrder,omitempty"`
	ColumnWidths    []ColumnWidth     `json:"columnWidths,omitempty"`
	Folds           string            `json:"folds,omitempty"`
	TaskToken       string            `json:"taskToken,omitempty"`
	Run             string            `json:"run,omitempty"`
	ContentRead     *bool             `json:"contentRead,omitempty"`
	Input           string            `json:"input,omitempty"`
	Step            string            `json:"step,omitempty"`
	Binding         string            `json:"binding,omitempty"`
	Fields          []FormField       `json:"fields,omitempty"`
	Format          string            `json:"format,omitempty"`
	FoldersFirst    *bool             `json:"foldersFirst,omitempty"`
	StarredFirst    *bool             `json:"starredFirst,omitempty"`
	Reset           *bool             `json:"reset,omitempty"`
	Columns         string            `json:"columns,omitempty"`
	WrapEditor      string            `json:"wrapEditor,omitempty"`
	Wrap            *bool             `json:"wrap,omitempty"`
	Value           string            `json:"value,omitempty"`
	OnlyFile        *bool             `json:"onlyFile,omitempty"`
	Follow          *bool             `json:"follow,omitempty"`
	Reveal          *bool             `json:"reveal,omitempty"`
	Side            string            `json:"side,omitempty"`
	Part            string            `json:"part,omitempty"`
	Parent          string            `json:"parent,omitempty"`
	IgnoreSpace     *bool             `json:"ignoreSpace,omitempty"`
	Job             string            `json:"job,omitempty"`
	Generation      string            `json:"generation,omitempty"`
	Recursive       *bool             `json:"recursive,omitempty"`
	Worktree        string            `json:"worktree,omitempty"`
	Commits         []string          `json:"commits,omitempty"`
	Ranges          []SelectionRange  `json:"ranges,omitempty"`
	First           string            `json:"first,omitempty"`
	Last            string            `json:"last,omitempty"`
	Cursor          string            `json:"cursor,omitempty"`
	ProjectionToken string            `json:"projectionToken,omitempty"`
	SelectionToken  string            `json:"selectionToken,omitempty"`
	Count           string            `json:"count,omitempty"`
	Source          string            `json:"source,omitempty"`
	Result          string            `json:"result,omitempty"`
	Level           string            `json:"level,omitempty"`
	Operation       string            `json:"operation,omitempty"`
	Task            string            `json:"task,omitempty"`
	Action          string            `json:"action,omitempty"`
	Section         string            `json:"section,omitempty"`
	Scope           string            `json:"scope,omitempty"`
	Enabled         *bool             `json:"enabled,omitempty"`
	CaseSensitive   *bool             `json:"caseSensitive,omitempty"`
	WholeWord       *bool             `json:"wholeWord,omitempty"`
	InSelection     *bool             `json:"inSelection,omitempty"`
	Connection      string            `json:"connection,omitempty"`
	Execution       string            `json:"execution,omitempty"`
	Favorite        *bool             `json:"favorite,omitempty"`
	Open            *bool             `json:"open,omitempty"`
	Sort            string            `json:"sort,omitempty"`
	Present         map[string]bool   `json:"-"`
	Line            string            `json:"line,omitempty"`
	Mode            string            `json:"mode,omitempty"`
	ModifiedOnly    *bool             `json:"modifiedOnly,omitempty"`
	Group           string            `json:"group,omitempty"`
	Name            string            `json:"name,omitempty"`
	Role            string            `json:"role,omitempty"`
	Color           string            `json:"color,omitempty"`
	Host            string            `json:"host,omitempty"`
	User            string            `json:"user,omitempty"`
	Port            string            `json:"port,omitempty"`
	Git             string            `json:"git,omitempty"`
	Python          string            `json:"python,omitempty"`
	Adapter         string            `json:"adapter,omitempty"`
	Executable      *string           `json:"executable,omitempty"`
	Context         string            `json:"context,omitempty"`
	Category        string            `json:"category,omitempty"`
	Region          string            `json:"region,omitempty"`
	Edge            string            `json:"edge,omitempty"`
	Direction       string            `json:"direction,omitempty"`
	TabWidth        string            `json:"tabWidth,omitempty"`
	Whitespace      *bool             `json:"whitespace,omitempty"`
	RequestID       string            `json:"requestId,omitempty"`
	Repository      string            `json:"repository,omitempty"`
	Page            string            `json:"page,omitempty"`
	Target          string            `json:"target,omitempty"`
	Join            string            `json:"join,omitempty"`
	Path            string            `json:"path,omitempty"`
	Revision        string            `json:"revision,omitempty"`
	Kind            string            `json:"kind,omitempty"`
	Query           *string           `json:"query,omitempty"`
	Panel           string            `json:"panel,omitempty"`
	Tree            string            `json:"tree,omitempty"`
	Visible         *bool             `json:"visible,omitempty"`
	Expanded        *bool             `json:"expanded,omitempty"`
	Regexp          *bool             `json:"regexp,omitempty"`
	Since           string            `json:"since,omitempty"`
	Until           string            `json:"until,omitempty"`
}

func (legacyWireSample) commandPayload()       {}
func (v legacyWireSample) SendEmptyLine() bool { return v.Line == "" && v.Present["line"] }

// Direct command admission may reject a bad row before the typed decoder.
// Exercise the decoder too, including handoffs with a reusable destination.
func TestFormFieldDecodeRequiresDistinctTextFieldsAndIsAtomic(t *testing.T) {
	original := FormField{Name: "original", Value: "unsent"}
	field := original
	for _, tc := range []struct{ raw, why string }{
		{`[1]`, "命令参数必须是对象"},
		{`{"value":"draft"}`, "参数草稿需要 name 和 value"},
		{`{"name":"a","value":"x","\u0076alue":"override"}`, "重复的 JSON 字段：value"},
		{`{"name":false,"value":null}`, "参数草稿需要文字：name"},
		{`{"name":"edited","value":null}`, "参数草稿需要文字：value"},
		{`{"name":"edited","value":3}`, "参数草稿需要文字：value"},
	} {
		if err := json.Unmarshal([]byte(tc.raw), &field); err == nil || err.Error() != tc.why || field != original {
			t.Fatal(tc, err, field)
		}
	}
	if err := json.Unmarshal([]byte(`{"value":"","name":"clear"}`), &field); err != nil || field != (FormField{Name: "clear"}) {
		t.Fatal(field, err)
	}
}
