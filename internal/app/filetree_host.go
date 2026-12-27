package app

// Native mount. Resolve tree reports against the displayed rows and submit addressed list
// commands.

import (
	"encoding/json"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/files"
	"xggit/internal/filetreeui"
	"xggit/internal/filetreeview"
	"xggit/internal/tablecolumns"
	viewstate "xggit/internal/viewstate"
)

func (a *App) consumeFileTreeReport(f fileTreeFrame, report filetreeui.Report) error {
	if report.Scene != f.scene {
		return fmt.Errorf("文件树场景已变化")
	}
	if f.page.loadingSnapshot {
		return nil
	}
	if !a.foregroundPage(f.owner, f.page) || f.scene != a.fileTreeScene(f.owner, f.page) {
		if !report.HasColumns && len(report.Actions) == 0 {
			return nil
		}
		return fmt.Errorf("文件树来源已变化")
	}
	meta := f.model.Values()
	for _, input := range report.Inputs {
		if input.Key != meta.Input.Key {
			return fmt.Errorf("未知文件树输入")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	// Native scrolling is a primitive; columns and file selection are commands.
	if report.Rows == fileTreeRowsToken(f.page) && report.Reading.Version == f.page.files.Place().Version && report.Reading.Position.Row >= 0 && viewstate.ValidCoordinate(report.Reading.Position.Offset) && !(!hasFileRoots(f.page) && meta.PendingRestore) {
		f.page.files = f.page.files.At(report.Reading.Position, report.Reading.Anchor, f.page.files.Place().Known || hasFileRoots(f.page))
	}
	if report.HasColumns {
		if !a.fileTreeFrameValid(f) {
			return fmt.Errorf("文件树来源已变化")
		}
		args := feature.ColumnArguments(tablecolumns.Layout{Order: report.Reading.ColumnOrder, Widths: report.Reading.ColumnWidths})
		args.ProjectionToken = a.filesColumnsState(f.page).Token

		port := mountedFileTreeCommands{app: a, frame: f, source: "button"}
		if err := port.submit("files.columns", args); err != nil {
			return err
		}
		f.token = a.fileTreeFrameToken(f.owner, f.page)
	}
	original := meta.Token
	for _, action := range report.Actions {
		if action.Scene != f.scene || action.Token != original || !a.fileTreeFrameValid(f) {
			a.fileTreeUI.Outcome(f.scene, false)
			return fmt.Errorf("文件树意图已失效")
		}
		if action.Source != "button" && action.Source != "menu" {
			return fmt.Errorf("未知文件树事件来源")
		}
		port := mountedFileTreeCommands{app: a, frame: f, source: action.Source}
		err := action.Dispatch(port)
		if action.Kind == filetreeview.Expand || action.Kind == filetreeview.SelectFile && err != nil {
			a.fileTreeUI.Outcome(f.scene, err == nil)
		}
		if err != nil {
			return err
		}
		if action.Kind != filetreeview.Input && action.Kind != filetreeview.Expand {
			return nil
		}
		f.token = a.fileTreeFrameToken(f.owner, f.page)
	}
	if report.Error != "" {
		return fmt.Errorf("%s", report.Error)
	}
	return nil
}

// Only the typed action methods cross into filetreecommand. Command names,
// page addresses and menu requests stay with the host that projected the tree.
type mountedFileTreeCommands struct {
	app    *App
	frame  fileTreeFrame
	source string
}

func (m mountedFileTreeCommands) submit(id string, input cmdexec.Scoped) error {
	args := input.WithOwner(cmdexec.Address{Page: m.frame.guard.Owner.PageID, Repository: m.frame.guard.Owner.RepoIdentity})
	return m.execute(UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args)})
}

func (m mountedFileTreeCommands) submitFiles(id string, args any) error {
	raw, _ := json.Marshal(args)
	return m.execute(UICommandRequest{Version: UICommandSchema, ID: id, Arguments: raw})
}

func (m mountedFileTreeCommands) filesTarget() files.Target {
	return files.Target{Repository: m.frame.guard.Owner.RepoIdentity, Page: m.frame.guard.Owner.PageID}
}

func (m mountedFileTreeCommands) execute(request UICommandRequest) error {
	if !m.app.fileTreeFrameValid(m.frame) {
		return fmt.Errorf("文件树意图已失效")
	}
	request.Source = m.source
	result := m.app.ExecuteUICommand(request)
	if result.Error != nil {
		return fmt.Errorf("%s", result.Error.Message)
	}
	return nil
}

func (m mountedFileTreeCommands) Filter(value string) error {
	return m.submitFiles("files.filter", files.FilterRequest{Target: m.filesTarget(), Query: cmdexec.Text(value)})
}
func (m mountedFileTreeCommands) SearchAll(value string) error {
	return m.submitFiles("files.scope", files.ScopeRequest{Target: m.filesTarget(), Scope: "all", Query: cmdexec.Text(value)})
}
func (m mountedFileTreeCommands) SelectFile(path string) error {
	node, ok := m.frame.model.Node(path)
	if !ok || node.Folder {
		return fmt.Errorf("原文件目标不存在")
	}
	return m.submit("file.select", fileSelectionInput{Path: files.Path(path)})
}
func (m mountedFileTreeCommands) Expand(changes []filetreeview.Expansion) error {
	args := files.Expansion{Tree: "files", ProjectionToken: fileTreeToken(m.frame.page)}
	for _, change := range changes {
		args.TreeChanges = append(args.TreeChanges, cmdexec.DirectoryChange{Target: change.Target, Expanded: change.Expanded, Recursive: change.Recursive})
	}
	return m.submit("tree.expand", args)
}
func (m mountedFileTreeCommands) Choose(key, row string) error {
	actions := m.frame.actions
	if row != "" {
		_, actions = m.app.fileTreeRowMenu(m.frame, row)
	}
	action, ok := actions[key]
	if !ok {
		return fmt.Errorf("文件树控件缺少正式命令")
	}
	return m.execute(UICommandRequest{Version: UICommandSchema, ID: action.Command, Arguments: action.Arguments})
}

type fileSelectionInput struct {
	cmdexec.Empty
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
	Path       string `json:"path,omitempty"`
}

func (v fileSelectionInput) WithOwner(owner cmdexec.Address) cmdexec.Payload {
	v.Repository, v.Page = owner.Repository, owner.Page
	return v
}

func (a *App) beginFileTreeMount() { a.fileTreeMount.rendered = false }

func (a *App) releaseHiddenFileTree() {
	if a.fileTreeUI != nil && a.fileTreeMount.releaseHidden((*page).captureFilesComponentPose, a.fileTreeUI.ReleaseScenes) {
		a.fileTreeRows = fileTreeRowsProjection{}
	}
}
