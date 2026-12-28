package app

// Native mount. Route management panel reports for the active section and handle its handoff
// on close.

import (
	"fmt"
	"xggit/internal/feature/panels"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"

	"xggit/internal/managementui"

	"github.com/egoist/mygo/ui"
)

// The choice is runtime-only. Workspace restore still owns the catalog's
// saved visibility and both feature domains retain their own drafts.
func (a *App) managementDestination() string {
	return a.management.Destination(a.catalog.State.Shown().Open, a.settings.State.Open())
}

func (a *App) closeManagement(source string) error {
	if a.catalog.State.Shown().Open {
		if result := a.invokeCommand("catalog.open", source, managementInput{Visible: cmdexec.Bool(false)}); result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
	}
	if a.settings.State.Open() {
		if result := a.invokeCommand("panel.close", source, managementInput{Panel: "settings"}); result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
	}
	return nil
}

func (a *App) managementView(c *ui.Context) {
	a.settleManagementDraftRestore()
	section := a.managementDestination()
	if section == "" {
		return
	}
	m := managementui.Model{NoDraftHover: a.prefs.NoListHover("drafts"), Section: section, Problem: a.management.Problem(), RestoreBusy: a.noteManager.Opening() != nil, Labels: managementui.Labels{
		Excluded: a.tr("已排除"), Access: a.tr("CLI 权限"), Scope: a.tr("仓库范围"), Close: a.tr("关闭"), Settings: a.tr("设置"), Catalog: a.tr("仓库管理"),
		Drafts: a.tr("草稿"), Grants: a.tr("AI 授权"), Restore: a.tr("恢复草稿"), NoDrafts: a.tr("暂无草稿"),
		Client: a.tr("客户端名称"), Create: a.tr("创建授权"), Active: a.tr("有效"),
		NoGrants: a.tr("暂无客户端"), GrantHint: a.tr("新客户端默认不关联仓库，CLI 权限为共读。创建后可调整范围和权限。"), Credential: a.tr("新授权凭据"),
		AllRepos: a.tr("全部仓库"), Discard: a.tr("丢弃"), Cancel: a.tr("取消"), ConfirmDiscard: a.tr("确认丢弃草稿"), DraftPrompt: a.tr("丢弃这份未发布草稿？"),
		SelectedScope: a.tr("仅所选仓库"), AllScope: a.tr("所有仓库"), Future: a.tr("包含未来打开的仓库。取消勾选可单独排除。"),
		SaveScope: a.tr("保存范围"), ConfirmScope: a.tr("确认按勾选的仓库更新访问范围？"), ConfirmAll: a.tr("确认授权所有仓库，包括未来打开的仓库？未勾选的仓库除外。"),
		Enable: a.tr("启用"), Disable: a.tr("停用"), Disabled: a.tr("已停用"), Delete: a.tr("删除客户端"),
		DeletePrompt: a.tr("删除后原密钥立即失效："), ConfirmDelete: a.tr("确认删除客户端"),
		CLINone: a.tr("未启用 CLI"), CLIRead: a.tr("共读"), CLICollaborate: a.tr("协作"),
	}}
	var settings settingsFrame
	var catalog connectionFrame
	var collaborationState collaboration.State
	switch section {
	case "settings":
		a.ensureSettingsUI()
		settings = a.settingsFrame(c)
		m.Settings = settings.model
	case "catalog":
		a.connectionComponent()
		catalog = a.catalogFrame(c)
		m.Catalog = catalog.model
	case "drafts", "grants":
		collaborationState = a.projectManagementCollaboration(&m)
	}
	report := managementui.Render(c, m, a.settingsUI, a.connectionUI)
	var err error
	switch section {
	case "settings":
		a.keepSettingsScene(settings.model.Values().Scene)
		err = a.consumeSettingsReport(settings, report.Settings)
	case "catalog":
		a.catalog.Drawn(catalog.model.Values().Scene)
		err = a.consumeConnectionReport(catalog, report.Catalog)
	}
	if err == nil {
		err = a.consumeManagementReport(section, collaborationState, report)
	}
	catalogAction := section == "catalog" && len(report.Catalog.Actions) > 0
	acted := report.Close || report.Escape || report.Section != "" || report.Draft != "" || report.CreateGrant != "" || report.SelectRepository || report.Discard != "" || report.Client != "" || report.ClientAction != ""
	var detail string
	if catalogAction && err != nil {
		detail = a.catalogProblem()
	}
	a.management = a.management.AfterReport(catalogAction, acted, detail, err)
}
func (a *App) showCatalogSection() { a.management = a.management.Show("catalog") }
func (a *App) managementRestoreFailed(message string) {
	a.management = a.management.Failed(message)
}

func (a *App) consumeManagementReport(section string, state collaboration.State, r managementui.Report) error {
	event := panels.ManagementEvent{
		Section: r.Section, Draft: r.Draft, Discard: r.Discard, CreateGrant: r.CreateGrant,
		Repository: r.Repository, Client: r.Client, ClientAction: r.ClientAction, Mode: r.Mode, Scope: r.Scope, CLIAccess: r.CLIAccess,
		Close: r.Close, Escape: r.Escape, SelectRepository: r.SelectRepository,
	}
	action, err := event.Decide(section, a.managementDestination(), state, a.visibleManagementClient)
	if err != nil {
		return err
	}
	if action.ClearRestore {
		a.clearDraftRestore()
	}
	switch {
	case action.CloseSource != "":
		return a.closeManagement(action.CloseSource)
	case action.Restore != nil:
		return a.beginManagementDraftRestore(*action.Restore)
	case action.Request != nil:
		return managementCommandError(a.submitCollaboration(action.Command, *action.Request))
	case action.Command != "":
		return managementCommandError(a.invokeCommand(action.Command, "button", managementInput{Target: action.Target}))
	}
	return nil
}

func managementCommandError(result cmdexec.Result) error {
	if result.Error != nil {
		return fmt.Errorf("%s", result.Error.Message)
	}
	return nil
}

type managementInput struct {
	cmdexec.Empty
	Target  string `json:"target,omitempty"`
	Panel   string `json:"panel,omitempty"`
	Visible *bool  `json:"visible,omitempty"`
}
