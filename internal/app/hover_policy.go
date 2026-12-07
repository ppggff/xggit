package app

func normalizeHoverModifier(value string) string {
	switch value {
	case "always", "alt", "shift":
		return value
	}
	return "shift"
}
