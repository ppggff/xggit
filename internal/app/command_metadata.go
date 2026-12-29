package app

// Registration. Expose the value contract without an executable route.

import (
	"xggit/internal/feature"
	"xggit/internal/feature/palette"
)

type UICommandDefinitionInfo = feature.CommandDefinitionInfo
type UICommandRequirements = feature.CommandRequirements
type UICommandUndoPolicy = feature.CommandUndoPolicy

func commandDefinitionInfo(d commandDefinition) UICommandDefinitionInfo {
	return palette.BuiltinInfo(d.contract.info(), UICommandRequirements{Repository: d.repository, Page: d.page, Target: string(d.admission)}, inverseRegistry.CommandPolicy(d.undo), commandBinding(d.handler).Query)
}
