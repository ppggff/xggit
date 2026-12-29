package files

import (
	"context"
	"errors"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

// DetailWork describes the work that can replace an installed list.
// A file read changes the highlight, not the installed path.
type DetailWork struct {
	Loading, Detail, Selection, Mode bool
}

func (p Page) WithPending(v DetailWork) Page {
	p.Waiting = v.Loading || v.Detail || v.Selection || v.Mode
	return p
}
func (p Page) Displayed(changing, reading bool, next string, requested func() (path, status string)) Page {
	if changing {
		p.HighlightedPath = ""
	} else if reading {
		if path, status := requested(); status == "accepted" {
			p.HighlightedPath = path
		} else if next != "" {
			p.HighlightedPath = next
		}
	}
	return p
}

// Denial preserves the distinction between a missing named tab and an
// unsuitable foreground tab. The former must never fall through to the latter.
func (p Page) Denial(named bool) error {
	switch {
	case !p.Lists && named:
		return errors.New("目标页面已关闭或不支持此阅读操作")
	case !p.Lists:
		return errNoList
	case p.Unavailable:
		return errors.New("仓库暂不可用，请重试")
	case p.Waiting || p.Restoring:
		return errors.New("请等待读取完成")
	}
	return nil
}
func EntriesAt(repo *gitread.Repo, revision string) Entries {
	return Entries{
		Location: repo.Location(),
		All:      func(ctx context.Context) ([]gitread.File, error) { return repo.Tree(ctx, revision) },
		Folder: func(ctx context.Context, folder string) ([]gitread.File, error) {
			return repo.TreeDirectory(ctx, revision, folder)
		},
	}
}

// TreeKey names the effective revision, even for a HEAD-scoped target.
func TreeKey(path string, t readtarget.ReadingTarget) string {
	if live, ok := t.HeadScopedTarget(); ok {
		t = live
	}
	return path + "\x00" + t.Comparison.New
}

// ResolveExpansion binds the submitted address once before asking the
// list to plan its command. The host owns session lookup and execution.
func ResolveExpansion[O any](r Expansion, closing bool, bind func(cmdexec.Address) (O, Host, error)) (O, Host, feature.Intent[Host], error) {
	var zero O
	owner, h, err := bind(cmdexec.Address{Repository: r.Repository, Page: r.Page})
	if err != nil {
		return zero, nil, nil, err
	}
	if closing {
		return zero, nil, nil, errors.New("应用正在关闭")
	}
	intent, err := Expand(h, r)
	return owner, h, intent, err
}
