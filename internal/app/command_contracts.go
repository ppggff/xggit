package app

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// These identifiers bind every declaration to a complete, reviewable state and
// result contract. They describe ownership; they never grant UI write authority
// or authorize replay. Values returned through ui.commands are detached.
type commandStateContract string
type commandResultContract string
type commandContract struct {
	availability commandAvailability
	state        commandStateContract
	result       commandResultContract
}

func contract(availability commandAvailability, state commandStateContract, result commandResultContract) commandContract {
	return commandContract{availability, state, result}
}

type UICommandStateContract struct {
	ID          string   `json:"id"`
	Owners      []string `json:"owners"`
	Fields      []string `json:"fields"`
	Default     string   `json:"default"`
	Save        string   `json:"save"`
	SaveFailure string   `json:"saveFailure"`
	Restore     string   `json:"restore"`
}
type UICommandResultContract struct {
	ID           string   `json:"id"`
	Effects      []string `json:"effects"`
	TaskPolicies []string `json:"taskPolicies"`
	Tasks        string   `json:"tasks"`
	Notification string   `json:"notification"`
}
type UICommandContract struct {
	Ancillary    []UICommandStateContract `json:"ancillary,omitempty"`
	Availability string                   `json:"availability"`
	State        UICommandStateContract   `json:"state"`
	Result       UICommandResultContract  `json:"result"`
}

const (
	stateCompanions            commandStateContract = "original-execution-companions"
	stateExecution             commandStateContract = "execution-configuration"
	stateObservation           commandStateContract = "observation"
	stateCollaboration         commandStateContract = "collaboration"
	stateCLIMarks              commandStateContract = "cli-marks"
	stateSettings              commandStateContract = "settings"
	stateRepositoryPreferences commandStateContract = "repository-preferences"
	stateWorkspace             commandStateContract = "workspace"
	stateHistory               commandStateContract = "history"
	stateFileReading           commandStateContract = "file-reading"
	stateTabLayout             commandStateContract = "tab-layout"
	stateReader                commandStateContract = "reader"
	statePageListReading       commandStateContract = "page-list-reading"
	stateNavigator             commandStateContract = "navigator"
	stateSettingsDraft         commandStateContract = "settings-draft"
	stateTheme                 commandStateContract = "theme"
	stateCatalog               commandStateContract = "catalog"
	stateLog                   commandStateContract = "log-console"
	stateOperations            commandStateContract = "operation-history"
	stateCommandPanel          commandStateContract = "command-panel"
	stateDefinitions           commandStateContract = "command-definitions"
	stateUpdate                commandStateContract = "update-restart"
	stateAbout                 commandStateContract = "about"
	stateExternalOutput        commandStateContract = "external-output"
	stateRepositoryBrowser     commandStateContract = "repository-browser"
	stateUndo                  commandStateContract = "undo"
	stateTasks                 commandStateContract = "task-lifetime"
	stateVersionFiles          commandStateContract = "version-files"
)
const (
	resultCollaboration commandResultContract = "collaboration"
	resultExecution     commandResultContract = "execution-configuration"
	resultSequence      commandResultContract = "compiled-sequence"
	resultObservation   commandResultContract = "observation"
	resultAuxiliary     commandResultContract = "auxiliary"
	resultReading       commandResultContract = "reading"
	resultSelection     commandResultContract = "selection"
	resultRepository    commandResultContract = "repository"
	resultPreferences   commandResultContract = "preferences"
	resultReader        commandResultContract = "reader"
	resultCatalog       commandResultContract = "catalog"
	resultTheme         commandResultContract = "theme"
	resultExternal      commandResultContract = "external-output"
	resultCancel        commandResultContract = "cancel"
	resultUndo          commandResultContract = "undo"
	resultUpdate        commandResultContract = "update-restart"
	resultLog           commandResultContract = "log-console"
	resultDefinitions   commandResultContract = "command-definitions"
)

