package main

// Keep command spellings shared. Only the descriptions vary by language.
func objectHelp(lang string) string {
	text := func(zh, en string) string {
		if lang == "zh" {
			return zh
		}
		return en
	}
	return `xggitctl [--state-dir DIR] [--instance UUID] COMMAND [--json]
  guide [--lang zh|en]     ` + text("先读 AI 共读指南，可离线使用", "Start here for the offline AI review guide") + `
  feedback --help          ` + text("status 中 feedback.enabled 为 true 时，遇到 CLI 障碍可提交本机反馈", "If status shows feedback.enabled=true, report CLI difficulties locally") + `
  --help [--lang zh|en]    ` + text("命令一览", "Command reference") + `
` + text("在运行中的 xggit 打开「设置 → 命令行与自动化」。Git 操作只读。", "Enable Settings → Command Line & Automation in xggit. Git access is read-only.") + `

` + text("观察与读取（不切换窗口）", "Observe and read without navigating") + `
  status [--brief] | repo list [--opened] [--include sources]
  repo resolve --path . | page list
  ui state [--page ID] [--include targets,panels,focus,actions,jobs,find,search,history,files,diff,comparison]
           [--selection [--around N] | --visible | --lines N-M [--side old|new]]
  history list [--ref REV] [--query TEXT | --expr EXPR] [--unfiltered] [--limit N] [--path PATH] [--follow]
  commit show REV | commit files REV [--parent N] [--stat]
  file list [--rev REV] [--all | --limit N --cursor CURSOR]
    ` + text("当前文件栏用 file list --all。手动分页每页 1–200 项，cursor_expired 时从头重查。", "Use file list --all for the current pane. Manual pages hold 1–200 items. Restart on cursor_expired.") + `
  file read PATH... [--rev REV | --version index|worktree] [--all]
  file read PATH [--lines N-M] | file read PATH... --offset N --length N [--format hex|base64]
    ` + text("多个路径按顺序返回 items，逐项检查 status 和 complete。--all 自动拼接超长行。", "Multiple paths return ordered items. Check each status and complete. --all joins long lines.") + `
    ` + text("二进制或文本均可按字节读。偏移从 0 开始，长度 1–32768，默认十六进制。", "Read binary or text bytes with a zero-based offset and length 1–32768. Hex is the default.") + `
  diff read --at-ref URI [--cursor CURSOR] | diff read OLD NEW --path PATH
  diff files OLD NEW | workspace list [--scope staged|unstaged|untracked|all]
    ` + text("已跟踪文件的净变化用 HEAD WORKTREE，已暂存用 HEAD INDEX，未暂存用 INDEX WORKTREE。未跟踪另查 workspace list --scope untracked。", "Tracked changes: HEAD WORKTREE (net), HEAD INDEX (staged), INDEX WORKTREE (unstaged). For untracked files use workspace list --scope untracked.") + `
    ` + text("文件、差异和 workspace list 加 --all --json 合并各页（最多 256 页、8 MiB），用程序核对记录，勿目测。", "For file reads, diffs and workspace list use --all --json to combine pages (up to 256 pages, 8 MiB). Check records with code, not by eye.") + `
  branch list | tag list | worktree list | blame read PATH [--rev REV]
    ` + text("tag list 按 targetType 返回提交或标签详情地址，使用 read URI 读取。", "tag list returns commit or tag details addresses by targetType. Follow each address with read URI.") + `
  inspect URI | read URI | resolve URI
  git read --repo ID --commit FULL_OID [--path PATH [--patch]]
  git read --at-ref SOURCE_REF    ` + text("行引用已固定侧别与范围", "Line references include side and range") + `

` + text("导航（默认等待，--no-wait 返回 operationId）", "Navigate (waits by default, --no-wait returns operationId)") + `
  repo switch ALIAS | page switch ID | page top | page refresh | back | forward
  history                      ` + text("仅回主历史", "Return to main history without changing selection") + `
  history latest               ` + text("选中主历史筛选后的首条提交", "Select the first filtered commit in main history") + `
  history head | history select REV | history next | history prev
  commit open REV | workspace | file blame PATH [--rev REV]
  compare OLD NEW [--path PATH] [--side old|new --lines N-M]
    ` + text("工作区比较需指定 --path，查看整个工作区用 workspace。", "Working comparisons require --path. Use workspace for the whole working tree.") + `
  file select PATH | file next | file prev | file open PATH --rev REV [--line N]
    ` + text("相同目标按需恢复原页，省略行号保留位置。单文件范围在重启后保留。", "Matching tabs load on demand. Omit the line to keep your position. Single-file tabs keep their scope after restart.") + `
  open URI | ui open URI | ui result OPERATION_ID
  ui show REF --wait
  mark URI [--label TEXT]      ` + text("标记当前展示的文件或差异行", "Mark a line range in the displayed file or diff") + `
  ui mark list | ui mark set --at REF [--label TEXT] | ui mark clear GROUP_ID --revision N
  ` + text("清除时使用 ui mark list 返回的组级 groupId 和 revision。", "Clear a group using its groupId and revision from ui mark list.") + `

` + text("历史搜索（读结果用 history list，下面的操作会改变前台界面）", "History search (read with history list, the following actions change the foreground view)") + `
  ui state --include search,find --json
  ui find set --query TEXT | ui find next|previous | ui find mode filter|locate | ui find convert
  ui find set --expr '/message fix' --wait
  ui filter set --expr '(/author Alice OR /author Bob) AND NOT /message revert' --wait
  ui find|filter add --expr EXPR [--join and|or] | replace INDEX --expr TERM
  ui find|filter remove INDEX | exclude INDEX | join INDEX --join and|or | group FIRST:LAST
  ui find|filter ungroup GROUP | negate-group GROUP | remove-group GROUP | clear | cancel | retry
  ui background pause|resume|retry|hide
  ` + text("定位表达式未写完时请先补全。取消或失败后，执行 ui find retry --wait 或修改条件再跳转。", "Complete the find expression before navigating. After cancellation or failure, run ui find retry --wait or change the terms.") + `
  ` + text("set 替换全部条件，add 默认 AND。convert 将定位与原筛选取交集。序号从 0 起，GROUP 取 groups[].target。", "set replaces all terms. add defaults to AND. convert intersects locate with the filter. Use zero-based indices and groups[].target for GROUP.") + `
  ` + text("历史支持 /all /message /author /committer /hash /ref /path /date /change 和 /regex。括号优先，然后 NOT、AND、OR。", "Use /all /message /author /committer /hash /ref /path /date /change and /regex. Parentheses bind first, then NOT, AND, OR.") + `
  ` + text("mode 是窗口模式，scope 标明计数范围。在定位中筛选会保留定位，--wait 同时等定位重算。", "mode is the visible editor. scope identifies the count. Filtering keeps locate active. --wait includes the new locate scan.") + `
  ` + text("ui find 和 ui filter 默认立即返回。--wait 最多等 8 秒，超时后查 ui state --include search，勿重复追加。", "ui find and ui filter return immediately by default. --wait waits up to 8 seconds. On timeout check ui state --include search before any further edits.") + `

` + text("协作（创建、回复和更新会写入讨论）", "Collaboration (create, reply and update publish changes)") + `
  todo list [--repo ALIAS] [--status open] [--query TEXT] [--limit 1..20] | todo show REF [--source] | todo open REF
  todo create --title TITLE [--body-file FILE] [--request-key KEY]
  todo create --at-ref SOURCE_REF --body-file FILE   ` + text("发表代码话题", "Publish a code discussion (thread)") + `
  todo update REF --if-revision N --add-item REF --request-key KEY
  todo reply REF [--parent COMMENT_REF] --body-file FILE --request-key KEY
  author list [--repo ALIAS] | receipt get --repo ALIAS --request-key KEY
  ` + text("--body-file - 从标准输入读取正文。将 sourceRef 传给 --at-ref 或 ui mark set --at。", "Use --body-file - for stdin. Pass sourceRef to --at-ref or ui mark set --at.") + `

` + text("仓库设置", "Repository settings") + `
  repo alias OLD NEW           ` + text("修改已保存的别名（小写字母、数字、- 和 _）", "Rename a saved alias (lowercase letters, digits, - and _)") + `

` + text("地址（在 shell 中加引号，省略别名时使用前台仓库）", "Addresses (quote in shell, omit alias for the active repo)") + `
  xggit://app/info                 xggit://app/repositories
  xggit://ui/current               xggit://ui/current/list/selection
  xggit://demo/ui/history/latest   xggit://demo/ui/current/files
  xggit://demo/git/commit/HEAD     xggit://git/commits?repo=/path/to/repo
  xggit://git/blob/README.md?rev=HEAD#L1-L3
  xggit://git/diff/README.md?commit=HEAD&side=old#L1
  xggit://demo/collab/todos         xggit://demo/collab/todo/12
  read xggit://other/collab/todos --json

` + text(`--repo ALIAS|ID|PATH|SSH 指定已登记仓库。跨仓打开前先切仓。
--if-view TOKEN 校验前台，历史搜索操作用 search.viewToken，其他定位用 find.viewToken。
分页时用原命令加 --cursor NEXT_CURSOR。自动化使用 --json。
`, `--repo ALIAS|ID|PATH|SSH selects a registered repo. Switch before opening across repos.
--if-view TOKEN checks the foreground. Use search.viewToken for history search actions and find.viewToken for other lists.
Read nextCursor with the original command and --cursor. Use --json for automation.
`)
}
