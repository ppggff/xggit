package commandschema

import (
	"slices"
	"strings"
)

// BuiltinID is stricter than user-defined input and shortcut names.
func BuiltinID(id string) bool {
	for part := range strings.SplitSeq(id, ".") {
		if part == "" {
			return false
		}
		for _, r := range part {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
				return false
			}
		}
	}
	return true
}

// CloneParameters detaches nested definitions and enumeration values.
func CloneParameters(src []Parameter) []Parameter {
	out := slices.Clone(src)
	for i := range out {
		out[i].Enum = slices.Clone(out[i].Enum)
		out[i].Fields = CloneParameters(out[i].Fields)
	}
	return out
}
