// Wire examples used by integration tests. Keep the original JSON field order
// even in cases that deliberately submit values rejected by the command.
package app

import (
	"xggit/internal/cmdexec"
)

type tabExample struct {
	cmdexec.Empty
	Worktree        string `json:"worktree,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
	Mode            string `json:"mode,omitempty"`
	Direction       string `json:"direction,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	Target          string `json:"target,omitempty"`
	Path            string `json:"path,omitempty"`
	Revision        string `json:"revision,omitempty"`
	Kind            string `json:"kind,omitempty"`
}

type jobExample struct {
	cmdexec.Empty
	TaskToken       string `json:"taskToken,omitempty"`
	Job             string `json:"job,omitempty"`
	Generation      string `json:"generation,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	Target          string `json:"target,omitempty"`
}

type logExample struct {
	cmdexec.Empty
	ProjectionToken string  `json:"projectionToken,omitempty"`
	Result          string  `json:"result,omitempty"`
	Task            string  `json:"task,omitempty"`
	Scope           string  `json:"scope,omitempty"`
	Mode            string  `json:"mode,omitempty"`
	Target          string  `json:"target,omitempty"`
	Query           *string `json:"query,omitempty"`
	Visible         *bool   `json:"visible,omitempty"`
}

type panelExample struct {
	cmdexec.Empty
	Value           string `json:"value,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
	Mode            string `json:"mode,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	Target          string `json:"target,omitempty"`
	Revision        string `json:"revision,omitempty"`
	Panel           string `json:"panel,omitempty"`
	Visible         *bool  `json:"visible,omitempty"`
	Expanded        *bool  `json:"expanded,omitempty"`
}

type historyExample struct {
	cmdexec.Empty
	OnlyFile   *bool   `json:"onlyFile,omitempty"`
	Follow     *bool   `json:"follow,omitempty"`
	Sort       string  `json:"sort,omitempty"`
	Mode       string  `json:"mode,omitempty"`
	Name       string  `json:"name,omitempty"`
	Direction  string  `json:"direction,omitempty"`
	Repository string  `json:"repository,omitempty"`
	Page       string  `json:"page,omitempty"`
	Target     string  `json:"target,omitempty"`
	Path       string  `json:"path,omitempty"`
	Revision   string  `json:"revision,omitempty"`
	Kind       string  `json:"kind,omitempty"`
	Query      *string `json:"query,omitempty"`
	Regexp     *bool   `json:"regexp,omitempty"`
	Since      string  `json:"since,omitempty"`
	Until      string  `json:"until,omitempty"`
}

type termExample struct {
	cmdexec.Empty
	Scope      string  `json:"scope,omitempty"`
	Mode       string  `json:"mode,omitempty"`
	Direction  string  `json:"direction,omitempty"`
	Repository string  `json:"repository,omitempty"`
	Page       string  `json:"page,omitempty"`
	Target     string  `json:"target,omitempty"`
	Join       string  `json:"join,omitempty"`
	Kind       string  `json:"kind,omitempty"`
	Query      *string `json:"query,omitempty"`
	Regexp     *bool   `json:"regexp,omitempty"`
}

type searchExample struct {
	cmdexec.Empty
	Format          string                   `json:"format,omitempty"`
	Reveal          *bool                    `json:"reveal,omitempty"`
	Ranges          []cmdexec.SelectionRange `json:"ranges,omitempty"`
	Cursor          string                   `json:"cursor,omitempty"`
	ProjectionToken string                   `json:"projectionToken,omitempty"`
	SelectionToken  string                   `json:"selectionToken,omitempty"`
	Line            string                   `json:"line,omitempty"`
	Mode            string                   `json:"mode,omitempty"`
	Direction       string                   `json:"direction,omitempty"`
	Repository      string                   `json:"repository,omitempty"`
	Page            string                   `json:"page,omitempty"`
	Target          string                   `json:"target,omitempty"`
	Path            string                   `json:"path,omitempty"`
	Kind            string                   `json:"kind,omitempty"`
	Query           *string                  `json:"query,omitempty"`
	Regexp          *bool                    `json:"regexp,omitempty"`
}

type refExample struct {
	cmdexec.Empty
	Worktree        string `json:"worktree,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
	Enabled         *bool  `json:"enabled,omitempty"`
	Mode            string `json:"mode,omitempty"`
	Name            string `json:"name,omitempty"`
	Direction       string `json:"direction,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	Target          string `json:"target,omitempty"`
	Path            string `json:"path,omitempty"`
	Kind            string `json:"kind,omitempty"`
}

type preferenceExample struct {
	cmdexec.Empty
	FoldersFirst *bool   `json:"foldersFirst,omitempty"`
	StarredFirst *bool   `json:"starredFirst,omitempty"`
	Reset        *bool   `json:"reset,omitempty"`
	Enabled      *bool   `json:"enabled,omitempty"`
	Sort         string  `json:"sort,omitempty"`
	Mode         string  `json:"mode,omitempty"`
	Group        string  `json:"group,omitempty"`
	Name         string  `json:"name,omitempty"`
	Direction    string  `json:"direction,omitempty"`
	Repository   string  `json:"repository,omitempty"`
	Page         string  `json:"page,omitempty"`
	Target       string  `json:"target,omitempty"`
	Path         string  `json:"path,omitempty"`
	Kind         string  `json:"kind,omitempty"`
	Query        *string `json:"query,omitempty"`
	Panel        string  `json:"panel,omitempty"`
	Visible      *bool   `json:"visible,omitempty"`
}

type treeExample struct {
	cmdexec.Empty
	TreeChanges     []cmdexec.DirectoryChange `json:"treeChanges,omitempty"`
	Recursive       *bool                     `json:"recursive,omitempty"`
	ProjectionToken string                    `json:"projectionToken,omitempty"`
	Mode            string                    `json:"mode,omitempty"`
	Direction       string                    `json:"direction,omitempty"`
	Repository      string                    `json:"repository,omitempty"`
	Page            string                    `json:"page,omitempty"`
	Target          string                    `json:"target,omitempty"`
	Tree            string                    `json:"tree,omitempty"`
	Expanded        *bool                     `json:"expanded,omitempty"`
}

type filesExample struct {
	cmdexec.Empty
	FoldersFirst    *bool   `json:"foldersFirst,omitempty"`
	ProjectionToken string  `json:"projectionToken,omitempty"`
	Scope           string  `json:"scope,omitempty"`
	Sort            string  `json:"sort,omitempty"`
	Mode            string  `json:"mode,omitempty"`
	Repository      string  `json:"repository,omitempty"`
	Page            string  `json:"page,omitempty"`
	Target          string  `json:"target,omitempty"`
	Path            string  `json:"path,omitempty"`
	Revision        string  `json:"revision,omitempty"`
	Query           *string `json:"query,omitempty"`
}

type compareExample struct {
	cmdexec.Empty
	Part        string `json:"part,omitempty"`
	Parent      string `json:"parent,omitempty"`
	IgnoreSpace *bool  `json:"ignoreSpace,omitempty"`
	Scope       string `json:"scope,omitempty"`
	Mode        string `json:"mode,omitempty"`
	Repository  string `json:"repository,omitempty"`
	Page        string `json:"page,omitempty"`
	Target      string `json:"target,omitempty"`
}

type displayExample struct {
	cmdexec.Empty
	Columns    string `json:"columns,omitempty"`
	WrapEditor string `json:"wrapEditor,omitempty"`
	Wrap       *bool  `json:"wrap,omitempty"`
	Value      string `json:"value,omitempty"`
	Side       string `json:"side,omitempty"`
	Scope      string `json:"scope,omitempty"`
	Mode       string `json:"mode,omitempty"`
	Context    string `json:"context,omitempty"`
	Direction  string `json:"direction,omitempty"`
	TabWidth   string `json:"tabWidth,omitempty"`
	Whitespace *bool  `json:"whitespace,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
	Target     string `json:"target,omitempty"`
}

