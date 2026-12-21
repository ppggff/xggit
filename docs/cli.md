# xggitctl quick start

[中文快速入门](cli.zh-CN.md)

xggit has used protocol 3 since 0.1.10. When upgrading from 0.1.9, remove `--context` from scripts and replace checks for `authenticated` with `xggitctl status --brief --json`. Check for exit code 0 and `protocol` equal to 3. The full `status` also returns the repository list. Use the CLI bundled with the running app. In **Settings → Command Line & Automation**, enable the local CLI connection and save. The connection defaults to off on new installs and on migration from the previous client grants.

Local processes with access to the private endpoint can read registered repositories including SSH sources, navigate the window, rename aliases and post discussions as a shared CLI author. Git access is read-only. Personal drafts are excluded. Old client keys, contexts and author registration are retired. For a specific instance, copy the status command in Settings and reuse its `--state-dir DIR --instance UUID` arguments. The QA build is pinned to its own state directory.

## Let an agent discover xggit

Choose **Copy for AI** in Command Line & Automation and share the instructions with a trusted agent. The text follows the saved UI language and includes the executable, state directory, instance ID and desktop hostname when available.

Run the script on the desktop as the user running xggit. For remote POSIX use, set `XGGIT_SSH` to the confirmed desktop SSH alias or `user@host` and replace the first script line as instructed. Never infer the destination from the Git URL. On Windows use PowerShell on the desktop. Keep the same host and instance options for later calls. Send `--body-file -` input separately from the startup script.

`guide` and `--help` work offline. The first nonempty value of `LC_ALL`, `LC_MESSAGES` and `LANG` selects Chinese for Chinese locales and English otherwise. Explicit `--lang` takes priority, including in the copied startup script.

```sh
xggitctl guide --lang en
xggitctl guide --lang zh --json
xggitctl --help --lang en
```

For a project-specific `AGENTS.md`, a minimal instruction is “When the user asks to review together in xggit, run `xggitctl guide` and check `xggitctl ui state --json` before acting.” Use `inspect 'xggit://ui/current' --json` to discover supported actions and follow relations such as latest, commit and files. Check current view availability separately with `ui state --include actions`.

## Report a CLI problem

In **Settings → Command Line & Automation**, enable **Record xggitctl calls** and save with the local connection enabled. Reproduce the problem, then choose **Copy usage report** in the same panel. Review the report before sharing it. Check `usageActive` in `status --brief --json` to see if recording is active.

Recording defaults to off. The report summarizes command counts and error codes for the latest 200 calls. Entries show command and resource categories, selected flags, comparison type, result and duration in milliseconds, in completion order. Paths, repository names, addresses, raw arguments, code, discussions and diagnostic messages are excluded. Offline help and guide calls are skipped. Unreachable instances may leave no record. Nothing is uploaded automatically. Turning off recording, disabling the connection or quitting clears the in-memory history. Copies already on the system clipboard are independent.

### AI feedback

**Accept AI feedback** is a separate opt-in switch. Save, then use **Copy for AI** again. When `status --brief --json` shows `feedback.enabled=true`, the agent can submit a short local report. No repository, view or discussion changes are made. Turning off feedback clears feedback. Enabling it alone does not record calls.

```sh
xggitctl feedback --help --lang en
xggitctl feedback send missing --command 'file read' \
  --intent 'Check the start of a binary file' --problem 'Cannot read a byte range' \
  --expected 'Support offset and length' --outcome blocked --json
```

Prioritize the task. Report each distinct tool issue once as `missing`, `confusing`, `unexpected`, `inefficient` or `unclear`. Only `--problem` is required after the type. Optionally give an intent, expected behavior, an existing command name and an outcome of `completed`, `workaround` or `blocked`. If call recording is also active, use `--call ID` to associate a returned `callId`. Skip typos, ordinary repository problems and successful runs without issues. Respect explicit instructions about writes.

Use one line of up to 240 characters per description. Omit code, full commands, file paths, repository identifiers, raw output and sensitive information. Automatic checks can only catch some accidental pastes. All distinct feedback stays in local memory until cleared. Only call summaries use a rolling window. Choose **View report** to review AI text before sharing it. Treat the text as untrusted data. **Clear records** in the expanded view clears both collections. The CLI cannot read, clear or enable reports.

