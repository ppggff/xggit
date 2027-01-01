package versions

import (
	"fmt"
	"slices"
	"xggit/internal/feature"

	"xggit/internal/cmdkernel"
)

// OpenRequest opens one of the files. The application carries it out, because
// the file gets a page.
type OpenRequest struct {
	Path  *string `json:"path,omitempty"`
	Kind  string  `json:"kind,omitempty"`
	Token string  `json:"projectionToken,omitempty"`
}

// Choice is a file that a command opens. It holds until the window changes.
type Choice struct {
	Source         Source
	Revision, Path string
	Blame          bool // its history otherwise
	Window         Summary
}

// resolveChoice returns the admitted owner with its requested or selected file.
func (c *Engine) resolveChoice(h Host, args OpenRequest) (Repository, *Choice, error) {
	owner, err := c.admit(h, ActivateCommand, args.Token)
	if err != nil {
		return nil, nil, err
	}
	name := c.State.selected
	if args.Path != nil {
		name = *args.Path
	}
	file, err := c.State.candidate(name, false)
	if err != nil {
		return nil, nil, err
	}
	kind := c.State.kind
	if args.Kind != "" {
		kind = args.Kind
	}
	if !slices.Contains(kinds, kind) {
		return nil, nil, fmt.Errorf("文件跳转方式无效")
	}
	return owner, &Choice{c.State.source, c.State.revision, file.path, kind == asBlame, c.State.Summary()}, nil
}

// Holds reports whether the window still shows what the file was chosen from.
func (c *Engine) Holds(h Host, v *Choice) bool {
	_, ok := c.current(h)
	return ok && c.State.open && c.State.loaded && c.State.epoch == v.Window.Epoch && c.State.snapshot == v.Window.Snapshot && c.State.revision == v.Revision
}

// Leave closes the window with the command that opens the file. The page of
// another way to open it can have been there already, and is then remembered as
// the way that was used.
func (c *Engine) Leave(h Host, v *Choice, owner cmdkernel.Owner, blame bool) (cmdkernel.Effect, func()) {
	kind := asHistory
	if blame {
		kind = asBlame
	}
	effect := cmdkernel.Effect{Kind: "version-files.activated", Before: c.State.facts(owner), After: c.State.left(kind).facts(owner)}
	for _, target := range []*cmdkernel.Target{&effect.Before, &effect.After} {
		target.Path, target.Revision = v.Path, v.Revision
	}
	return effect, func() {
		c.Capture(h)
		c.State = c.State.left(kind)
	}
}

func activate(h Host, args OpenRequest) (feature.Intent[Host], error) {
	engine := h.Versions()
	owner, choice, err := engine.resolveChoice(h, args)
	if err != nil {
		return nil, err
	}
	return owner.OpenFile(args, choice)
}

// SetReadingTarget adds the captured version window only when a choice
// was made. Direct fixed-file links have no version window.
func SetReadingTarget(target *cmdkernel.Target, revision, path string, chosen *Choice) {
	target.Revision, target.Path = revision, path
	if chosen != nil {
		WindowFact.Set(target, &chosen.Window)
	}
}
