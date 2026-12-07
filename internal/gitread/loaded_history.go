package gitread

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// LoadedHistoryStamp covers the Git state used by complete, local branch records.
// Custom encodings and notes use Git's original search path.
func (r *Repo) LoadedHistoryStamp(ctx context.Context) string {
	refs := r.BranchHistoryStamp(ctx)
	if refs == "" || os.Getenv("GIT_NOTES_REF") != "" || os.Getenv("GIT_NOTES_DISPLAY_REF") != "" || os.Getenv("GIT_REPLACE_REF_BASE") != "" {
		return ""
	}
	config, err := r.effectiveConfig(r.Context(ctx))
	if err != nil {
		return ""
	}
	for entry := range strings.SplitSeq(string(config), "\x00") {
		key, _, _ := strings.Cut(entry, "\n")
		if strings.HasPrefix(key, "notes.") || strings.HasPrefix(key, "i18n.") || key == "log.shownotes" {
			return ""
		}
	}
	return fmt.Sprintf("%s:%x", refs, sha256.Sum256(config))
}

func loadedLiteral(query string) *regexp.Regexp {
	if query == "" || !utf8.ValidString(query) {
		return nil
	}
	var pattern strings.Builder
	for _, r := range query {
		switch {
		case r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z':
			pattern.WriteByte('[')
			pattern.WriteRune(unicode.ToUpper(r))
			pattern.WriteRune(unicode.ToLower(r))
			pattern.WriteByte(']')
		case !unicode.IsPrint(r) || unicode.SimpleFold(r) != r:
			// Git splits multiline grep arguments and searches in its output
			// encoding. Only fold ASCII letters in the local C locale.
			return nil
		default:
			pattern.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	expression, _ := regexp.Compile(pattern.String())
	return expression
}

func (r *Repo) FilterLoadedHistory(ctx context.Context, q Query, source *HistoryIndex, commits []Commit) ([]Commit, *HistoryIndex, error) {
	base := q
	base.Kind, base.Text, base.Regexp = source.query.Kind, "", source.query.Regexp
	index := source.WithLocalBinding(ctx, r)
	if !index.TotalKnown() || !index.Matches(r, base) || len(commits) != index.Len() || q.Skip != 0 || q.Follow {
		return nil, nil, nil
	}
	if q.Text == "" {
		if q.BranchTraversal() {
			if !index.Matches(r, q) {
				copy := *index
				copy.query.Kind, copy.query.Regexp = q.Kind, q.Regexp
				index = &copy
			}
			return commits, index, nil
		}
		return nil, nil, nil
	}
	if q.Regexp || !(q.MessageTraversal() || q.Kind == "提交" && base.BranchTraversal()) {
		return nil, nil, nil
	}
	message := loadedLiteral(q.Text)
	if message == nil {
		return nil, nil, nil
	}

	ctx = r.Context(ctx)
	wanted := make(map[string]bool)
	var remaining []string
	for i, commit := range commits {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if commit.OID != index.ids[i] {
			return nil, nil, nil
		}
		if message.MatchString(commit.Message) {
			wanted[commit.OID] = true
		} else if q.Kind == "提交" {
			remaining = append(remaining, commit.OID)
		}
	}
	if len(remaining) != 0 {
		// Git still owns identity matching, mailmaps and date metadata. These
		// reads address only undecided objects and never walk the graph.
		var identities [2][]string
		var identityErrors [2]error
		var group sync.WaitGroup
		workers, cancel := context.WithCancel(ctx)
		defer cancel()
		for i, kind := range []string{"作者", "提交者"} {
			group.Go(func() {
				identities[i], identityErrors[i] = r.loadedIdentityMatches(workers, q, kind, remaining)
				if identityErrors[i] != nil {
					cancel()
				}
			})
		}
		metadataErr := r.matchHistoryMetadata(workers, base, q, wanted, remaining)
		if metadataErr != nil {
			cancel()
		}
		group.Wait()
		if err := errors.Join(metadataErr, identityErrors[0], identityErrors[1]); err != nil {
			return nil, nil, err
		}
		for _, ids := range identities {
			for _, id := range ids {
				wanted[id] = true
			}
		}
	}
	filtered := r.newHistoryIndex(ctx, q)
	var matches []Commit
	for _, commit := range commits {
		if wanted[commit.OID] {
			filtered.ids = append(filtered.ids, commit.OID)
			matches = append(matches, commit)
		}
	}
	return matches, filtered, ctx.Err()
}

func (r *Repo) loadedIdentityMatches(ctx context.Context, q Query, kind string, ids []string) ([]string, error) {
	q.Kind, q.Tips = kind, nil
	args, err := historyArgs(q, "%H", false)
	if err != nil {
		return nil, err
	}
	args = append([]string{"log", "--no-walk=unsorted", "--stdin"}, args[2:]...)
	input := strings.NewReader(strings.Join(ids, "\n") + "\n")
	var matches []string
	err = streamHistoryCommand(ctx, r.Path, args, input, func(out io.Reader) error {
		var err error
		matches, err = parseHistoryIDs(out)
		return err
	})
	return matches, err
}
