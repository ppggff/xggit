package clipboard

import "xggit/internal/gitread"

// Source describes the object a copy reads. Commands that differ only in
// how they format one object share the same selection and suggestions.
type Source uint8

const (
	unknown Source = iota
	commit
	currentPath
	fileMetadata
	reference
	worktree
	header
	condition
	artifact
	tag
	module
	CommandResult
	Operation
	Notification
	diagram
	codeBlock
	PublicNumber
	connection
	assistant
	UsageReport
)

// A row already holds its ID, author and subject. A hash can also
// identify a parent that has no materialized row. Blame has identity
// information but no full commit message.
type commitInput uint8

const (
	parentID commitInput = iota + 1
	historyRow
	commitIdentity
	fullMessage
)

type abbreviator interface {
	Short(string) string
}

type commitValue struct {
	gitread.Commit
	abbreviator
}

type commitFormat struct {
	input commitInput
	text  func(commitValue) string
}

func commitKind(kind string, input commitInput, text func(commitValue) string) Definition {
	return Definition{Kind: kind, Source: commit, format: &commitFormat{input, text}}
}

type Definition struct {
	Kind       string
	Source     Source
	NumberKind string
	format     *commitFormat
}

var kinds = declareKinds()

// Keep the projections and their input requirements in the reviewed
// declaration. The order is part of the published command schema.
func declareKinds() []Definition {
	return []Definition{
		commitKind("hash", parentID, func(v commitValue) string { return v.OID }),
		commitKind("short-hash", historyRow, func(v commitValue) string { return v.Short(v.OID) }),
		commitKind("message", fullMessage, func(v commitValue) string { return v.Message }),
		commitKind("author-name", historyRow, func(v commitValue) string { return v.Author }),
		commitKind("author-email", commitIdentity, func(v commitValue) string { return v.Identity().Email }),
		commitKind("committer-name", commitIdentity, func(v commitValue) string { return v.Identity().Committer }),
		commitKind("committer-email", commitIdentity, func(v commitValue) string { return v.Identity().CommitterEmail }),
		{Kind: "path", Source: currentPath},
		{Kind: "file-name", Source: fileMetadata},
		{Kind: "file-path", Source: fileMetadata},
		{Kind: "file-absolute", Source: fileMetadata},
		{Kind: "file-old-path", Source: fileMetadata},
		{Kind: "ref-name", Source: reference},
		{Kind: "ref-full", Source: reference},
		{Kind: "worktree-path", Source: worktree},
		{Kind: "hunk-header", Source: header},
		{Kind: "hunk-section", Source: header},
		{Kind: "condition", Source: condition},
		{Kind: "artifact", Source: artifact},
		{Kind: "tag-object", Source: tag},
		{Kind: "tag-target", Source: tag},
		{Kind: "submodule-recorded", Source: module},
		{Kind: "submodule-head", Source: module},
		{Kind: "command-result", Source: CommandResult},
		{Kind: "operation", Source: Operation},
		{Kind: "notification", Source: Notification},
		{Kind: "diagram", Source: diagram},
		{Kind: "markdown-code", Source: codeBlock},
		{Kind: "todo-number", Source: PublicNumber, NumberKind: "todo"},
		{Kind: "thread-number", Source: PublicNumber, NumberKind: "thread"},
		{Kind: "comment-number", Source: PublicNumber, NumberKind: "comment"},
		{Kind: "cli-connection", Source: connection},
		{Kind: "cli-ai", Source: assistant},
		{Kind: "cli-usage", Source: UsageReport},
	}
}

func kindNames() []string {
	out := make([]string, len(kinds))
	for i := range kinds {
		out[i] = kinds[i].Kind
	}
	return out
}

func Describe(kind string) Definition {
	for i := range kinds {
		if kinds[i].Kind == kind {
			return kinds[i]
		}
	}
	return Definition{}
}

func (d Definition) messagePanel() bool {
	return d.format != nil && (d.format.input == parentID || d.format.input == fullMessage)
}

func (d Definition) allowsEmpty() bool {
	return d.Source == artifact || d.Source == codeBlock || d.format != nil && d.format.input == fullMessage
}

func (f *commitFormat) needsRead() bool {
	return f.input == commitIdentity || f.input == fullMessage
}

// A restored draft may still carry a hidden scope from another kind. Its
// submitted arguments omit that field, so neither suggestions nor gesture
// ownership can use it to select a different object.
func (d Definition) usesMessage(scope string) bool {
	return scope == "message-panel" && (d.messagePanel() || d.Source == unknown)
}
func (d Definition) page() bool {
	switch d.Source {
	case CommandResult, Operation, Notification, connection, assistant, UsageReport:
		return false
	}
	return true
}
func (d Definition) metadata() bool {
	switch d.Source {
	case fileMetadata, reference, worktree, header:
		return true
	}
	return false
}
func MetadataKind(kind string) bool { return Describe(kind).metadata() }
func (d Definition) target() bool {
	switch d.Source {
	case commit, condition, diagram, codeBlock, PublicNumber, CommandResult, Operation, Notification:
		return true
	}
	return d.metadata()
}

func FormField(field string, values map[string]string) bool {
	d := Describe(values["kind"])
	switch field {
	case "scope":
		return d.messagePanel()
	case "repository", "page":
		return NeedsPage("", values["scope"], values["kind"])
	case "target":
		return d.target()
	}
	return true
}

func NeedsPage(_, scope, kind string) bool {
	d := Describe(kind)
	return d.page() && !d.usesMessage(scope)
}

// A commit ID must not become a Todo ID when the selector changes. An
// explicitly supplied new target belongs to the new selection, independent
// of field order. This is only called on a form edit, never during restore.
func AdjustFields(before, after map[string]string, submitted map[string]bool) {
	old, next := Describe(before["kind"]), Describe(after["kind"])
	if !submitted["scope"] && submitted["kind"] && !next.messagePanel() {
		after["scope"] = "page"
	}
	changed := old.Source != next.Source || old.NumberKind != next.NumberKind || old.usesMessage(before["scope"]) != next.usesMessage(after["scope"]) ||
		before["page"] != after["page"] || before["repository"] != after["repository"]
	if changed && !submitted["target"] {
		delete(after, "target")
	}
}
