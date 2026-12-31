package clipboard

import (
	"encoding/json"
	"xggit/internal/commandschema"
)

func copySources(argument string, values map[string]json.RawMessage, allowed commandschema.Outputs) commandschema.Outputs {
	if argument != "target" || values["kind"] == nil {
		return allowed
	}
	var kind string
	_ = json.Unmarshal(values["kind"], &kind)
	switch Describe(kind).Source {
	case commit:
		return commandschema.Commit
	case currentPath:
		return commandschema.Path
	case CommandResult:
		return commandschema.RequestID
	case Operation:
		return commandschema.ActionID
	}
	return 0
}
