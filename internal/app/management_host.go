package app

// Native mount. Route management panel reports for the active section and handle its handoff
// on close.

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"

	"xggit/internal/managementui"

	"github.com/egoist/mygo/ui"
)

// The choice is runtime-only. Workspace restore still owns the catalog's
// saved visibility and both feature domains retain their own drafts.
func (a *App) managementDestination() string {
	switch a.management.Section() {
	case "catalog":
		if a.catalog.State.Shown().Open {
			return "catalog"
		}
	case "settings", "drafts", "grants":
		if a.settings.State.Open() {
			return a.management.Section()
		}
	default:
		if a.catalog.State.Shown().Open {
			return "catalog"
		}
		if a.settings.State.Open() {
			return "settings"
		}
	}
	return ""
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
	if r.Close || r.Escape || a.managementDestination() == "" {
		source := "button"
		if r.Escape {
			source = "internal"
		}
		a.clearDraftRestore()
		return a.closeManagement(source)
	}
	if r.Section != "" {
		a.clearDraftRestore()
		id, args := "settings.open", managementInput{Target: r.Section}
		if r.Section == "catalog" {
			id, args = "catalog.open", managementInput{}
		}
		return managementCommandError(a.invokeCommand(id, "button", args))
	}
	if section != a.managementDestination() {
		return nil
	}
	if section == "drafts" {
		if r.SelectRepository {
			a.clearDraftRestore()
			return managementCommandError(a.submitCollaboration("collaboration.management", collaboration.Request{Kind: "drafts", Target: r.Repository}))
		}
		id := r.Draft
		if r.Discard != "" {
			id = r.Discard
		}
		if id == "" {
			return nil
		}
		draft, ok := state.Drafts[id]
		if !ok {
			return fmt.Errorf("草稿不存在")
		}
		if r.Discard != "" {
			return managementCommandError(a.submitCollaboration("collaboration.draft.discard", collaboration.Request{Kind: "management", Repository: draft.Space, DraftID: draft.ID, ExpectedRevision: uint64(draft.Updated)}))
		}
		return a.beginManagementDraftRestore(draft)
	}
	if section == "grants" {
		if r.Client != "" {
			return managementCommandError(a.submitCollaboration("collaboration.management", collaboration.Request{Kind: "grants", Target: r.Client}))
		}
		if r.CreateGrant != "" {
			return managementCommandError(a.submitCollaboration("collaboration.client", collaboration.Request{Kind: "create", Title: r.CreateGrant}))
		}
		if r.ClientAction != "" {
			client := a.visibleManagementClient(state)
			g, ok := state.Grants[client]
			if !ok || g.Revoked {
				return fmt.Errorf("客户端已变化")
			}
			return managementCommandError(a.submitCollaboration("collaboration.client", collaboration.Request{Kind: r.ClientAction, Target: client, Status: r.Mode, Body: r.Scope, Source: r.CLIAccess, ExpectedRevision: g.Revision}))
		}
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