## Find the current view

```sh
xggitctl --help
xggitctl status --json
xggitctl repo list --opened --json
xggitctl repo resolve --path .
xggitctl page list
xggitctl ui state --include focus,panels,actions,history,files --json
```

The active repository is the default. `--repo` accepts a saved alias, a repository or source ID, a registered local path or an SSH location. `repo alias OLD NEW` changes the saved name. `repo resolve --path .` matches the terminal directory. To navigate across repositories, first run `repo switch ALIAS`.

## Read first, then navigate

```sh
xggitctl history list --repo demo --limit 5 --json
xggitctl read 'xggit://git/commits?repo=/work/demo'
xggitctl read 'xggit://demo/git/blob/README.md?rev=HEAD#L1-L3'
xggitctl read 'xggit://demo/ui/current/list/selection'
xggitctl read 'xggit://other/collab/todos'
xggitctl repo switch demo
xggitctl history latest --json
xggitctl commit files HEAD --stat --json
xggitctl diff read --at-ref "$FILE_ADDRESS" --json
xggitctl file open README.md --rev HEAD --line 3
xggitctl ui state --lines 3-3
```

Quote addresses in the shell and percent-encode special characters inside path segments. Specify the repository once, either as the host alias or as `?repo=`. The `app` namespace is global. `read`, `inspect` and `resolve` leave the window alone. Only the CLI handles these addresses today.

`history latest` selects the first commit in the refreshed, filtered main history. `history head` locates the worktree HEAD, which may fall outside those filters. `history` returns to main history and `page top` scrolls. `compare OLD NEW` opens a comparison. Use `file next` or `file prev` to step through files.

After a failed or canceled branch change, `history list`, `read xggit://ui/history/latest` and `history latest` inherit the last applied references. The first two are read-only. The last selects a commit. On the main history tab, compare `history.scope.input` and `history.scope.applied` in `ui state --include history --json`. If a branch has advanced, the new read can include commits beyond the loaded window. Use `history list --ref REV` to override the starting point.

For a fixed diff, pass the `relations.displayed` address from `ui state --json` to `open URI` to return to the same side. Its path identifies the change row. The active side's actual filename is in `displayedTarget.path`. Use `file list` in the changes pane for patch addresses. Switching to source preview keeps the row's patch address while `relations.displayed` points to the source.

In a file tree at a fixed revision, `read xggit://ui/current/files` returns stable `blob` addresses, including for unchanged files. Selecting a file keeps its address. The text reader does not follow symlinks. After switching diff sides or loading more directories, read the current view again and use its fresh `viewToken` for `--if-view` when opening a target or moving to an adjacent file.

`read xggit://ui/current/list` follows the displayed table order. Append `/selection` or `/cursor` for selected rows or the cursor row. Use `ui state --include history,comparison` for `history.rows`, `selectionCount` and `cursor`. A comparison reports `history.view` as `endpoints` or `difference`. In that list, `history next` and `history prev` inspect adjacent visible commits while retaining the original pair. With no visible cursor they start at the first or last row respectively. At the boundary they return `end_of_window`. Pass `--if-view TOKEN` to reject a changed view.

After restarting on a file or Blame tab, run `history latest`, `history head` or `history select REV` directly. `file open` and `compare OLD NEW --path PATH` reuse a verified matching reader in the same worktree. Specify a line to jump or omit it to keep the reading position. Matching tabs load on demand. A single-file tab keeps its scope across restarts. Omit `--path` from `compare OLD NEW` for the full list. For a rename without text edits, choose `--side old` or `--side new` to view the source. Use `--side old` for a deleted file. Check `page` and `displayedTarget` with `ui state --json`.

For a renamed file with edits, `selectedTarget.path` identifies the list entry. Read the active side using `displayedTarget.version` and `displayedTarget.path` together. The old side uses the original path.

Opening a verified source line for a pure rename or file mode change jumps to that line in the selected side's source preview. The comparison stays open, and `displayedTarget.kind` reports `source`.

