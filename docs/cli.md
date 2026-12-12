# xggitctl quick start

xggitctl comes with the macOS app and connects to xggit on the same machine. It can read Git data, Todos, and discussions in authorized repositories. With collaboration access, it can also post replies and open targets in the desktop window.

[中文快速入门](cli.zh-CN.md)

## Connect to xggit

If you already have a context, set the path to xggitctl and the context name. Use the same shell for the commands below. If your context is stored in a separate directory, use the `XGGITCTL_CONTEXT_DIR` provided by the person who set it up.

```sh
CLI='/path/to/xggitctl'
CTX=local
"$CLI" --context "$CTX" status --json
```

- Check that `authenticated` is `true`. Find your repository by `name` in `repositories[]` and use its `id` as `REPO_ID`. Confirm which repository to use if names are ambiguous.
- `client.access: "read"` allows you to read published Todos and discussions. Reading source code, patches, or selections also requires `contentRead: true`.
- Posting replies, creating Todos, opening a target with `ui show`, and using page find require `client.access: "collaborate"` and a registered `author`. Use the repository and actions authorized for the current task.

### Set up a context

1. In xggit, open **Settings → Connections & Automation**, enable the local CLI connection, and save. In **AI Access**, create a client and select its repositories and access level. Enable content reading if the client needs source or patches.
2. Click **Copy for AI** and run the first command, `status`, to check that the instance is reachable. It may report `authenticated: false` at this stage.
3. Run the copied `context add NAME` command. Remove the leading `#`, replace `NAME` with your context name, and enter the credential at the terminal prompt. Keep the credential and the context file on this machine.
4. If you need collaboration access and `author` is empty, register an author for the context. Use one context per author.

```sh
"$CLI" --context "$CTX" ai register --name 'Code review' --json
```

## Read a Todo and its patch

1. Find the Todo in `items[]` and use its full `ref` as `TODO_REF`. If you already have a full `xggit:…` reference, start with `todo show`.

   ```sh
   "$CLI" --context "$CTX" todo list --repo "$REPO_ID" --status open --json
   "$CLI" --context "$CTX" todo show "$TODO_REF" --json
   ```

2. Add `--source` to resolve the recorded location. The response includes `item` and `comments`, with Git data under `sourceRead`. Check that `sourceRead.status` is `current` even when the command exits successfully. For a composite Todo, add `--item NUMBER` using the entry's `items[].number`.

   ```sh
   "$CLI" --context "$CTX" todo show "$TODO_REF" --source --json
   ```

3. Find the repository-relative path in `sourceRead.files[]` and use its `ref` as `FILE_REF`. If the source points directly to a file or line, use `sourceRead.ref`.

   ```sh
   "$CLI" --context "$CTX" git read --at-ref "$FILE_REF" --patch --json
   "$CLI" --context "$CTX" git read --at-ref "$FILE_REF" --side new --lines 1-1 --json
   ```

   The patch is in `source.patch`, and numbered lines are in `source.lines[]`. Both ends of a requested line range must exist. Use a range of up to 200 lines, or omit it if you do not know the bounds. You can also pass `item.sourceRef` directly to `git read --at-ref` and follow the files under `source.files[]`.

### Read the next page

Keep the original target, filters, and page size. Pass the next cursor to `--cursor`. An empty or missing `nextCursor` means you reached the end.

| Listing | Reference and cursor |
| --- | --- |
| Todos | Read the top-level `nextCursor` and repeat the original `todo list` query. |
| Todo comments | Read the top-level `nextCursor` and repeat `todo show` for the same Todo. |
| Changed files | Use `sourceRead.sourceRef` and `sourceRead.nextCursor` from `todo show --source`, or `source.sourceRef` and `source.nextCursor` from `git read`. Keep the list reference and use the new cursor on each page. |

```sh
"$CLI" --context "$CTX" git read --at-ref "$LIST_REF" --cursor "$FILE_CURSOR" --json
```

### Read Git directly

Use the full commit OID and a repository-relative path. Omit `--path` to list changed files. For a merge commit, use `--parent N` to select the parent, numbered from 1.

```sh
"$CLI" --context "$CTX" git read --repo "$REPO_ID" --commit "$OID" --path "$FILE" --patch --json
```

Use `--version head|index|worktree --path PATH` to read a stored or working file. Use `--scope all|staged|unstaged|untracked|conflicts` to inspect working tree changes.

## Check history loading progress

On an authorized history page, run the following command.

```sh
"$CLI" --context "$CTX" ui state --include jobs --json
```

Read `historyWindow.loaded` for the number of commits shown. Use `total` only when `totalKnown` is true. The `jobs` array includes `history` during loading and `commit-info` during a separate metadata read. Check `historyResult` after loading stops. If `hasMore` remains true, the automatic loading limit may have been reached. You can load more in the app.

## Open a location in the desktop window

Run `ui state` and check that `repository` matches `REPO_ID`, `readiness` is `ready`, and `actions["ui.show"]` is `available`. Switch to the target repository in xggit if needed, then read the state again. Use the returned `viewToken` as `VIEW_TOKEN` and a Todo, discussion, or source reference as `TARGET_REF`.

```sh
"$CLI" --context "$CTX" ui state --include targets,actions --json
"$CLI" --context "$CTX" ui show "$TARGET_REF" --if-view "$VIEW_TOKEN" --wait --json
```

`status: "arrived"` indicates the target is open. Check `displayedTarget` in `ui state` to see what the window is displaying. If the operation is still pending or times out and returns an `operationId`, check the same operation with the following command.

```sh
"$CLI" --context "$CTX" ui result "$OPERATION_ID" --wait --json
```

Find other references in `targets[]` and `selection[]`. For page find, use `ui state --include find` to get `find.viewToken`, pass it to `ui find set|next|previous --if-view`, and use the returned token for the next find command.

## Reply or update a composite Todo

Check that `replyTarget.available` is `true` in `todo show`, then use `replyTarget.ref` as `REPLY_REF`. To reply to a specific comment, add `--parent` with its `comments[].ref`. Generate a new request key for each new write. Reuse the original key and arguments when retrying the same write after a timeout.

```sh
REQUEST_KEY=$(uuidgen)
"$CLI" --context "$CTX" todo reply "$REPLY_REF" --body-file reply.md \
  --request-key "$REQUEST_KEY" --json
```

Create a Todo with `todo create --repo ID --title TITLE`. For a composite Todo, add `--type composite` and one or more `--item REF` flags. When running `todo update REF --if-revision N`, use the most recent `item.revision` from `todo show`. Run `xggitctl --help` for the full command list.

## Recover from an error

With `--json`, successful responses go to standard output and command errors go to standard error. Start with `error.code`. Check `sourceRead.status` separately for `todo show --source`. For example, `none` means there is no recorded Git source.

| Error or status | Action |
| --- | --- |
| `app_unavailable`, `instance_mismatch` | Check that xggit is running and verify the instance and context. |
| `permission_denied`, `content_read_disabled` | Run `status --json` again and check the repository, access level, and content permission. |
| `view_changed`, `target_changed` | Read `ui state` again, confirm the repository, page, and target, then use the new view token. |
| `revision_conflict` | Read the Todo again and review the current revision before sending another update. |
| `cursor_expired`, `source_ref_expired` | Read the original listing or source again to get a fresh cursor or reference. |
| `source_changed`, `source_unavailable` | Ask the operator to confirm the next target. |
| `wait_timeout` | Use `operationId` to check the same UI operation. When waiting for a discussion update, you can continue with the original `--since` value. |
