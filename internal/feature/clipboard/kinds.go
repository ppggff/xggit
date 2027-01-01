package clipboard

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

type Definition struct {
	Kind       string
	Source     Source
	NumberKind string
}

// Declaration order is part of the published command schema.
var kinds = [...]Definition{
	{"hash", commit, ""}, {"short-hash", commit, ""}, {"message", commit, ""},
	{"author-name", commit, ""}, {"author-email", commit, ""}, {"committer-name", commit, ""}, {"committer-email", commit, ""},
	{"path", currentPath, ""}, {"file-name", fileMetadata, ""}, {"file-path", fileMetadata, ""}, {"file-absolute", fileMetadata, ""}, {"file-old-path", fileMetadata, ""},
	{"ref-name", reference, ""}, {"ref-full", reference, ""}, {"worktree-path", worktree, ""},
	{"hunk-header", header, ""}, {"hunk-section", header, ""}, {"condition", condition, ""}, {"artifact", artifact, ""},
	{"tag-object", tag, ""}, {"tag-target", tag, ""}, {"submodule-recorded", module, ""}, {"submodule-head", module, ""},
	{"command-result", CommandResult, ""}, {"operation", Operation, ""}, {"notification", Notification, ""},
	{"diagram", diagram, ""}, {"markdown-code", codeBlock, ""},
	{"todo-number", PublicNumber, "todo"}, {"thread-number", PublicNumber, "thread"}, {"comment-number", PublicNumber, "comment"},
	{"cli-connection", connection, ""}, {"cli-ai", assistant, ""}, {"cli-usage", UsageReport, ""},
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

func (d Definition) messagePanel() bool { return d.Kind == "hash" || d.Kind == "message" }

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
