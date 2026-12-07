package filetreecommand

import (
	"fmt"

	"xggit/internal/filetreeview"
)

// Action describes what happened in the displayed tree. The host supplies the
// port for that mount only after checking its scene and projection.
type Action struct {
	Kind                                     filetreeview.IntentKind
	Scene, Token, Key, Target, Value, Source string
	Changes                                  []filetreeview.Expansion
}

type Actions interface {
	Filter(string) error
	SearchAll(string) error
	SelectFile(string) error
	Expand([]filetreeview.Expansion) error
	Choose(key, row string) error
}

func (a Action) Dispatch(port Actions) error {
	switch a.Kind {
	case filetreeview.Input:
		return port.Filter(a.Value)
	case filetreeview.Submit:
		return port.SearchAll(a.Value)
	case filetreeview.SelectFile:
		return port.SelectFile(a.Target)
	case filetreeview.Expand:
		return port.Expand(a.Changes)
	case filetreeview.ControlAction:
		return port.Choose(a.Key, "")
	case filetreeview.MenuAction:
		return port.Choose(a.Key, a.Target)
	default:
		return fmt.Errorf("未知文件树意图")
	}
}
