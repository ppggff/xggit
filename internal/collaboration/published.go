package collaboration

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Published returns a repository-scoped read snapshot with public numbers and
// current revision. Credentials, drafts, edit history and raw patches stay out.
func (s *Store) Published(spaces map[string]bool) State {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := NewState()
	v.Revision = s.state.Revision
	for id, todo := range s.state.Todos {
		if spaces[todo.Space] {
			todo = s.numberedTodo(id, todo)
			todo.Anchor.Patch = ""
			v.Todos[id] = todo
		}
	}
	for id, thread := range s.state.Threads {
		if spaces[thread.Space] {
			thread.PublicNumber = s.publicNumber("thread", id)
			thread.TodoIDs = slices.Clone(thread.TodoIDs)
			thread.Anchor.Patch = ""
			v.Threads[id] = thread
		}
	}
	for id, comment := range s.state.Comments {
		if _, visible := v.Threads[comment.Thread]; visible {
			comment.PublicNumber = s.publicNumber("comment", id)
			comment.History = nil
			if comment.Retracted {
				comment.Body = ""
			}
			v.Comments[id] = comment
		}
	}
	return v
}

// Mentions are stored in the original body as @#number. The instance ledger
// keeps the meaning stable when an author renames or a draft is reopened.
func Mentions(body string) []uint64 {
	var numbers []uint64
	var seen map[uint64]bool
	for {
		_, suffix, found := strings.Cut(body, "@#")
		if !found {
			return numbers
		}
		body = suffix
		end := 0
		for end < len(suffix) && suffix[end] >= '0' && suffix[end] <= '9' {
			end++
		}
		number, err := strconv.ParseUint(suffix[:end], 10, 64)
		if err != nil || number == 0 || seen[number] {
			continue
		}
		next, _ := utf8.DecodeRuneInString(suffix[end:])
		if end == len(suffix) || !unicode.IsLetter(next) && !unicode.IsDigit(next) && next != '_' {
			if seen == nil {
				seen = make(map[uint64]bool)
			}
			seen[number] = true
			numbers = append(numbers, number)
		}
	}
}

func (s *Store) MentionableAuthors(space string) []CLIAuthorIdentity {
	s.mu.Lock()
	defer s.mu.Unlock()
	var authors []CLIAuthorIdentity
	for _, author := range s.state.Authors {
		grant := s.state.Grants[author.ClientID]
		if author.ID == LocalCLI || ValidCLIAccess(grant.CLIAccess) && grant.Allows(space) {
			if identity := s.cliAuthorIdentity(author); identity.Number != 0 {
				authors = append(authors, identity)
			}
		}
	}
	slices.SortFunc(authors, func(a, b CLIAuthorIdentity) int {
		if a.Number < b.Number {
			return -1
		}
		return 1
	})
	return authors
}

// CLISourceReceipt recovers the original anchor only for a replay of the same
// external source reference by its original author. Prepare still compares the
// full request fingerprint before returning the durable receipt.
func (s *Store) CLISourceReceipt(repo, request, ref string, actor Actor) (Anchor, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	receipt, ok := s.state.Receipts[receiptKey(repo, request, actor)]
	if s.closed || actor.ClientID == "" || !ok {
		return Anchor{}, false, nil
	}
	if receipt.SourceRef != ref || receipt.Result.Kind != "thread" {
		return Anchor{}, false, ErrRequestKey
	}
	thread, ok := s.state.Threads[receipt.Result.ID]
	if !ok || thread.Space != repo {
		return Anchor{}, false, nil
	}
	return thread.Anchor, true, nil
}
