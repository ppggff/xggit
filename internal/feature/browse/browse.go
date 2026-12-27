package browse

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

// Request is what a control of the window does.
type Request struct {
	Mode       string `json:"mode"`
	Repository string `json:"repository,omitempty"`
	Target     string `json:"target,omitempty"`
	Path       string `json:"path,omitempty"`
	Value      string `json:"value,omitempty"`
	Enabled    *bool  `json:"enabled,omitempty"`
	Token      string `json:"projectionToken,omitempty"`
}

var errEnded = errors.New("命令已结束")

// change is a command that shows something else in the window.
type change struct {
	h       Host
	effect  string
	next    State
	listing listing
	valid   func() error
	reads   bool
	folder  string // to read; "" is home
	stops   bool   // the reading that is under way
	settles bool   // the error of the last reading, because of what was typed
}

func prepare(h Host, args Request) (feature.Intent[Host], error) {
	if h.Closing() {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if args.Mode == "catalog" {
		return pick(h, args)
	}
	c := h.Browser()
	token := c.token(h)
	if token == "" || args.Token != "" && args.Token != token {
		return nil, fmt.Errorf("仓库浏览窗口已变化")
	}
	if args.Mode == "choose" {
		return chooseFolder(h)
	}
	v := &change{h: h, effect: "repository.browse.changed", next: c.State, listing: c.listing, valid: func() error {
		if token != c.token(h) {
			return fmt.Errorf("仓库浏览窗口已变化")
		}
		return nil
	}}
	if err := v.apply(c, args); err != nil {
		return nil, err
	}
	return v, nil
}

func (v *change) apply(c *Engine, args Request) error {
	h, s := v.h, c.State
	switch args.Mode {
	case "close":
		v.next, v.listing, v.stops = s.closed(), listing{}, true
	case "source":
		to, ok := c.source(h, args.Target)
		if !ok {
			return fmt.Errorf("仓库连接已变化")
		}
		if to.id != s.source.id || to.server != s.source.server {
			v.next, v.listing, v.reads = s.at(to), listing{}, true
		}
	case "address":
		v.next.address, v.settles = args.Value, args.Value != s.address
	case "go", "up", "home", "refresh", "enter", "history":
		folder, err := c.folder(h, args)
		if err != nil {
			return err
		}
		v.folder, v.reads = folder, true
	case "filter":
		v.next.query = args.Value
		v.next = v.next.filtered(c.listing, s.query)
	case "hidden":
		if args.Enabled == nil {
			return fmt.Errorf("请选择是否显示隐藏文件夹")
		}
		v.next.hidden = *args.Enabled
		v.next = v.next.filtered(c.listing, s.query)
	case "sort":
		if !slices.Contains(orders, args.Target) {
			return fmt.Errorf("未知目录排序方式")
		}
		v.next.order, v.listing = args.Target, c.listing.sorted(args.Target)
	case "select":
		if h.Slot().Busy || args.Target != "" && !s.contains(c.listing, args.Target) {
			return fmt.Errorf("目录选项已变化")
		}
		v.next = s.choosing(args.Target)
	default:
		return fmt.Errorf("未知仓库浏览操作")
	}
	return nil
}

// folder is where a request goes.
func (c *Engine) folder(h Host, args Request) (string, error) {
	switch args.Mode {
	case "go":
		folder := args.Path
		if folder == "" {
			folder = c.State.address
		}
		if !isFolder(folder) {
			return "", fmt.Errorf("仓库目录须为绝对路径")
		}
		return folder, nil
	case "up":
		if c.listing.path == "" {
			return "", fmt.Errorf("请先打开目录")
		}
		return filepath.Dir(c.listing.path), nil
	case "refresh":
		return c.listing.path, nil
	case "history":
		if !slices.Contains(c.visits(h), args.Target) {
			return "", fmt.Errorf("路径历史已变化")
		}
		return args.Target, nil
	case "enter":
		if h.Slot().Busy || !c.State.contains(c.listing, args.Target) {
			return "", fmt.Errorf("目录选项已变化")
		}
		return filepath.Join(c.listing.path, args.Target), nil
	}
	return "", nil
}

func isFolder(path string) bool {
	return filepath.IsAbs(path) && !strings.ContainsAny(path, "\x00\r\n")
}

func (v *change) Start(Host) (feature.Start, error) {
	return feature.Start{Target: describe(v.next, v.listing), Release: func() {
		v.valid, v.next, v.listing = nil, State{}, listing{}
	}}, nil
}

// TaskGuard lets every folder arrive that was asked for last. Whether it is
// still shown is decided then.
func (v *change) TaskGuard(generation uint64) cmdkernel.Guard {
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "repository-browser", Generation: generation}}}
}

