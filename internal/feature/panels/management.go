package panels

// Management holds the foreground section and its latest local failure.
// Neither value is persisted. A report that performed no action keeps
// the previous message.
type Management struct{ section, problem string }

func (m Management) Section() string                  { return m.section }
func (m Management) Problem() string                  { return m.problem }
func (m Management) Show(section string) Management   { m.section = section; return m }
func (m Management) Failed(message string) Management { m.problem = message; return m }
func (m Management) AfterReport(catalog, acted bool, catalogProblem string, err error) Management {
	switch {
	case catalog && (err == nil || err.Error() == catalogProblem):
		return m.Failed("")
	case err != nil:
		return m.Failed(err.Error())
	case acted:
		return m.Failed("")
	}
	return m
}

// A management destination exposes at most one filter. Resolving a
// repository for grants or a client for drafts could disclose stale state.
func ManagementFilters(section string, repository, client func() string) (string, string) {
	switch section {
	case "drafts":
		return repository(), ""
	case "grants":
		return "", client()
	}
	return "", ""
}

func (m Management) Destination(catalog, settings bool) string {
	switch m.Section() {
	case "catalog":
		if catalog {
			return "catalog"
		}
	case "settings", "drafts", "grants":
		if settings {
			return m.Section()
		}
	default:
		if catalog {
			return "catalog"
		}
		if settings {
			return "settings"
		}
	}
	return ""
}