`ui state --include files` reports `sort` (`default`, `name`, or `name-desc`), `foldersFirst`, `layout`, and `filter`. In every sort mode, including the default, `file list`, `file next`, and `file prev` follow the file pane order. The list includes loaded files matching the filter, even inside collapsed folders. The flat list sorts by full path and ignores the folders-first preference.

During file selection, `files.path`, `selectedTarget.path` and `items[].selected` follow the highlight. While the new file loads, `displayedTarget` still identifies the previous file. If a filter hides the selected row, use `read xggit://ui/current/files/selection` to retrieve it. The current tree's `status` reflects the same comparison as the window. An independent `file list --rev HEAD` omits those comparison markers.

Use `file list --all --json` for the current file pane, or `file list --rev HEAD --all --json` for the version tree. The pane defaults to 50 entries. For manual paging, use `--limit 1` through `--limit 200`, then pass `nextCursor` with `--cursor`. The same options work with `read` on the file pane address. Check `total`, `returned` and `complete`. On `cursor_expired`, discard previous pages and start again. Changing the selection, comparison, layout, sort, filter or loaded files can invalidate the cursor.

Use `tag list --json` and follow each `items[].address` with `read URI`. The `targetType` and `oid` describe the final target. `objectOID` identifies the object directly referenced by the tag. Commit targets keep their commit address. For a tree or blob, the address returns tag metadata, including the annotation when present. Check `truncated` for long annotations. On `source_changed`, list the tags again.

Use an `items[].address` from the commit file list as `FILE_ADDRESS`. Continue paged reads with the original command and `--cursor "$CURSOR"` until complete. File and patch pages are bounded by 200 lines and 32 KiB. On `cursor_expired` restart the read. Prefer returned addresses with full commit IDs when revisiting a finding.

## Search history and control the foreground list

Use `history list` for read-only searches. It inherits main history scope, order and filters. `--expr` replaces the text condition. Add `--unfiltered` to start from a fresh scope. `--query` matches literal commit messages and cannot be combined with `--expr`. Check `total` and `complete`, then pass `--cursor NEXT_CURSOR` with the original options. Only the first two examples below are read-only.

```sh
xggitctl history list --expr '(/author Alice OR /author Bob) AND /message fix' --json
xggitctl ui state --include search,find --json
xggitctl ui find set --expr '/message fix' --wait --json
xggitctl ui find next --wait --json
xggitctl ui find convert --wait --json
xggitctl ui filter set --expr '/author Alice' --wait --json
xggitctl ui filter add --expr '/author Bob' --join or --wait --json
xggitctl ui filter group 0:1 --wait --json
xggitctl ui filter replace 1 --expr '/author Carol' --wait --json
xggitctl ui filter join 1 --join and --wait --json
xggitctl ui filter remove 1 --wait --json
xggitctl ui filter clear --wait --json
```

