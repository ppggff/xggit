package body

import (
	"fmt"
	"xggit/internal/readingcontrol"

	"xggit/internal/cmdkernel"
	"xggit/internal/filebodyview"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// ReaderTarget contains only identities from an observation. Real
// repositories, editor mounts and bindings are resolved by the window.
type ReaderTarget struct {
	Scope, Source, Side, Token string
}

func (t ReaderTarget) CheckSide() error {
	if t.Scope != "page" && t.Side != "" && t.Side != "source" {
		return fmt.Errorf("此阅读区域只支持 source 文本侧")
	}
	return nil
}

func (t ReaderTarget) CheckSource(current string) error {
	if t.Source == "" || t.Source == current {
		return nil
	}
	switch t.Scope {
	case "diagnostic":
		return fmt.Errorf("日志正文已变化，请重新查询")
	case "command-output":
		return fmt.Errorf("命令结果已变化，请重新查询")
	}
	return fmt.Errorf("文件内容已变化，请重新查询")
}

func (t ReaderTarget) CheckProjection(current string) error {
	if t.Token != "" && t.Token != current {
		return fmt.Errorf("阅读内容已变化，请重新查询")
	}
	return nil
}

// The file comparison and the two numbered sides identify the selected
// text. Layout and the lifetime of the native mount are checked separately.
func ReaderSource(path, revision string, c gitread.Comparison, mode, side int) string {
	return cmdkernel.Key(struct {
		Path, Revision, Old, New string
		Mode, Side               int
	}{path, revision, c.Old, c.New, mode, side})
}

func (s State) ReaderVisible(kind pagekind.Kind, preview int, side string, layout func() int) bool {
	switch side {
	case "source":
		return s.model.HasSource() && (kind == pagekind.Artifact || preview == 1)
	case "old", "new":
		return preview == 0 && s.model.HasPatch() && (side == "new" || layout() != 1)
	}
	return false
}
func (t ReaderTarget) CheckPage(current string, visible bool) error {
	if err := t.CheckSource(current); err != nil {
		return err
	}
	if visible {
		return nil
	}
	if t.Side == "source" {
		return fmt.Errorf("目标源码在当前视图不可用")
	}
	return fmt.Errorf("目标 Diff 文本侧在当前布局不可用")
}
func (t ReaderTarget) PageIdentity(run, repository, page, source, document string) string {
	return cmdkernel.Key([]any{run, t.Scope, repository, page, source, t.Side, document})
}
func (t ReaderTarget) TextIdentity(run, scene, source, identity, lifetime string) (string, string) {
	return cmdkernel.Key([]any{run, scene, t.Scope, source, t.Side, identity}), readingcontrol.TextLifetime(run, t.Scope, lifetime)
}

// A focus request for a page concerns its body, never an adjacent input.
func (u ReaderUpdate) PageDelivery(version uint64) (uint64, filebodyview.Delivery, string) {
	version++
	var delivery filebodyview.Delivery
	if u.Reveal {
		delivery = filebodyview.Delivery{Kind: "reveal", Version: version}
	}
	focus := u.Focus
	if u.FocusText {
		focus = "body"
	}
	return version, delivery, focus
}

// Bound uses the resolved source (including a default requested by an
// empty address) and otherwise preserves the exact edit.
func (r ReaderRequest) Bound(repository, page, source, identity string) Reader {
	r.Source, r.Repository, r.Page = source, repository, page
	return Reader{Address: r, Identity: identity}
}