type textExample struct {
	cmdexec.Empty
	Folds           string  `json:"folds,omitempty"`
	ProjectionToken string  `json:"projectionToken,omitempty"`
	Source          string  `json:"source,omitempty"`
	Scope           string  `json:"scope,omitempty"`
	CaseSensitive   *bool   `json:"caseSensitive,omitempty"`
	WholeWord       *bool   `json:"wholeWord,omitempty"`
	InSelection     *bool   `json:"inSelection,omitempty"`
	Line            string  `json:"line,omitempty"`
	Mode            string  `json:"mode,omitempty"`
	Direction       string  `json:"direction,omitempty"`
	Repository      string  `json:"repository,omitempty"`
	Page            string  `json:"page,omitempty"`
	Target          string  `json:"target,omitempty"`
	Query           *string `json:"query,omitempty"`
	Regexp          *bool   `json:"regexp,omitempty"`
}

type sourceExample struct {
	cmdexec.Empty
	ProjectionToken string `json:"projectionToken,omitempty"`
	Open            *bool  `json:"open,omitempty"`
	Name            string `json:"name,omitempty"`
	Host            string `json:"host,omitempty"`
	User            string `json:"user,omitempty"`
	Port            string `json:"port,omitempty"`
	Git             string `json:"git,omitempty"`
	Python          string `json:"python,omitempty"`
	Adapter         string `json:"adapter,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Target          string `json:"target,omitempty"`
	Path            string `json:"path,omitempty"`
	Kind            string `json:"kind,omitempty"`
}

type browseExample struct {
	cmdexec.Empty
	Value           string  `json:"value,omitempty"`
	ProjectionToken string  `json:"projectionToken,omitempty"`
	Sort            string  `json:"sort,omitempty"`
	Mode            string  `json:"mode,omitempty"`
	Category        string  `json:"category,omitempty"`
	Direction       string  `json:"direction,omitempty"`
	Target          string  `json:"target,omitempty"`
	Path            string  `json:"path,omitempty"`
	Revision        string  `json:"revision,omitempty"`
	Kind            string  `json:"kind,omitempty"`
	Query           *string `json:"query,omitempty"`
}

type formExample struct {
	cmdexec.Empty
	Input           string              `json:"input,omitempty"`
	Step            string              `json:"step,omitempty"`
	Binding         string              `json:"binding,omitempty"`
	Fields          []cmdexec.FormField `json:"fields,omitempty"`
	ProjectionToken string              `json:"projectionToken,omitempty"`
	Source          string              `json:"source,omitempty"`
	Line            string              `json:"line,omitempty"`
	Mode            string              `json:"mode,omitempty"`
	Direction       string              `json:"direction,omitempty"`
	Target          string              `json:"target,omitempty"`
	Revision        string              `json:"revision,omitempty"`
	Kind            string              `json:"kind,omitempty"`
	Query           *string             `json:"query,omitempty"`
	Panel           string              `json:"panel,omitempty"`
	Expanded        *bool               `json:"expanded,omitempty"`
}

type themeExample struct {
	cmdexec.Empty
	Fields          []cmdexec.FormField `json:"fields,omitempty"`
	ProjectionToken string              `json:"projectionToken,omitempty"`
	Mode            string              `json:"mode,omitempty"`
	ModifiedOnly    *bool               `json:"modifiedOnly,omitempty"`
	Group           string              `json:"group,omitempty"`
	Name            string              `json:"name,omitempty"`
	Role            string              `json:"role,omitempty"`
	Color           string              `json:"color,omitempty"`
	Direction       string              `json:"direction,omitempty"`
	Target          string              `json:"target,omitempty"`
	Path            string              `json:"path,omitempty"`
	Query           *string             `json:"query,omitempty"`
	Visible         *bool               `json:"visible,omitempty"`
}

type settingExample struct {
	cmdexec.Empty
	Fields          []cmdexec.FormField `json:"fields,omitempty"`
	ProjectionToken string              `json:"projectionToken,omitempty"`
	Enabled         *bool               `json:"enabled,omitempty"`
	Executable      *string             `json:"executable,omitempty"`
	Category        string              `json:"category,omitempty"`
	Target          string              `json:"target,omitempty"`
}

type actionExample struct {
	cmdexec.Empty
	Run             string `json:"run,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
	Count           string `json:"count,omitempty"`
	Source          string `json:"source,omitempty"`
	Line            string `json:"line,omitempty"`
	Mode            string `json:"mode,omitempty"`
	RequestID       string `json:"requestId,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	Target          string `json:"target,omitempty"`
	Revision        string `json:"revision,omitempty"`
	Kind            string `json:"kind,omitempty"`
}

type copyExample struct {
	cmdexec.Empty
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
	Target     string `json:"target,omitempty"`
	Revision   string `json:"revision,omitempty"`
	Kind       string `json:"kind,omitempty"`
}

type focusExample struct {
	cmdexec.Empty
	ColumnWidths    []cmdexec.ColumnWidth `json:"columnWidths,omitempty"`
	Reset           *bool                 `json:"reset,omitempty"`
	Value           string                `json:"value,omitempty"`
	ProjectionToken string                `json:"projectionToken,omitempty"`
	Mode            string                `json:"mode,omitempty"`
	Name            string                `json:"name,omitempty"`
	Repository      string                `json:"repository,omitempty"`
	Page            string                `json:"page,omitempty"`
	Target          string                `json:"target,omitempty"`
	Revision        string                `json:"revision,omitempty"`
	Kind            string                `json:"kind,omitempty"`
	Query           *string               `json:"query,omitempty"`
	Panel           string                `json:"panel,omitempty"`
	Visible         *bool                 `json:"visible,omitempty"`
}

func (v focusExample) WithOwner(owner cmdexec.Address) cmdexec.Payload {
	v.Repository, v.Page = owner.Repository, owner.Page
	return v
}

type encodingExample struct {
	cmdexec.Empty
	TreeChanges    []cmdexec.DirectoryChange `json:"treeChanges,omitempty"`
	Folds          string                    `json:"folds,omitempty"`
	Fields         []cmdexec.FormField       `json:"fields,omitempty"`
	Commits        []string                  `json:"commits,omitempty"`
	Ranges         []cmdexec.SelectionRange  `json:"ranges,omitempty"`
	SelectionToken string                    `json:"selectionToken,omitempty"`
	Enabled        *bool                     `json:"enabled,omitempty"`
	CaseSensitive  *bool                     `json:"caseSensitive,omitempty"`
	Present        map[string]bool           `json:"-"`
	Line           string                    `json:"line,omitempty"`
	Mode           string                    `json:"mode,omitempty"`
	RequestID      string                    `json:"requestId,omitempty"`
	Repository     string                    `json:"repository,omitempty"`
	Page           string                    `json:"page,omitempty"`
	Target         string                    `json:"target,omitempty"`
	Path           string                    `json:"path,omitempty"`
	Query          *string                   `json:"query,omitempty"`
	Visible        *bool                     `json:"visible,omitempty"`
}

func (v encodingExample) SendEmptyLine() bool { return v.Line == "" && v.Present["line"] }

type rectExample struct {
	cmdexec.Empty
	ColumnOrder     []string              `json:"columnOrder,omitempty"`
	ColumnWidths    []cmdexec.ColumnWidth `json:"columnWidths,omitempty"`
	Reset           *bool                 `json:"reset,omitempty"`
	ProjectionToken string                `json:"projectionToken,omitempty"`
	Repository      string                `json:"repository,omitempty"`
	Page            string                `json:"page,omitempty"`
	Target          string                `json:"target,omitempty"`
}

type formUpdateExample struct {
	cmdexec.Empty
	TaskToken       string `json:"taskToken,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
	Mode            string `json:"mode,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	Target          string `json:"target,omitempty"`
	Revision        string `json:"revision,omitempty"`
	Expanded        *bool  `json:"expanded,omitempty"`
}

type browserExample struct {
	cmdexec.Empty
	Value           string `json:"value,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
	Mode            string `json:"mode,omitempty"`
	Host            string `json:"host,omitempty"`
	User            string `json:"user,omitempty"`
	Port            string `json:"port,omitempty"`
	Git             string `json:"git,omitempty"`
	Python          string `json:"python,omitempty"`
	Adapter         string `json:"adapter,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Target          string `json:"target,omitempty"`
	Path            string `json:"path,omitempty"`
}

type operationExample struct {
	cmdexec.Empty
	Commits  []string `json:"commits,omitempty"`
	Cursor   string   `json:"cursor,omitempty"`
	Mode     string   `json:"mode,omitempty"`
	Page     string   `json:"page,omitempty"`
	Target   string   `json:"target,omitempty"`
	Expanded *bool    `json:"expanded,omitempty"`
}