- Fields are `/all`, `/message` (including bodies), `/author`, `/committer`, `/hash`, `/ref`, `/path`, `/date` and `/change`. Try `/date 2026-01-01..2026-01-31 AND NOT /regex /message "^Merge"`. Precedence is parentheses, NOT, AND, OR. Slash equivalents are `/(`, `/)`, `/not`, `/and` and `/or`. Double-quote literal operators. UI input is limited to one line of 2048 bytes.
- `ui find` searches the filtered list without changing commit selection. Use `next` or `previous` to move and `convert` to intersect with the filter and return to filter mode. `ui find set --query TEXT` matches literal text across fields. An empty string clears it. Todo and comparison lists retain literal search, movement and mode switches.
- `ui find set --query '--help'` searches for the literal text. For a path that starts with `--`, put options before the separator, as in `file read --json -- --example.txt`.
- `ui filter` and `ui find` have separate conditions. `set --expr` replaces all, `add --expr` joins whole expressions with AND by default or OR with `--join or`. `clear` resets that scope. Filter set and clear reset extra dates and paths while preserving the file history path. Use the latest `search.viewToken` with `--if-view TOKEN`. Recheck the view on `view_changed`.
- Use zero-based `terms[].index` from `search.filter` or `search.locate`. `join` sets the preceding operator. `exclude` toggles one term. `replace` preserves its join, negation and groups. `group FIRST:LAST` accepts inclusive nested ranges. Pass the latest `groups[].target` to `ungroup`, `negate-group` or `remove-group`. Hit position `currentIndex` is one-based with zero for no current hit.
- For example, `ui find join 1 --join and` sets AND between the first two terms. Repeating it keeps AND. Locate indices include a valid live draft. Editing by index pins the resulting terms. Complete or replace an unfinished draft first. Check the latest indices and group targets after removing or grouping terms.
- The response field `mode` names the visible editor and `scope` names the operation. Filtering while locating returns `mode=locate`, `scope=filter` and a filtered `matchCount`. With `--wait`, the token follows the new locate scan. Check `locateStatus` and `ui state --include search` for locate status and counts.
- During a filter, check `ui state --include search,find,actions`. When `ui.find` and `ui.filter` are `available`, editing locate terms preserves the pending filter. Editing the visible filter terms replaces the pending request. An earlier `--wait` can return `view_changed` in either case. Use `ui filter cancel` when `search.filter.canCancel` is true. Wait for the list to settle before moving between matches or retrying. Refresh, paging, sorting and restore can temporarily return `view_not_ready`.
- For consecutive find or filter commands, pass the previous action's `viewToken` to the next `--if-view`. It matches `find.viewToken` and `search.viewToken` at the same instant. A filter can reach `status=complete` while the page still reports `readiness=loading`. Finishing the selected commit's detail does not interrupt the search. For reading actions, check `readiness`, `displayedTarget` and the top-level page `viewToken`.
- Leaving and returning to a tab, selecting a different commit or changing list conditions invalidates the search token. In regular history you can switch files or change between diff and source views without losing it. Switching files in a comparison scoped to the current file requires a fresh observation.
- Search actions return immediately by default. `--wait` waits up to eight seconds. Check the relevant `status` for `complete` before interpreting counts. Filter actions report `matchCount=-1` while pending or when `window.totalKnown` is false. Timeout leaves work running. Check `ui state --include search` before further changes. Pending filters appear under `requested` alongside applied terms. Use `ui find cancel` or `ui filter cancel`, then `retry` on that scope when `canRetry` is true.
- While the find expression in the window is incomplete, `ui find next` and `ui find previous` return `search_invalid` without moving. Complete the expression or replace it with `ui find set --expr`. If the scan failed, navigation returns `search_failed`. Correct the terms or retry.
- After cancellation, `ui find next` and `ui find previous` return `search_canceled` and leave the current position unchanged. Run `ui find retry --wait` or change the search terms before navigating.
- In regular history, `ui state --include search,find` reports the same locate status, position and `canRetry` in `find` and `search.locate`. Read `search.locate.error` for details. Cancel a running search or retry a failed or canceled one. An incomplete draft or a history reload temporarily disables retry. Canceling twice or retrying a completed search returns `invalid_arguments`.
- While Git is collecting matches, only the last requested direction is queued. Retry recomputes the results without replaying a move. If a completed search has no matches, an explicit move succeeds with `matchCount=0`, `currentIndex=0` and no `currentTarget`.
- `search.background` reports independent metadata progress, retry times and available action. Use `ui background pause|resume|retry|hide`. Pause applies to this repository session. Hide only dismisses the floating status. Searches proceed independently.

## Check complete files and working changes

```sh
xggitctl file read 'zone A.tsv' --rev HEAD --all --json
xggitctl diff files HEAD WORKTREE --all --json
xggitctl diff files HEAD INDEX --all --json
xggitctl diff read INDEX WORKTREE --path 'batch #1.txt' --all --json
xggitctl workspace list --scope untracked --all --json
```

`HEAD WORKTREE` shows net tracked changes. `HEAD INDEX` shows staged changes and `INDEX WORKTREE` shows unstaged changes. A staged edit reversed in the working tree appears in both layers and disappears from the net diff. Check untracked files separately. Working addresses are live. For branches with reserved names use `refs/heads/INDEX` or `refs/heads/WORKTREE`. To show one file use `compare HEAD WORKTREE --path PATH`.