var commandStateContracts = map[commandStateContract]UICommandStateContract{

	stateCompanions:            {ID: string(stateCompanions), Owners: []string{"application-settings", "current-run"}, Fields: []string{"panels", "navigator", "layout", "catalog", "repositories", "jobs"}, Default: "默认无待消费附带意图；沿原prefs最近/工具栏统计和受限面板姿态", Save: "只消费实际原执行事实；最近/工具栏usage按原settings保存，面板/阅读按workspace v2", SaveFailure: "保主业务真实前缀及旧有效快照，原根报告附带失败；不创建新根或自动重试", Restore: "直接安装已有最近/usage/面板姿态；不增统计、不重放关闭/激活/焦点"},
	stateExecution:             {ID: string(stateExecution), Owners: []string{"application-settings", "repository", "current-run"}, Fields: []string{"settingsForm", "git", "sshProbe", "catalog"}, Default: "defaults()/settingsDraftFor原Git/SSH默认；已应用、草稿与运行探测分离", Save: "原settings与catalog默认执行配置分步真实保存；探测/Binding不保存为动作", SaveFailure: "已保存settings前缀保留；catalog失败独立报告，旧有效目录不丢，明确重试补齐", Restore: "直接装已应用配置/草稿/目录，独立启动读取；不重放probe/configure或借旧Binding续任务"},
	stateObservation:           {ID: string(stateObservation), Owners: []string{"current-run"}, Fields: []string{"token", "commands", "jobs"}, Default: "当前已加载只读投影；无新业务默认值", Save: "不保存查询或执行动作", SaveFailure: "查询不写存储", Restore: "观察直接安装后的状态，不启动业务执行"},
	stateCollaboration:         {ID: "collaboration", Owners: []string{"repository", "page"}, Fields: []string{"collaboration"}, Default: "empty; AI grants disabled", Save: "atomic collaboration shard index and page view workspace", SaveFailure: "previous data and draft retained", Restore: "install saved data; never replay commands"},
	stateCLIMarks:              {ID: string(stateCLIMarks), Owners: []string{"current-run", "page"}, Fields: []string{"automation"}, Default: "每位作者在本页初始没有标记", Save: "仅保留本次运行中的页与内容版本", SaveFailure: "保留原标记版本", Restore: "重启不安装标记，切页后旧标记失效"},
	stateSettings:              {ID: string(stateSettings), Owners: []string{"application-settings", "current-run"}, Fields: []string{"settingsForm", "activity", "layout", "git", "automation", "updates.automaticChecks"}, Default: "defaults()的已应用设置；自动检查默认开启；参数省略保现值", Save: "应用settings；规范化候选保存成功后发布，探测仅当前运行", SaveFailure: "旧有效磁盘及已应用设置保持，保原草稿/实际前缀，原执行失败", Restore: "直接安装settings与独立草稿；不提交、不探测、不续任务"},
	stateRepositoryPreferences: {ID: string(stateRepositoryPreferences), Owners: []string{"repository", "application-settings"}, Fields: []string{"repositories", "layout"}, Default: "defaults()/新仓库空收藏、原排序与侧栏偏好", Save: "原settings按仓库身份键及workspace v2；收藏增删/排序与真实逆向以既有Version1配对快照保存，实际发布后同步checkpoint", SaveFailure: "准备/设置失败保原模型与栈；发布后会话失败保真实前缀/配对候选并明确失败", Restore: "按实际settings hash直接安装偏好/排序/真实栈，未发布origin/latest不虚构；不重放收藏、移动、筛选或组合"},
	stateWorkspace:             {ID: string(stateWorkspace), Owners: []string{"repository", "page", "file", "current-run"}, Fields: []string{"repositories", "activeRepository", "activePage", "panels"}, Default: "newPage/新仓库默认页与空集合；既有现场优先", Save: "原workspace v2/catalog/最近记录；草稿和阅读独立捕获", SaveFailure: "旧有效快照保留，原根实际前缀及失败可查询", Restore: "独立快照安装后必要只读重建；不重放创建/关闭/切换/焦点"},
	stateHistory:               {ID: string(stateHistory), Owners: []string{"repository", "page", "current-run"}, Fields: []string{"repositories.pages.historyWindow", "repositories.pages.selectionState", "repositories.pages.appliedQuery", "repositories.pages.inputDrafts"}, Default: "newPage与defaults()的历史批量/自动限额；草稿、已应用Query分离", Save: "原workspace v2保存查询、选择/范围/fold和锚点；真实Undo按仓库保存", SaveFailure: "主读取未成功不换已应用查询/逆向；配对保存失败保真实前缀", Restore: "原count/目标/阅读快照直接安装与读取；丢advance/record/MRU/旧操作"},
	stateFileReading:           {ID: string(stateFileReading), Owners: []string{"page", "file", "current-run"}, Fields: []string{"repositories.pages.reading", "repositories.pages.comparison", "repositories.pages.filesView", "repositories.pages.selectedTarget", "repositories.pages.displayedTarget"}, Default: "newPage原比较/changes/右侧/原文件阅读默认；省略保当前应用值", Save: "原workspace v2的模式、侧、预览/阅读/文件选中；pending与正文资源不保存", SaveFailure: "保最后已应用目标/正文及旧有效快照，原执行报告真实前缀", Restore: "按保存目标独立读取/安装，再恢复阅读；不提交pending、不请求焦点"},
	stateTabLayout:             {ID: string(stateTabLayout), Owners: []string{"application-settings"}, Fields: []string{"repositories.pages.historyColumns", "repositories.pages.filesColumns", "repositories.pages.searchColumns", "repositories.pages.blameColumns", "repositories.pages.diffSplitPercent", "repositories.pages.commitInfoHeight", "repositories.pages.searchSplitPercent", "repositories.pages.collaboration"}, Default: "使用各标签类型的默认列布局和分隔尺寸", Save: "松手或恢复默认时写入工作区顶层，同类型跨仓库共用", SaveFailure: "保留上一份有效快照，报告已应用的布局，可重试保存", Restore: "直接安装共享布局，旧工作区优先继承活动标签的自定义值"},
	statePageListReading:       {ID: string(statePageListReading), Owners: []string{"page"}, Fields: []string{"repositories.pages.reading", "repositories.pages.collaboration"}, Default: "新页面列表默认从顶部阅读", Save: "在工作区保存现有的列表阅读位置", SaveFailure: "保留上一份有效工作区快照和本次已发布位置", Restore: "直接安装所在页的阅读位置，不重放双击或选择"},
	stateReader:                {ID: string(stateReader), Owners: []string{"page", "file", "current-run"}, Fields: []string{"readers", "repositories.pages.reading", "diagnostics", "commandOutput", "commandDefinitions"}, Default: "各所属文档唯一Reading默认；原生组件私有IME/光标/Undo", Save: "原页面/文件或所属面板的Reading；原生姿态仅受限回收", SaveFailure: "保旧有效快照和实际Reading前缀；失败不改变其它文档", Restore: "直接安装原文档Reading，不执行查找/跳行/折叠命令"},
	stateNavigator:             {ID: string(stateNavigator), Owners: []string{"application-settings", "repository", "current-run"}, Fields: []string{"navigator", "repositories"}, Default: "空输入/当前选择与defaults()的最近项限制", Save: "原workspace面板输入/阅读；settings最近/搜索记录只消费实际事实", SaveFailure: "保当前实际前缀及旧有效磁盘，报告失败", Restore: "只装面板/最近记录，不激活结果或推进轨迹"},
	stateSettingsDraft:         {ID: string(stateSettingsDraft), Owners: []string{"application-settings", "current-run"}, Fields: []string{"settingsForm", "settingsNumbers", "inputDrafts", "panels", "sshProbe"}, Default: "settingsDraftFor/defaults()；打开时从已应用值准备独立草稿；category缺省general，切分类保留整份草稿", Save: "原workspace inputs/面板姿态及SettingsCategory；分类仅保存会话，不写settings；仅明确apply/configure保存应用settings", SaveFailure: "草稿保留，旧已应用设置和有效文件保持", Restore: "直接装草稿/原生阅读，不提交/探测/焦点或连接"},
	stateTheme:                 {ID: string(stateTheme), Owners: []string{"application-settings", "current-run"}, Fields: []string{"themes", "themePreview", "panels", "settingsForm"}, Default: "defaults()原主题/主题编辑初值；草稿/预览/已应用调色板分离", Save: "原settings、主题目录文件及workspace编辑草稿/阅读；导出仅显式目标", SaveFailure: "保旧有效主题/设置与未提交草稿；已完成外部前缀如实报告", Restore: "直接安装主题/草稿，Context只拿值副本；不apply/preview/save/import/export"},
	stateCatalog:               {ID: string(stateCatalog), Owners: []string{"application-settings", "repository", "current-run"}, Fields: []string{"catalog", "repositories", "draftForms", "sshConnections"}, Default: "原repocatalog默认/来源身份及空独立草稿；活动Binding只当前运行", Save: "原catalog存储及workspace面板草稿；验证成功后正式提交", SaveFailure: "原条目/有效文件保持，保实际前缀/草稿；原执行失败", Restore: "直接安装catalog与草稿；不探测/连接/提交来源，不借旧Binding续任务"},
	stateLog:                   {ID: string(stateLog), Owners: []string{"application-settings", "current-run"}, Fields: []string{"diagnostics", "readers", "panels"}, Default: "原logconsole defaults和空已加载结果；阅读/过滤独立", Save: "原settings/workspace日志偏好、过滤和Reading；正文任务/PID不保存", SaveFailure: "原有效配置保持；清理/导出等外部实际前缀独立报告", Restore: "直接装偏好/阅读，必要独立读取；不重放清理、复制或旧跟随任务"},
	stateOperations:            {ID: string(stateOperations), Owners: []string{"application-settings", "current-run"}, Fields: []string{"operations", "panels", "diagnostics"}, Default: "原operation/logconsole初值及实际历史记录", Save: "原operation存储和workspace面板过滤/阅读；记录只消费实际收据/终态", SaveFailure: "保真实已完成前缀及旧文件，明确记录保存失败", Restore: "直接装历史及面板；不重执行记录、不重放清空/诊断打开"},
	stateCommandPanel:          {ID: string(stateCommandPanel), Owners: []string{"current-run"}, Fields: []string{"commandForm", "commandOutput", "commandLibrary", "commandSequences", "panels", "notifications"}, Default: "原表单/空结果和面板默认；通知历史为空并收起", Save: "原workspace表单/阅读及最近50条通知历史；执行、当前弹出和通知展开不保存", SaveFailure: "保未提交参数和真实执行前缀、旧有效快照", Restore: "直接安装只读历史及原表单/阅读，不重弹通知、执行选中命令或继续组合"},
	stateDefinitions:           {ID: string(stateDefinitions), Owners: []string{"application-settings", "current-run"}, Fields: []string{"commandDefinitions", "userShortcuts", "readers", "commandLibrary"}, Default: "原定义目录/空新建草稿；Source与Reading唯一Core归属", Save: "原定义存储与workspace草稿/阅读；明确save才保存定义和绑定", SaveFailure: "保原已保存定义/绑定、未提交Source和实际前缀", Restore: "直接安装定义/草稿/阅读；不保存草稿、不执行组合/步骤"},
	stateUpdate:                {ID: string(stateUpdate), Owners: []string{"application-settings", "current-run"}, Fields: []string{"updates", "restart", "panels", "activity.updateAvailable", "notifications"}, Default: "原selfupdate状态机；自动检查开启；当前任务、候选与提醒记录默认为空", Save: "原事务journal与备份；按渠道和源保存最近检查、最后成功时间、远程可用版本和提醒去重；通知历史随workspace", SaveFailure: "原事务按真实验证/回滚结算；检查失败保留远程候选并撤销旧本地候选，本地复核失败保留原事务；去重写入失败不发新提醒", Restore: "直接恢复已观察版本和历史；无下载能力和待执行操作；调度和健康确认归启动生命周期"},
	stateAbout:                 {ID: string(stateAbout), Owners: []string{"current-run"}, Fields: []string{"panels.about", "about", "appVersion", "build", "channel"}, Default: "面板关闭；版本、构建、渠道和发布说明来自运行中的应用包", Save: "面板与滚动位置不保存；浏览器交接只记录真实收据", SaveFailure: "无法读取发布说明时仍显示版本与链接；浏览器交接失败报告实际错误", Restore: "每次启动读取当前包内说明；重新打开从顶部阅读，不重放链接"},
	stateExternalOutput:        {ID: string(stateExternalOutput), Owners: []string{"current-run"}, Fields: []string{"exportNotice", "commandOutput", "panels"}, Default: "无待执行复制/导出；显式冻结原目标/载荷", Save: "只显式外部目标/实际收据；原面板关闭/Reading沿原workspace", SaveFailure: "真实外部完成前缀保留；失败不得伪造输出或删除用户数据", Restore: "不重放复制/导出/对话框，不保存资源任务"},
	stateRepositoryBrowser:     {ID: string(stateRepositoryBrowser), Owners: []string{"application-settings", "current-run"}, Fields: []string{"repositoryBrowser", "catalog"}, Default: "关闭；直接打开时从本地开始，管理选择沿原草稿来源；名称升序、无过滤、隐藏点目录，默认无历史", Save: "成功读取的目录按来源保存；确认管理选择只填写原草稿，草稿沿管理面板保存", SaveFailure: "读取失败保留同一来源上次目录；历史保存失败保留当前目录与原历史；过期草稿不提交", Restore: "重启加载历史及原管理草稿，浏览面板默认关闭，不重放目录读取或选择"},
	stateUndo:                  {ID: string(stateUndo), Owners: []string{"repository", "page", "file", "current-run"}, Fields: []string{"repositories.undo", "repositories.pages", "commandSequences"}, Default: "原真实逆向栈/端点；不从记录文字推导", Save: "原workspace/settings及paired snapshot的真实载荷和组合完成前缀", SaveFailure: "保真实已应用前缀与可恢复配对证据，明确失败，不吞入新草稿", Restore: "独立安装栈/值与只读重建，不自动执行Undo/Redo或续组合"},
	stateTasks:                 {ID: string(stateTasks), Owners: []string{"current-run"}, Fields: []string{"jobs", "updates", "diagnostics", "commandSequences"}, Default: "当前运行无旧任务；原execution/target/job代次/Binding限定寿命", Save: "不保存任务/取消意图为待执行动作；实际记录按原operation存储", SaveFailure: "保实际事实与原事务取消结算，不伪造业务成功", Restore: "不恢复旧执行/PID/取消请求；独立读取按保存目标重新取得资源"},
	stateVersionFiles:          {ID: string(stateVersionFiles), Owners: []string{"page", "current-run"}, Fields: []string{"versionFiles", "repositories.pages"}, Default: "原文件候选默认类型/空筛选，原版本目标与草稿分离", Save: "原workspace候选面板目标、筛选/布局及阅读；cache/任务不保存", SaveFailure: "保原应用候选/旧快照及未提交输入，原执行失败", Restore: "直接装面板/目标，必要独立只读重建，不激活文件或续旧任务"},
}
var commandResultContracts = map[commandResultContract]UICommandResultContract{
	resultExecution:     {ID: string(resultExecution), Effects: []string{"git.*", "ssh.*", "settings.*", "catalog.execution.synced"}, TaskPolicies: []string{"read"}, Tasks: "原执行配置意图/设置scene与冻结探测资源；成功后同步真实catalog默认项", Notification: "git/ssh实际探测、settings已保存和catalog同步分步事实；失败保真实前缀"},
	resultSequence:      {ID: string(resultSequence), Effects: []string{"sequence.*"}, TaskPolicies: []string{"sequence-barrier"}, Tasks: "原编译计划唯一sequence屏障；每个子步骤继续自己的完整注册合同，不借父级执行业务", Notification: "只汇总真实子收据/完成前缀和终态；根协调关闭沿原执行"},
	resultObservation:   {ID: string(resultObservation), Effects: []string{}, TaskPolicies: []string{}, Tasks: "none:observation", Notification: "独立只读Data/查询错误；不生成业务成功收据"},
	resultCollaboration: {ID: "collaboration", Effects: []string{"collaboration.*"}, TaskPolicies: []string{"read"}, Tasks: "atomic local store; cancellable anchor navigation and derived Git branch reads", Notification: "durable revision and explicit target"},
	resultAuxiliary:     {ID: string(resultAuxiliary), Effects: []string{"panel.*", "command.*", "commands.*", "operations.*", "settings.*", "activity.*", "toolbar.*", "titlebar.*", "automation.*", "repository.draft.*", "repository.inputs.*", "repository.browse.*", "catalog.draft.applied", "repo.draft.*", "ssh.draft.*", "message.*", "navigation.*", "navigator.*", "version-files.*", "log.*"}, TaskPolicies: []string{"read"}, Tasks: "原执行的明确文件/领域读取；快照与派生读取另属所属生命周期", Notification: "实际receipt和原根终态；失败/取消/已完成前缀分开"},
	resultReading:       {ID: string(resultReading), Effects: []string{"page.*", "history.*", "reading.*", "file.*", "files.*", "directory.*", "sidebar.*", "version-files.*", "search.*", "blame.*", "diff.*", "layout.*", "focus.*", "editor.*", "markdown.*", "image.*"}, TaskPolicies: []string{"read"}, Tasks: "原execution+原parent+原target/version/job.seq+冻结Binding；必需读取取消封闭原根", Notification: "具体结果沿原任务发布；失败/迟到不改替换目标，快照安装无根"},
	resultSelection:     {ID: string(resultSelection), Effects: []string{"history.*", "file.*", "page.*", "reading.*", "search.*", "blame.*", "directory.*"}, TaskPolicies: []string{"read"}, Tasks: "原执行/目标的明确读取或精确同根复用；晚到及取消失效", Notification: "选择实际前缀与后续读取成功/失败分别通知，不把调用或UI摘要当成功"},
	resultRepository:    {ID: string(resultRepository), Effects: []string{"tag.*", "message.opened", "repository.*", "worktree.*", "page.*", "history.*", "file.*", "reading.*", "directory.*", "sidebar.*", "search.*", "blame.*", "version-files.*", "navigation.*", "settings.*", "git.*", "ssh.*", "execution.*"}, TaskPolicies: []string{"read"}, Tasks: "原执行/页面/来源/版本和冻结Binding；独立恢复另有端口", Notification: "原根收据及实际终态；已重建/已关闭前缀如实保留"},
	resultPreferences:   {ID: string(resultPreferences), Effects: []string{"favorite.*", "sidebar.*", "search.records.*", "search.record.*", "search-records.*"}, TaskPolicies: []string{}, Tasks: "同步准备/保存/实际发布；不自动启动Git读取", Notification: "保存失败与实际应用前缀按原根通知；无变化不伪造变化"},
	resultReader:        {ID: string(resultReader), Effects: []string{"reader.*"}, TaskPolicies: []string{}, Tasks: "只操作已加载原文档；派生渲染归文件/页面生命周期，不建资源命令根", Notification: "原文档/参数/内容版本核对后实际发布，拒绝旧候选/原生确认"},
	resultCatalog:       {ID: string(resultCatalog), Effects: []string{"panel.opened", "panel.refreshed", "catalog.*", "profile.*", "connection.*", "execution.*", "repository.*", "worktree.*", "page.*", "history.*", "file.*", "reading.*", "directory.*", "sidebar.*", "version-files.*", "ssh.*", "search.context.target.applied"}, TaskPolicies: []string{"read"}, Tasks: "原Store/来源/目标与冻结Binding；只原必需任务或明确事务结算", Notification: "实际保存、读取、取消/部分完成与终态逐步归原根"},
	resultTheme:         {ID: string(resultTheme), Effects: []string{"theme.*", "settings.*"}, TaskPolicies: []string{"read"}, Tasks: "文件对话框/IO明确原执行归属；取消不apply草稿", Notification: "真实保存/导入/预览事实及原根终态；附带关闭同根"},
	resultExternal:      {ID: string(resultExternal), Effects: []string{"clipboard.*", "file.exported", "export.*", "artifact.export.*", "about.link.opened", "ssh.help.opened"}, TaskPolicies: []string{"read"}, Tasks: "原冻结载荷/目标/Binding及受限handoff；取消/失败结算原资源", Notification: "以实际外部交接完成为准；部分/失败不冒充成功，不要求Undo"},
	resultCancel:        {ID: string(resultCancel), Effects: []string{"task.*", "panel.task.*", "update.*", "log.*"}, TaskPolicies: []string{}, Tasks: "只取消原任务/代次；读取封闭，事务等待实际结果；不创建无关任务", Notification: "取消请求与被取消原根终态分开，保真实已完成前缀"},
	resultUndo:          {ID: string(resultUndo), Effects: []string{"history.*", "favorite.*", "sidebar.*", "search.*", "undo.*", "redo.*", "page.*", "repository.*", "reading.*", "file.*", "directory.*", "navigation.*", "workspace.*"}, TaskPolicies: []string{"read"}, Tasks: "固定原Store/栈端点/载荷/Binding；读取成功后移栈，事务取消守原屏障", Notification: "原逆向根/子步骤的实际效果，失败/取消/保存前缀与终态明确"},
	resultUpdate:        {ID: string(resultUpdate), Effects: []string{"panel.opened", "panel.refreshed", "update.*", "app.restart.*"}, TaskPolicies: []string{"read", "transaction"}, Tasks: "原update/restart意图/代次；事务取消等待实际验证/回滚/退出释放", Notification: "退出换包以 staged 记录交接，以新版实际校验和会话恢复确认健康。框架重启只记录请求，普通重启记录实际创建的进程"},
	resultLog:           {ID: string(resultLog), Effects: []string{"panel.opened", "panel.refreshed", "log.*", "task.*", "reader.*"}, TaskPolicies: []string{"read"}, Tasks: "原store/run/console intent与任务；恢复独立，迟到拒绝", Notification: "只实际console结果与外部交接；失败/取消/PID释放归原任务"},
	resultDefinitions:   {ID: string(resultDefinitions), Effects: []string{"definition.*", "command.*", "commands.*", "sequence.*"}, TaskPolicies: []string{}, Tasks: "Source编辑同步；执行仅原编译计划/子根/任务，恢复不执行", Notification: "实际Source接受/保存/组合前缀及终态；原生InputVersion只组件确认"},
}

