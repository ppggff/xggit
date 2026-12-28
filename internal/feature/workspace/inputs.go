package workspace

import (
	"maps"
	"xggit/internal/keyboardview"
)

// InputState distinguishes positions accepted by native components from
// the unconsumed restore snapshot. Published maps are never edited in
// place. A frame with identical reports takes no copies.
type InputState struct {
	current, pending map[string]InputPosition
	focus, restoring string
}

func NewInputs(current map[string]InputPosition, focus string, pending map[string]InputPosition, restoring string) InputState {
	return InputState{current: maps.Clone(current), pending: maps.Clone(pending), focus: focus, restoring: restoring}
}
func RestoreInputs(positions map[string]InputPosition, focus string) InputState {
	saved := maps.Clone(positions)
	if saved == nil {
		saved = map[string]InputPosition{}
	}
	return InputState{current: saved, pending: saved, focus: focus, restoring: focus}
}
func (s InputState) Focus() string                       { return s.focus }
func (s InputState) Restoring() string                   { return s.restoring }
func (s InputState) Positions() map[string]InputPosition { return maps.Clone(s.current) }
func (s InputState) Pending() map[string]InputPosition   { return maps.Clone(s.pending) }
func (s InputState) PendingPoses() []keyboardview.InputPose {
	if len(s.pending) == 0 {
		return nil
	}
	v := make([]keyboardview.InputPose, 0, len(s.pending))
	for k, p := range s.pending {
		v = append(v, keyboardview.InputPose{Key: k, Anchor: p.Anchor, Caret: p.Caret})
	}
	return v
}
func (s InputState) WithRestoring(key string) InputState { s.restoring = key; return s }
func (s InputState) Accepted(restored bool, current string) InputState {
	if restored {
		s.restoring = ""
	}
	if current != "" {
		s.focus = current
	}
	return s
}
func (s InputState) Discard(keys ...string) InputState {
	copied := false
	for _, key := range keys {
		// A pose already accepted from a new component remains authoritative.
		if _, pending := s.pending[key]; pending {
			if !copied {
				s.pending = maps.Clone(s.pending)
				s.current = maps.Clone(s.current)
				copied = true
			}
			delete(s.pending, key)
			delete(s.current, key)
			if s.focus == key {
				s.focus = ""
			}
		}
		if s.restoring == key {
			s.restoring = ""
		}
	}
	return s
}

func (s InputState) Reported(installed []string, poses []keyboardview.InputPose, current string, settled bool) InputState {
	pendingWritten := false
	for _, key := range installed {
		if _, pending := s.pending[key]; !pending {
			continue
		}
		if !pendingWritten {
			s.pending = maps.Clone(s.pending)
			pendingWritten = true
		}
		delete(s.pending, key)
	}
	if settled {
		s.restoring = ""
	}
	currentWritten := false
	for _, pose := range poses {
		p := InputPosition{Anchor: pose.Anchor, Caret: pose.Caret, Focused: pose.Focused}
		if was, ok := s.current[pose.Key]; ok && was == p {
			continue
		}
		if !currentWritten {
			s.current = maps.Clone(s.current)
			if s.current == nil {
				s.current = make(map[string]InputPosition, len(poses))
			}
			currentWritten = true
		}
		s.current[pose.Key] = p
	}
	s.focus = current
	return s
}

type KeyRename interface{ Apply(string) string }

// Renamed keeps chained catalog adoptions in order. Renaming a parent must
// leave unrelated child inputs to the original key policy.
func Renamed[R KeyRename](s InputState, changes []R) InputState {
	if len(changes) == 0 {
		return s
	}
	s.current, s.pending = maps.Clone(s.current), maps.Clone(s.pending)
	for _, r := range changes {
		renamePositions(r, s.current)
		renamePositions(r, s.pending)
		s.focus, s.restoring = r.Apply(s.focus), r.Apply(s.restoring)
	}
	return s
}

// RenameRecord operates only on a detached record being prepared for save.
func RenameRecord[R KeyRename](positions map[string]InputPosition, focus string, changes []R) string {
	for _, r := range changes {
		renamePositions(r, positions)
		focus = r.Apply(focus)
	}
	return focus
}
func renamePositions[R KeyRename](rename R, positions map[string]InputPosition) {
	for key, p := range positions {
		if next := rename.Apply(key); next != key {
			positions[next] = p
			delete(positions, key)
		}
	}
}
