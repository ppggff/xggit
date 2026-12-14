package app

import (
	"encoding/csv"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"xggit/internal/gitread"
)

func csvBytes(header []string, rows [][]string) ([]byte, error) {
	var b strings.Builder
	w := csv.NewWriter(&b)
	if err := w.Write(header); err != nil {
		return nil, err
	}
	if err := w.WriteAll(rows); err != nil {
		return nil, err
	}
	return []byte(b.String()), w.Error()
}
func searchExport(repo, rev, text string, regexp bool, matches []gitread.Match, format string) ([]byte, error) {
	if format == "json" {
		return json.MarshalIndent(struct {
			Repo, Revision, Text string
			Regexp               bool
			Matches              []gitread.Match
		}{repo, rev, text, regexp, matches}, "", "  ")
	}
	var rows [][]string
	for _, m := range matches {
		rows = append(rows, []string{repo, rev, text, strconv.FormatBool(regexp), m.Path, strconv.Itoa(m.Line), m.Text})
	}
	return csvBytes([]string{"repo", "revision", "query", "regexp", "path", "line", "text"}, rows)
}
func historyExport(repo string, q gitread.Query, commits []gitread.Commit, format string) ([]byte, error) {
	if format == "json" {
		return json.MarshalIndent(struct {
			Repo    string
			Query   gitread.Query
			Commits []gitread.Commit
		}{repo, q, commits}, "", "  ")
	}
	var rows [][]string
	for _, co := range commits {
		id := co.Identity()
		rows = append(rows, []string{repo, co.OID, co.Author, id.Email, strconv.FormatInt(co.Time, 10), id.Committer, id.CommitterEmail, strconv.FormatInt(id.CommitTime, 10), co.Message})
	}
	return csvBytes([]string{"repo", "hash", "author", "author_email", "author_time", "committer", "committer_email", "commit_time", "message"}, rows)
}
func exportName(prefix, ext string) string { return "xggit-" + prefix + "." + ext }

func (a *App) artifactPage(s *session, source artifactSource, kind string) {
	p := newPage(source.repo, kind+" · "+a.short(source.comparison.New), "artifact")
	p.comparison = source.comparison
	p.comparison.IgnoreSpace = false
	p.commit = source.commit
	p.artifactKind = kind
	if kind == "patch" && source.mail {
		p.artifactKind = "mail-patch"
	}
	p.title = artifactTitle(a, p)
	if !a.addReadingPage(s, p) {
		return
	}
	a.loadArtifact(p)
}
func (a *App) loadArtifact(p *page) {
	p.message = ""
	p.title = artifactTitle(a, p)
	a.prepareArtifactName(p)
	a.readCommandFileBody(p, "artifact", gitread.File{}, 0)
}
func (a *App) prepareArtifactName(p *page) {
	name := "patch"
	if p.artifactKind == "diff" {
		name = "diff"
	}
	p.artifactName = exportName(a.short(p.comparison.Old)+"-"+a.short(p.comparison.New), name)
}

func (a *App) artifactView(c *ui.Context, p *page) {
	a.fileView(c, a.sessionForPage(p), p)
}

func cancelPageHistoryRead(p *page) {
	p.historyJob.stop()
	if p.restoreIdentity != nil || p.restoreDetail != nil || p.restoreSearch != nil {
		p.historyJob.err = "读取已取消，请刷新重试"
	}
}

func cancelPageRead(p *page) {
	if p.pendingDetailMode != nil {
		p.detailJob.stop()
		p.statsJob.stop()
		p.pendingDetailMode = nil
		p.restoreFile = ""
		return
	}
	if p.treeJob.busy && !p.detailJob.busy && !p.fileJob.busy {
		cancelDirectoryRead(p)
		return
	}
	if p.kind == "artifact" {
		p.fileJob.stop()
		p.fileJob.err = ""
		p.message = "读取已取消，请刷新重试"
		return
	}
	if p.fileJob.busy && !p.detailJob.busy {
		// A file selection applies only after success. Cancel just that job;
		// retain the last consistent file/list, including deferred large files.
		p.fileJob.stop()
		p.fileJob.err = ""
		return
	}
	commit, comparison := p.commit, p.comparison
	p.clearCommitDetails("读取已取消，请重新选择")
	if p.kind == "working" || p.kind == "compare" || p.kind == "stash" {
		p.commit = commit
		p.comparison = comparison
		p.message = "读取已取消，请刷新重试"
	}
	p.selected.Clear()
	p.row = -1
}

func cancelDirectoryRead(p *page) {
	dir := p.directoryLoading
	full := p.directoryReadFull
	p.directoryReadPaused = true
	p.treeJob.stop()
	p.directoryLoading = ""
	p.expandAllPending = false
	if p.directory != nil && !full && dir != "" {
		next := p.directory.copy()
		next.failed[dir] = "读取已取消"
		p.publishDirectory(next)
	}
}

func artifactTitle(a *App, p *page) string {
	if p.artifactKind == "comment-snapshot" {
		return "评论创建时的工作区快照"
	}
	if p.artifactKind == "mail-patch" {
		return a.tr("提交 Patch") + " · " + a.short(p.comparison.New)
	}
	label := "Diff"
	if p.artifactKind == "patch" {
		label = "Patch"
	}
	return label + " · " + a.short(p.comparison.Old) + " → " + a.short(p.comparison.New)
}