func (c commandContract) validate(query bool) error {
	availability, ok := commandAvailabilityProfiles[c.availability]
	if !ok || len(availability.rules) == 0 {
		return fmt.Errorf("missing command availability contract")
	}
	for _, rule := range availability.rules {
		if rule == nil {
			return fmt.Errorf("missing command availability rule")
		}
	}
	states := []commandStateContract{c.state}
	if !query {
		states = append(states, stateCompanions)
	}
	for _, id := range states {
		s, ok := commandStateContracts[id]
		if !ok || len(s.Owners) == 0 || len(s.Fields) == 0 || s.Default == "" || s.Save == "" || s.SaveFailure == "" || s.Restore == "" {
			return fmt.Errorf("missing state/default/save/restore contract")
		}
		for _, field := range s.Fields {
			if !commandStateFieldExists(reflect.TypeFor[UIStateSnapshot](), strings.Split(field, ".")) {
				return fmt.Errorf("missing UI state field: %s", field)
			}
		}
		for _, owner := range s.Owners {
			if !slices.Contains([]string{"application-settings", "repository", "page", "file", "current-run"}, owner) {
				return fmt.Errorf("invalid state owner: %s", owner)
			}
		}
	}
	r, ok := commandResultContracts[c.result]
	if !ok || r.Effects == nil || r.TaskPolicies == nil || !query && len(r.Effects) == 0 || r.Tasks == "" || r.Notification == "" {
		return fmt.Errorf("missing actual effect/task/result contract")
	}
	if query && (c.state != stateObservation || c.result != resultObservation) || !query && c.result == resultObservation {
		return fmt.Errorf("query/action contract mismatch")
	}
	for _, kind := range r.Effects {
		if !validCommandEffectRule(kind) {
			return fmt.Errorf("invalid actual effect contract: %s", kind)
		}
	}
	for _, policy := range r.TaskPolicies {
		if !slices.Contains([]string{"read", "transaction", "sequence-barrier"}, policy) {
			return fmt.Errorf("invalid task policy: %s", policy)
		}
	}
	if query && (len(r.Effects) > 0 || len(r.TaskPolicies) > 0) {
		return fmt.Errorf("query declares business effects or tasks")
	}
	return nil
}