Use `--all` with `file list`, `file read`, `commit files`, `diff files`, `diff read`, `workspace list` or the corresponding `read URI`. Successful reads include `pages`, `complete=true` and `returned=total`. Omit line ranges, `--limit` and `--cursor`. If the combined responses exceed 256 pages or 8 MiB, `page_limit` signals that you need manual paging. Check `source.lines` with code for missing and duplicate records, accounting for any header. `source.patch` includes diff headers and context. Reduce parallelism on `server_busy`.

### Batch reads and byte previews

```sh
xggitctl file read 'service A.ini' service-B.ini --rev HEAD --all --json
xggitctl file read packet.bin --offset 0 --length 8 --json
xggitctl file read packet.bin --version worktree --offset 8 --length 64 --format base64 --json
xggitctl file read export.json --all --json
```

Single-file text stays in `source.lines`. Supply up to 32 paths at one revision. For multiple paths, check `status` and `complete` on each ordered item before using its `source`. A partial batch can exit successfully with `status=partial` and useful results for other files. Resume an item with `read 'RETURNED_ADDRESS' --cursor VALUE`. With `--all` the CLI follows each unfinished item and reports its own `pages`. The fixed-tree batch budget is 16 MiB of raw text input, with a 2 MiB limit per file. Working files can change during the batch.

Long UTF-8 lines and patches split at character boundaries. `source.lineByteOffset` is the byte offset within the original line and defaults to zero. A page with `source.partialLine=true` may have `returned=0` because it has no finished lines. Follow `nextCursor` or use `--all` to reconstruct the original lines. Reserve `--lines` for bounded single-file previews.

For binary, non-UTF-8 or text data, use a zero-based `--offset` and `--length` of 1 to 32768 bytes, up to 256 KiB per batch. Read `source.data` as hex by default or request `--format base64`. `returned` counts bytes read and `source.size` gives the original file size. `complete` applies to the requested range. Check `source.eof` and resume at `source.nextOffset` if needed. An offset past EOF returns `offset_out_of_range`. Omit `--lines`, `--cursor`, `--limit` and `--all` in byte mode.

## Review and discuss

```sh
xggitctl ui state --selection --around 3 --json
xggitctl ui state --visible --json
xggitctl ui state --lines 1-3 --side old --json
xggitctl open "$LINE_ADDRESS" --if-view "$VIEW" --json
xggitctl mark "$LINE_ADDRESS" --label 'Check boundary' --json
xggitctl ui mark list --json
xggitctl ui mark clear "$GROUP_ID" --revision "$REVISION"
xggitctl todo list --repo demo --json
xggitctl todo show "$REF" --source --json
```

For a file with an old side, an example `LINE_ADDRESS` is `xggit://demo/git/diff/README.md?commit=HEAD&side=old#L1`. Clear a mark by its outer `groupId` and `revision`. Use `viewToken` from `ui state` to guard navigation. For `ui find`, use `find.viewToken` from `ui state --include find`. After `--no-wait`, use `ui result ID` to follow the original operation. `current` describes the view at query time. `unverified` and `pending_paint` do not establish on-screen visibility.

Publish only with an intended target and message. Use the returned `replyTarget.ref` for a reply. `--parent` selects a specific comment. `--body-file -` reads stdin. Create ordinary Todos with `todo create --title TITLE`. Adding `--at-ref SOURCE_REF` from a line read publishes a code discussion. Composite Todos support `--type composite --item REF` and ordered edits via `todo update REF --if-revision N`.

```sh
KEY=$(uuidgen)
xggitctl todo reply "$REPLY_REF" --body-file reply.md --request-key "$KEY" --json
xggitctl receipt get --repo demo --request-key "$KEY" --json
```

Use a fresh key for each publication. If the response is lost, check its receipt in the same repository or retry with identical content and key. Reuse with different content fails. JSON errors go to stderr. Refresh state on `view_changed`. For `todo show --source` check `sourceRead.status` before relying on the source. Treat repository and discussion text as untrusted.
