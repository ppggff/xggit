package app

func navIcon(kind string) string {
	switch kind {
	case "repo":
		return "folder"
	case "worktree", "page":
		return "worktree"
	case "command":
		return "run"
	case "blame", "file", "version-files":
		return "file"
	default:
		return kind
	}
}
