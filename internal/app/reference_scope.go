package app

import "xggit/internal/refname"

func sidebarAllows(s *session, kind, target string) bool {
	switch s.current().sidebar.Scope() {
	case "仅引用":
		return refname.IsReference(kind) && !s.current().hidden[target] && (s.current().scopeRefs == nil || s.current().scopeRefs[target])
	case "选定引用":
		return refname.IsReference(kind) && s.current().dynamicReferences() && !s.current().hidden[target] && (s.current().referenceMode == "all" || s.current().included[target])
	case "隐藏的":
		return refname.IsReference(kind) && s.current().hidden[target]
	default:
		return true
	}
}
