package app

func sidebarMode(s *session) string {
	switch s.current().sidebar.Mode() {
	case "仅引用", "选定引用", "隐藏的":
		return s.current().sidebar.Mode()
	default:
		return "全部"
	}
}
func sidebarAllows(s *session, kind, target string) bool {
	switch sidebarMode(s) {
	case "仅引用":
		return isReference(sideRow{Kind: kind}) && !s.current().hidden[target] && (s.current().scopeRefs == nil || s.current().scopeRefs[target])
	case "选定引用":
		return isReference(sideRow{Kind: kind}) && s.current().dynamicReferences() && !s.current().hidden[target] && (s.current().referenceMode == "all" || s.current().included[target])
	case "隐藏的":
		return isReference(sideRow{Kind: kind}) && s.current().hidden[target]
	default:
		return true
	}
}
