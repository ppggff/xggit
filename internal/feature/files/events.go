package files

import (
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/filetreecommand"
	"xggit/internal/filetreeview"
	"xggit/internal/viewstate"
)

// DisplayOwner lets a temporary loading snapshot borrow the foreground
// scene. It is only for drawing. Such a snapshot cannot accept input.
func DisplayOwner[O comparable](s O, loading bool, active func() O) O {
	var zero O
	if s == zero && loading {
		return active()
	}
	return s
}

// Admit accepts primitives from the mounted scene, and silently drops
// passive observations from a formerly visible page.
func Admit(scene, reported string, loading, active bool, foreground func() bool) (bool, error) {
	if reported != scene {
		return false, fmt.Errorf("文件树场景已变化")
	}
	if loading {
		return false, nil
	}
	if !foreground() {
		if !active {
			return false, nil
		}
		return false, fmt.Errorf("文件树来源已变化")
	}
	return true, nil
}
func (s State) AcceptsPose(instance uint64, rows string, r filetreeview.Reading, pending bool) bool {
	return rows == s.Rows(instance) && r.Version == s.Place().Version && r.Position.Row >= 0 && viewstate.ValidCoordinate(r.Position.Offset) && !(pending && s.Tree().RootCount() == 0)
}

// Events preserves the token that was actually painted. Only input and
// expansion may continue within a report, against a refreshed live frame.
type Events struct {
	Scene, Token string
	Current      func() bool
	Dispatch     func(filetreecommand.Action) error
	Outcome      func(bool)
	Advance      func()
}

func (m Events) Deliver(actions []filetreecommand.Action, message string) error {
	for _, action := range actions {
		if action.Scene != m.Scene || action.Token != m.Token || !m.Current() {
			m.Outcome(false)
			return fmt.Errorf("文件树意图已失效")
		}
		if action.Source != "button" && action.Source != "menu" {
			return fmt.Errorf("未知文件树事件来源")
		}
		err := m.Dispatch(action)
		if action.Kind == filetreeview.Expand || action.Kind == filetreeview.SelectFile && err != nil {
			m.Outcome(err == nil)
		}
		if err != nil {
			return err
		}
		if action.Kind != filetreeview.Input && action.Kind != filetreeview.Expand {
			return nil
		}
		m.Advance()
	}
	if message != "" {
		return fmt.Errorf("%s", message)
	}
	return nil
}

// BoundTarget is derived from the owner that projected the controls.
func BoundTarget(owner cmdkernel.Owner) Target {
	return Target{Repository: owner.RepoIdentity, Page: owner.PageID}
}
func (a Actions) Choice(key, row string, describe func(string) Actions) (Action, error) {
	if row != "" {
		a = describe(row)
	}
	action, ok := a[key]
	if !ok {
		return Action{}, fmt.Errorf("文件树控件缺少正式命令")
	}
	return action, nil
}