func commandStateFieldExists(t reflect.Type, path []string) bool {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	if len(path) == 0 {
		return true
	}
	if t.Kind() != reflect.Struct {
		return false
	}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if strings.Split(f.Tag.Get("json"), ",")[0] == path[0] {
			return commandStateFieldExists(f.Type, path[1:])
		}
	}
	return false
}
func (c commandContract) info() UICommandContract {
	info := UICommandContract{Availability: string(c.availability), State: commandStateContracts[c.state], Result: commandResultContracts[c.result]}
	if c.result != resultObservation {
		info.Ancillary = []UICommandStateContract{commandStateContracts[stateCompanions]}
		info.Result.Effects = append(slices.Clone(info.Result.Effects), commandAncillaryEffects...)
	}
	return info.clone()
}
func (v UICommandContract) clone() UICommandContract {
	v.State.Owners, v.State.Fields = slices.Clone(v.State.Owners), slices.Clone(v.State.Fields)
	v.Ancillary = slices.Clone(v.Ancillary)
	for i := range v.Ancillary {
		v.Ancillary[i].Owners = slices.Clone(v.Ancillary[i].Owners)
		v.Ancillary[i].Fields = slices.Clone(v.Ancillary[i].Fields)
	}
	v.Result.Effects, v.Result.TaskPolicies = slices.Clone(v.Result.Effects), slices.Clone(v.Result.TaskPolicies)
	return v
}

var commandAncillaryEffects = []string{"panel.closed", "panel.focus.deferred", "settings.closed", "titlebar.usage.saved", "task.cancel.requested", "panel.task.cancel.requested"}

func validCommandEffectRule(rule string) bool {
	if strings.HasSuffix(rule, ".*") {
		rule = strings.TrimSuffix(rule, ".*")
	}
	return stableBuiltinCommandID(rule)
}

func (r UICommandResultContract) allowsEffect(kind string) bool {

	for _, rule := range r.Effects {
		if rule == kind || strings.HasSuffix(rule, ".*") && strings.HasPrefix(kind, strings.TrimSuffix(rule, "*")) {
			return true
		}
	}
	return false
}
func (r UICommandResultContract) allowsTask(policy taskCancellationPolicy) bool {
	mode := "read"
	if policy == settleCanceledTransaction {
		mode = "transaction"
	}
	return slices.Contains(r.TaskPolicies, mode)
}

func (c commandContract) allowsAsync() bool {
	for _, policy := range commandResultContracts[c.result].TaskPolicies {
		if policy == "read" || policy == "transaction" {
			return true
		}
	}
	return false
}
