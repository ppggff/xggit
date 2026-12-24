package app

import "xggit/internal/cmdexec"

// Page ownership is part of command admission, not an implicit choice of the
// currently selected tab. Repository navigation deliberately retains its shared
// trail. UI adapters capture the page before entering the formal API.
func commandNeedsPage(d commandDefinition, args cmdexec.Args) bool {
	switch d.ID {
	case "navigation.back", "navigation.forward", "history.main", "worktree.activate", "navigation.recent.open":
		return false
	case "layout.panel":
		return args.Panel != "" && args.Panel != "sidebar"
	case "editor.configure":
		return args.Scope == "page"
	case "reader.control":
		return args.Scope == "page"
	case "clipboard.copy":
		if args.Kind == "command-result" || args.Kind == "operation" || args.Kind == "notification" || args.Kind == "cli-connection" || args.Kind == "cli-ai" || args.Kind == "cli-usage" {
			return false
		}
		return args.Scope == "page" || args.Scope == ""
	case "tree.expand":
		return true
	case "history.select", "history.locate", "tag.open", "history.scope", "ui.focus", "workspace.open", "sidebar.configure", "sidebar.navigate", "message.open":
		return true
	}
	return d.page
}
