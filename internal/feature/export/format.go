package export

import (
	"encoding/csv"
	"encoding/json"
	"strconv"
	"strings"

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

// SearchFile lists the results of a code search, as "json" or "csv".
func SearchFile(repo, rev, text string, regexp bool, matches []gitread.Match, format string) ([]byte, error) {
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

// HistoryFile lists commits, as "json" or "csv".
func HistoryFile(repo string, q gitread.Query, commits []gitread.Commit, format string) ([]byte, error) {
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

func fileName(prefix, ext string) string { return "xggit-" + prefix + "." + ext }
