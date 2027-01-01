package browse

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// Engine keeps the window and the folder that it shows. A folder is replaced
// once another one has been read; until then, and when that fails, it stays.
type Engine struct {
	State   State
	listing listing
}

// sources are the places that can be shown: this computer, what the draft
// describes, the shared profiles, and the servers used before.
func (c *Engine) sources(h Host) []source {
	list := []source{{id: local, label: h.Text("本地")}}
	if c.State.typed != (source{}) {
		list = append(list, c.State.typed)
	}
	servers := h.Settings().Servers()
	known := map[string]gitread.SSHConfig{}
	for _, cfg := range servers {
		known[cfg.ID()] = cfg
	}
	shared := map[string]bool{}
	profiles := h.Catalog().Connections()
	for _, id := range repocatalog.SortedIDs(profiles) {
		p := profiles[id]
		cfg := gitread.SSHConfig{Host: p.Host, User: p.User, Port: p.Port, Adapter: "ssh-native"}
		if existing, ok := known[cfg.ID()]; ok {
			cfg = existing
		}
		label := address(cfg)
		if p.Name != "" {
			label = p.Name + " · " + label
		}
		list = append(list, source{profile + id, label, connectionform.ServerOf(cfg)})
		shared[cfg.ID()] = true
	}
	for _, cfg := range servers {
		if !shared[cfg.ID()] {
			list = append(list, source{cfg.ID(), address(cfg), connectionform.ServerOf(cfg)})
		}
	}
	return list
}

func address(cfg gitread.SSHConfig) string { return strings.TrimSuffix(cfg.ID(), "/") }

func (c *Engine) source(h Host, id string) (source, bool) {
	list := c.sources(h)
	i := slices.IndexFunc(list, func(s source) bool { return s.id == id })
	if i < 0 {
		return source{}, false
	}
	return list[i], true
}

// token identifies what the window shows; "" is a closed window. It changes with
// each reading.
func (c *Engine) token(h Host) string {
	if !c.State.open {
		return ""
	}
	return fmt.Sprintf("browse:%s:%d:%d", h.Run(), c.State.session, h.Slot().Seq)
}

// target is the folder that can be opened or chosen now, or "".
func (c *Engine) target(h Host) string {
	if h.Slot().Busy {
		return ""
	}
	return c.State.target(c.listing)
}

// draftGone reports whether the draft that waits for a folder has changed.
func (c *Engine) draftGone(h Host) bool {
	if !c.State.picking() {
		return false
	}
	now, ok := h.Catalog().Draft()
	return !ok || now != c.State.draft
}

// visits are the folders of the source that were shown before.
func (c *Engine) visits(h Host) []string {
	var paths []string
	for _, v := range h.Settings().Visits() {
		if v.Source == c.State.source.visits() {
			paths = append(paths, v.Path)
		}
	}
	return paths
}

// visits is the name under which the folders of a source are remembered. Two
// profiles of one server share them.
func (s source) visits() string {
	if cfg := s.server.Config(); cfg.Host != "" {
		return cfg.ID()
	}
	return local
}

func describe(s State, l listing) cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: "repository-browser", Visible: s.open, Session: s.session, Selected: s.source.id, Count: len(l.entries)})}}
}

// commit shows another state of the window, and does what belongs to that.
func (c *Engine) commit(answer feature.Answer, kind string, s State, l listing, also ...func()) error {
	return answer.Commit([]cmdkernel.Effect{{Kind: kind, Before: describe(c.State, c.listing), After: describe(s, l)}}, func() {
		c.State, c.listing = s, l
		for _, fn := range also {
			fn()
		}
	})
}

// Open shows the window for a command that has yet to learn which repository to
// open. Without a folder it starts at home.
func (c *Engine) Open(h Host, e *cmdexec.Execution, folder string) {
	answer := h.CommandWork().Answer(e)
	next := State{open: true, session: c.State.session + 1, source: source{id: local}}
	if err := c.commit(answer, "repository.browse.opened", next, listing{}); err != nil {
		answer.Fail("repository_browser_publication", err.Error())
		return
	}
	c.read(h, e, folder)
}