func (v *change) Apply(h Host, e *cmdexec.Execution) error {
	if !e.Kernel.CheckContext() {
		return errEnded
	}
	if err := v.valid(); err != nil {
		return err
	}
	c, slot := h.Browser(), h.Slot()
	if err := c.commit(h.CommandWork().Answer(e), v.effect, v.next, v.listing, func() {
		if v.settles {
			slot.ReportError("")
		}
	}); err != nil {
		return err
	}
	if v.stops {
		slot.Stop()
	}
	if v.reads {
		c.read(h, e, v.folder)
	}
	return nil
}

// unavailable is why the window has nothing to act on, or "".
func unavailable(h Host, _ feature.Question) string {
	if h.Browser().State.open {
		return ""
	}
	if _, ok := h.Catalog().Draft(); !ok {
		return "请先打开仓库浏览窗口"
	}
	return ""
}

// pick opens the window for the draft in the catalog, where the draft says that
// its repository is.
func pick(h Host, args Request) (feature.Intent[Host], error) {
	c, catalog := h.Browser(), h.Catalog()
	draft, ok := catalog.Draft()
	if !ok || c.State.open || h.Slot().Busy || h.Repositories().Exporting() {
		return nil, fmt.Errorf("仓库配置当前不可编辑")
	}
	if args.Repository != "" && catalog.Resolve(args.Repository) != draft.Key || args.Token != "" && args.Token != draft.Window {
		return nil, fmt.Errorf("仓库草稿已变化，请重新浏览")
	}
	next := State{open: true, session: c.State.session + 1, source: source{id: local}, draft: draft}
	at := catalog.Location(draft)
	if at.Remote {
		if at.Connection != "" {
			if saved, ok := c.source(h, profile+at.Connection); ok {
				next.source = saved
			}
		} else if cfg, err := serverOf(at.Address); err == nil {
			next.typed = source{typedServer, h.Text("自定义连接") + " · " + address(cfg), connectionform.ServerOf(cfg)}
			next.source = next.typed
		}
	}
	v := &change{h: h, effect: "repository.browse.opened", next: next, reads: true, valid: func() error {
		if now, ok := catalog.Draft(); !ok || now != draft || c.State.open {
			return fmt.Errorf("仓库草稿已变化，请重新浏览")
		}
		return nil
	}}
	if (next.source.server != connectionform.Server{}) == at.Remote && filepath.IsAbs(at.Address.Path) {
		v.folder = at.Address.Path
	}
	return v, nil
}

func serverOf(a connectionform.Address) (gitread.SSHConfig, error) {
	a.Path = ""
	cfg, _, err := a.Resolve()
	return cfg, err
}

// choosing is a command that writes the folder into the draft and closes the
// window.
type choosing struct {
	draft   Draft
	filling Filling
}

func chooseFolder(h Host) (feature.Intent[Host], error) {
	c := h.Browser()
	if !c.State.picking() || c.draftGone(h) {
		return nil, fmt.Errorf("仓库草稿已变化，请重新浏览")
	}
	folder := c.target(h)
	if folder == "" {
		return nil, fmt.Errorf("请先打开目录")
	}
	choice := Choice{Path: folder, Server: c.State.source.server.Config()}
	if id, ok := strings.CutPrefix(c.State.source.id, profile); ok {
		choice.Connection = id
	}
	filling, err := h.Catalog().Fill(c.State.draft, choice)
	if err != nil {
		return nil, err
	}
	return &choosing{c.State.draft, filling}, nil
}

func (v *choosing) Start(Host) (feature.Start, error) {
	return feature.Start{Target: v.filling.Target, Release: func() { v.filling = Filling{} }}, nil
}

func (v *choosing) Apply(h Host, e *cmdexec.Execution) error {
	if !e.Kernel.CheckContext() {
		return errEnded
	}
	c, answer := h.Browser(), h.CommandWork().Answer(e)
	if len(v.filling.Effects) > 0 {
		if err := answer.Commit(v.filling.Effects, v.filling.Install); err != nil {
			return err
		}
	}
	if err := c.commit(answer, "panel.closed", c.State.closed(), listing{}); err != nil {
		answer.Fail("repository_browser_publication", err.Error())
	}
	return nil
}
