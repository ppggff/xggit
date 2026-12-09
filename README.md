# xggit

xggit is a read-only Git browser for macOS. Follow a change from the branch graph to a diff line, keep your place across local and SSH repositories, and turn review notes into to-dos.

![PostgreSQL commit history, changed files, and a side-by-side diff in xggit](assets/readme/postgresql-history-diff.webp)

The screenshots follow [a real PostgreSQL change](https://github.com/postgres/postgres/commit/2656f664616dac41e99495b39e2bc3bc1d81b1e7) from the commit list to a specific line in the diff.

## Install

The current release supports **Apple Silicon** and requires **macOS 13 Ventura or later**.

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

## Work with the CLI

`xggitctl` connects to the running desktop app. You choose which repositories each local client can access and whether it can read code or collaborate. Authorized clients can read Git data and inspect discussions. They can also open the exact revision, file, and line in the desktop app and mark it for review.

![A line in the PostgreSQL diff opened and marked through xggitctl](assets/readme/postgresql-cli-review.webp)

Run `xggitctl --help` to explore the commands. [CLI quick start](docs/cli.md) · [中文快速入门](docs/cli.zh-CN.md)

## Build from source

Use Git, Go 1.27.3, Python 3, and the Apple Command Line Tools. From a checkout on macOS:

```sh
./scripts/build-macos.sh
open build/xggit.app
```

The build includes both the GUI and CLI and uses ad-hoc signing. If you only have the Command Line Tools or an older Xcode, use `XGGIT_ICON_MODE=legacy ./scripts/build-macos.sh` to build the classic ICNS icon. Source builds leave the release update feed disabled. [Build dependencies](docs/dependencies.md) · [Development and tests](docs/development.md)

## License

xggit is [MIT licensed](LICENSE). The app bundle ships with the license and [third-party notices](THIRD_PARTY.md).
