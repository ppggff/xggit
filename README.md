# xggit

xggit is a read-only Git browser for macOS. Follow a change from the branch graph to a diff line, keep your place across local and SSH repositories, and turn review notes into to-dos.

![PostgreSQL commit history, changed files, and a side-by-side diff in xggit](assets/readme/postgresql-history-diff.webp)

The screenshots follow [a real PostgreSQL change](https://github.com/postgres/postgres/commit/2656f664616dac41e99495b39e2bc3bc1d81b1e7) from the commit list to a specific line in the diff.

## Install

The current release supports **Apple Silicon** and requires **macOS 13 Ventura or later**.

For local repositories, use a Git executable that supports `--no-lazy-fetch` to keep reads from downloading missing objects. Upstream Git 2.45 and later provide this option. Choose the Git executable in **Settings** if needed.

### Homebrew

```sh
brew install --cask ppggff/tap/xggit
```

The cask installs `xggit.app` and links the bundled `xggitctl` command on your PATH. If Homebrew asks you to trust the cask, review its definition and run `brew trust --cask ppggff/tap/xggit` before retrying. [Cask source](https://github.com/ppggff/homebrew-tap/blob/master/Casks/xggit.rb)

### ZIP download

Download the Apple Silicon ZIP from [GitHub Releases](https://github.com/ppggff/xggit/releases/latest), then move `xggit.app` to Applications. The app uses ad-hoc macOS signing, so macOS may ask you to approve the first launch in Privacy & Security. Use **Version & Updates** in xggit to check for signed updates.

## What makes xggit different

- **Follow the whole change.** Use the branch graph, ref filters, and commit search to find where a change came from. Jump from a diff to file history, blame, the full source at a revision, or a pinned comparison. The current file list and diff stay visible while the next commit loads.
- **Pick up where you left off.** Each repository remembers its tabs, selections, and reading positions. Common layouts carry across repositories by tab type, and column widths and split panes can be adjusted while you work.
- **Discuss the line that matters.** Start a thread on a diff line and turn a code location or discussion into a to-do. Return to that source from the to-do later. xggit reads Git repositories and stores discussions, drafts, and workspace state separately.

![A commit-level discussion on the PostgreSQL change](assets/readme/postgresql-commit-comments.webp)

![An inline discussion attached to line 631 in the PostgreSQL diff](assets/readme/postgresql-inline-comments.webp)

## Browse repositories

Use **+ → New…** or `⌘O` to browse local folders or switch to a saved SSH connection. Double-click a folder to enter it or use `..` to go up a level. Filter by name, toggle hidden folders, or sort by name or modification time. The clock inside the path field opens recently visited folders for the selected connection. In **Repository Manager**, **Browse…** fills in the draft's path and source. Open a registered repository directly from the **+** menu, or press `⌘K`, type its name, and press Return.

## Open a repository over SSH

xggit uses the OpenSSH configuration on your Mac and connects without prompts. If you already have a working public key login, use the same host or SSH alias in **Open SSH repository**.

Git runs on the SSH host and needs the same `--no-lazy-fetch` support. Choose a compatible remote Git executable in the connection settings if the default Git on that host is older.

1. On the Mac running xggit, use an existing SSH key or create a dedicated Ed25519 key with a passphrase. For a new key, choose a filename you have not used before.

   ```sh
   ssh-keygen -t ed25519 -f ~/.ssh/id_ed25519_xggit
   ```

2. Have the server account authorize the `.pub` file. If the server accepts a login you can already use, run the following, substituting your login and host. If the account is managed, ask its administrator to install the public key. For an SSH server on the same Mac, use `localhost` and make sure Remote Login is enabled for your account. Verify the server's host key at the first connection.

   ```sh
   ssh-copy-id -i ~/.ssh/id_ed25519_xggit.pub user@host
   ```

   For a non-default port, pass `-p` to `ssh-copy-id` and set `Port` to the same value in the SSH configuration below.

3. To remember the private key passphrase on macOS, load the key with Apple's `ssh-add` and enable Keychain lookup for this host in `~/.ssh/config`. Use the matching key path if you reused an existing key.

   ```sh
   /usr/bin/ssh-add --apple-use-keychain ~/.ssh/id_ed25519_xggit
   ```

   ```sshconfig
   Host xggit-repo
       HostName host
       User user
       IdentityFile ~/.ssh/id_ed25519_xggit
       IdentitiesOnly yes
       AddKeysToAgent yes
       UseKeychain yes
   ```

4. Check a fresh connection in batch mode. A successful exit confirms the terminal can connect without prompts. Back in xggit, enter `xggit-repo` as the host, leave the user and port blank to use the SSH configuration, and enter the absolute repository path on the server. Use **Test connection** before opening the repository.

   ```sh
   ssh -o BatchMode=yes -o ControlPath=none -o StrictHostKeyChecking=yes xggit-repo true
   ```

## Work with the CLI

Upgrading from 0.1.9? Use the new bundled CLI and remove `--context` from scripts. The connection defaults to off after migration. Before enabling it again, review the [shared local access model](docs/cli.md). All connected local tools share one CLI author.

`xggitctl` connects to the running desktop app. Enable it once in Settings to let local tools read registered repositories, including configured SSH sources, navigate the window, and publish discussions. Git access stays read-only. Run `xggitctl history latest` to select the first commit in the current main history filters.

![A line in the PostgreSQL diff opened and marked through xggitctl](assets/readme/postgresql-cli-review.webp)

Run `xggitctl guide` for the bundled review workflow or `xggitctl --help` for commands. **Copy for AI** in Settings uses the app language. For English or Chinese instructions in a terminal, run `xggitctl guide --lang en` or `xggitctl guide --lang zh`. [CLI quick start](docs/cli.md) · [中文快速入门](docs/cli.zh-CN.md)

## Build from source

Use Git, Go 1.27.3, Python 3, and the Apple Command Line Tools. From a checkout on macOS:

```sh
./scripts/build-macos.sh
open build/xggit.app
```

The build includes both the GUI and CLI and uses ad-hoc signing. If you only have the Command Line Tools or an older Xcode, use `XGGIT_ICON_MODE=legacy ./scripts/build-macos.sh` to build the classic ICNS icon. Source builds leave the release update feed disabled. [Build dependencies](docs/dependencies.md) · [Architecture](docs/architecture.md) · [Development and tests](docs/development.md)

## License

xggit is [MIT licensed](LICENSE). The app bundle ships with the license and [third-party notices](THIRD_PARTY.md).
