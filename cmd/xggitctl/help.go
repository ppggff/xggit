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
  ui state [--page ID] [--include targets,panels,focus,actions,jobs,find,history,files,diff,comparison]
           [--selection [--around N] | --visible | --lines N-M [--side old|new]]
  history list [--ref REV] [--query TEXT] [--unfiltered] [--limit N] [--path PATH] [--follow]
  commit show REV | commit files REV [--parent N] [--stat]
  file list [--rev REV] | file read PATH... [--rev REV | --version index|worktree] [--all]
  file read PATH [--lines N-M] | file read PATH... --offset N --length N [--format hex|base64]
    ` + text("多个路径按顺序返回 items，逐项检查 status 和 complete。--all 自动拼接超长行。", "Multiple paths return ordered items. Check each status and complete. --all joins long lines.") + `
    ` + text("二进制或文本均可按字节读。偏移从 0 开始，长度 1–32768，默认十六进制。", "Read binary or text bytes with a zero-based offset and length 1–32768. Hex is the default.") + `
  diff read --at-ref URI [--cursor CURSOR] | diff read OLD NEW --path PATH
  diff files OLD NEW | workspace list [--scope staged|unstaged|untracked|all]
    ` + text("已跟踪文件的净变化用 HEAD WORKTREE，已暂存用 HEAD INDEX，未暂存用 INDEX WORKTREE。未跟踪另查 workspace list --scope untracked。", "Tracked changes: HEAD WORKTREE (net), HEAD INDEX (staged), INDEX WORKTREE (unstaged). For untracked files use workspace list --scope untracked.") + `
    ` + text("文件、差异和 workspace list 加 --all --json 合并各页（最多 256 页、8 MiB），用程序核对记录，勿目测。", "For file reads, diffs and workspace list use --all --json to combine pages (up to 256 pages, 8 MiB). Check records with code, not by eye.") + `
  branch list | tag list | worktree list | blame read PATH [--rev REV]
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
  open URI | ui open URI | ui result OPERATION_ID
  ui show REF --wait | ui find set --query TEXT | ui find next|previous | ui find mode filter|locate
  mark URI [--label TEXT]      ` + text("标记当前展示的文件或差异行", "Mark a line range in the displayed file or diff") + `
  ui mark list | ui mark set --at REF [--label TEXT] | ui mark clear GROUP_ID --revision N
  ` + text("清除时使用 ui mark list 返回的组级 groupId 和 revision。", "Clear a group using its groupId and revision from ui mark list.") + `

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
--if-view TOKEN 校验前台，ui find 用 find.viewToken。
分页时用原命令加 --cursor NEXT_CURSOR。自动化使用 --json。
`, `--repo ALIAS|ID|PATH|SSH selects a registered repo. Switch before opening across repos.
--if-view TOKEN checks the foreground. For ui find use find.viewToken.
Read nextCursor with the original command and --cursor. Use --json for automation.
`)
}
