package cmdexec

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"

	"xggit/internal/cmdkernel"
)

// Args are the parameters commands accept. Present names those the caller gave.
type Args struct {
	DomainRaw       json.RawMessage   `json:"-"`
	AutomaticUpdate bool              `json:"-"`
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

type FormField struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func (f *FormField) UnmarshalJSON(raw []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	if len(fields) != 2 || fields["name"] == nil || fields["value"] == nil {
		return fmt.Errorf("参数草稿需要 name 和 value")
	}
	for key, out := range map[string]*string{"name": &f.Name, "value": &f.Value} {
		v := fields[key]
		if bytes.Equal(bytes.TrimSpace(v), []byte("null")) || json.Unmarshal(v, out) != nil {
			return fmt.Errorf("参数草稿需要文字：%s", key)
		}
	}
	return nil
}

type ColumnWidth struct {
	ID    string `json:"id"`
	Width string `json:"width"`
}

type SelectionRange struct {
	First     string `json:"first"`
	Last      string `json:"last"`
	Operation string `json:"operation"`
}

type DirectoryChange struct {
	Target    string `json:"target"`
	Expanded  bool   `json:"expanded"`
	Recursive bool   `json:"recursive,omitempty"`
}

func Bool(v bool) *bool     { return &v }
func Text(v string) *string { return &v }

// Only the struct storage is pooled. Callers own the encoded JSON.
type argsBuffer struct {
	Args
	Line string `json:"line"`
}

var argsBuffers = sync.Pool{New: func() any { return new(argsBuffer) }}

// EncodeArgs returns the JSON form of v. The caller owns it.
func EncodeArgs(v Args) json.RawMessage {
	data, _ := encodeArgs(v, false)
	return data
}

// EncodeControlArgs also returns a key that identifies the arguments.
func EncodeControlArgs(v Args) (json.RawMessage, string) {
	return encodeArgs(v, true)
}

func encodeArgs(v Args, control bool) (json.RawMessage, string) {
	buf := argsBuffers.Get().(*argsBuffer)
	buf.Args = v
	var data []byte
	var key string
	if v.Line == "" && v.Present["line"] {
		// Clearing the mounted Go To field sends an explicit empty line.
		// Control keys still hash the ordinary encoding with line omitted.
		data, _ = json.Marshal(buf)
		if control {
			key = cmdkernel.Key(&buf.Args)
		}
	} else {
		data, _ = json.Marshal(&buf.Args)
		if control {
			sum := sha256.Sum256(data)
			key = hex.EncodeToString(sum[:])
		}
	}
	// Do not retain a page, draft, selection, or connection argument between calls.
	*buf = argsBuffer{}
	argsBuffers.Put(buf)
	return data, key
}