// read shows another folder of the source. The window can change meanwhile, but
// not to another session or source; a closed one has none.
func (c *Engine) read(h Host, e *cmdexec.Execution, folder string) {
	asked := c.State
	server := asked.source.server.Config()
	binding, unbound := h.Bind(gitread.Executor{SSH: server})
	h.CommandWork().Worker(e, h.Slot())(feature.Work{Name: "browse-repository-directories", Location: server.Location(folder), Binding: binding, Do: func(ctx context.Context) (func(feature.Answer), error) {
		if unbound != nil {
			return nil, unbound
		}
		found, err := binding.RepositoryDirectories(ctx, folder)
		if err != nil {
			return nil, err
		}
		return func(answer feature.Answer) { c.show(h, e, answer, asked, listing{found.Path, found.Entries}) }, nil
	}})
}

func (c *Engine) show(h Host, e *cmdexec.Execution, answer feature.Answer, asked State, found listing) {
	now := c.State
	if now.session != asked.session || now.source.id != asked.source.id {
		return
	}
	order, _ := orderBy(now.sortOrder())
	found = found.sorted(order)
	if err := c.commit(answer, "repository.browse.loaded", now.arrived(c.listing, found, asked.address), found); err != nil {
		answer.Fail("repository_browser_publication", err.Error())
		return
	}
	if err := c.remember(h, e, answer); err != nil {
		message := fmt.Sprintf("%s: %v", h.Text("保存路径历史失败"), err)
		h.Slot().ReportError(message) // the folder has been read, and stays
		answer.Fail("repository_browser_history", message)
	}
}

// remember saves the folder that is shown now among the visits.
func (c *Engine) remember(h Host, e *cmdexec.Execution, answer feature.Answer) error {
	const effect = "repository.browse.visited"
	if err := e.Kernel.RequireEffects(effect); err != nil {
		return err
	}
	prior, visit := h.Settings().Visits(), Visit{c.State.source.visits(), c.listing.path}
	if len(prior) > 0 && prior[0] == visit {
		return nil
	}
	install, err := h.Settings().SaveVisits(visited(prior, visit))
	if err != nil {
		return err
	}
	return answer.Commit([]cmdkernel.Effect{{Kind: effect, After: describe(c.State, c.listing)}}, install)
}

// Opening is the command that opens the folder in the window.
type Opening struct {
	Command string `json:"-"`
	Path    string `json:"path"`
	Token   string `json:"projectionToken"`
	Host    string `json:"host,omitempty"`
	User    string `json:"user,omitempty"`
	Port    string `json:"port,omitempty"`
	Git     string `json:"git,omitempty"`
	Python  string `json:"python,omitempty"`
	Adapter string `json:"adapter,omitempty"`
}

// Opening is what the window opens now, or false when it can open nothing.
func (c *Engine) Opening(h Host) (Opening, bool) {
	folder := c.target(h)
	if folder == "" || c.State.picking() {
		return Opening{}, false
	}
	v := Opening{Command: "repo.open", Path: folder, Token: c.token(h)}
	if cfg := c.State.source.server.Config(); cfg.Host != "" {
		v.Command = "repo.ssh.open"
		v.Host, v.User, v.Port, v.Git, v.Python, v.Adapter = cfg.Host, cfg.User, port(cfg), cfg.Git, cfg.Python, cfg.Adapter
	}
	return v, true
}

// Validate checks that a command opens what the window shows.
func (c *Engine) Validate(h Host, v Opening) error {
	if now, ok := c.Opening(h); !ok || now != v {
		return fmt.Errorf("仓库浏览窗口已变化")
	}
	return nil
}

// HandOver closes the window for the command that opens its folder.
func (c *Engine) HandOver(h Host, e *cmdexec.Execution, v Opening) error {
	if err := c.Validate(h, v); err != nil {
		return err
	}
	next := c.State.closed()
	effect := cmdkernel.Effect{Kind: "panel.closed", Before: describe(c.State, c.listing), After: describe(next, listing{})}
	return e.Kernel.CommitRelated("repository-browser", cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{effect}, func() cmdkernel.StateToken {
		c.State, c.listing = next, listing{}
		return h.StateToken()
	})
}

func port(cfg gitread.SSHConfig) string {
	if cfg.Port == 0 {
		return ""
	}
	return strconv.Itoa(cfg.Port)
}

// InitialFolder starts a local chooser beside the current local
// repository. A remote path is never a local starting directory.
func InitialFolder(open, choosing, exporting, closing bool, location func() (string, bool)) (string, bool) {
	if open || choosing || exporting || closing {
		return "", false
	}
	if path, local := location(); local {
		return filepath.Dir(path), true
	}
	return "", true
}
