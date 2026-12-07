package diagnostic

// Level classifies a span's observed outcome. It is independent of the capture
// threshold: DEBUG enables detailed capture, not a reclassification of every
// successful Git call. Old archived spans use this same rule without migration.
func Level(e Entry) string {
	switch e.Result {
	case "error", "git-not-found", "object-unavailable":
		return "ERROR"
	case "exit":
		if e.ExitCode != 0 && !(e.Kind == "git" && e.ExitCode == 1) {
			return "ERROR"
		}
	case "timeout", "limit", "interrupted", "unobserved":
		return "WARN"
	}
	return "INFO"
}
