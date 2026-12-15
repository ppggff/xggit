package collaboration

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"maps"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	CLIRead        = "read"
	CLICollaborate = "collaborate"
)

var (
	ErrCLIClient = errors.New("客户端授权无效、未设置 CLI 权限或已停用")
	ErrCLIAuthor = errors.New("作者凭据无效或不属于该客户端")
	ErrCLIName   = errors.New("作者名称需为不超过 128 字节的单行文字")
	ErrCLIKey    = errors.New("无效作者登记凭据")
)

type CLIAuthor struct {
	ID, ClientID, Name, Hash string
}

type CLIAuthorIdentity struct {
	ID          string `json:"id"`
	Number      uint64 `json:"number"`
	DisplayName string `json:"displayName"`
}

func ValidCLIAccess(value string) bool { return value == CLIRead || value == CLICollaborate }

func (s *Store) cliClient(key string) (Grant, error) {
	if !s.closed && validDigest(key) {
		hash := Hash(key)
		for _, g := range s.state.Grants {
			if !g.Revoked && !g.Disabled && ValidCLIAccess(g.CLIAccess) && subtle.ConstantTimeCompare([]byte(g.Hash), []byte(hash)) == 1 {
				return g, nil
			}
		}
	}
	return Grant{}, ErrCLIClient
}

func (s *Store) cliAuthor(clientID, hash string) CLIAuthor {
	for _, a := range s.state.Authors {
		if a.ClientID == clientID && subtle.ConstantTimeCompare([]byte(a.Hash), []byte(hash)) == 1 {
			return a
		}
	}
	return CLIAuthor{}
}

func (s *Store) cliAuthorIdentity(a CLIAuthor) CLIAuthorIdentity {
	n := s.publicNumber("author", a.ID)
	name := a.Name
	if name == "" {
		name = fmt.Sprintf("AI #%d", n)
	}
	return CLIAuthorIdentity{ID: a.ID, Number: n, DisplayName: name}
}

func (s *Store) AuthenticateCLI(clientKey, authorKey string) (Grant, *CLIAuthorIdentity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, err := s.cliClient(clientKey)
	if err != nil || authorKey == "" {
		return g, nil, err
	}
	a := s.cliAuthor(g.ID, Hash(authorKey))
	if !validDigest(authorKey) || a.ID == "" || s.publicNumber("author", a.ID) == 0 {
		return Grant{}, nil, ErrCLIAuthor
	}
	identity := s.cliAuthorIdentity(a)
	return g, &identity, nil
}

// RegisterCLIAuthor uses a client-generated key digest as its idempotency key.
// Only the private CLI context retains the corresponding secret.
func (s *Store) RegisterCLIAuthor(clientKey, keyHash, name string) (CLIAuthorIdentity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, err := s.cliClient(clientKey)
	if err != nil {
		return CLIAuthorIdentity{}, err
	}
	if !validDigest(keyHash) {
		return CLIAuthorIdentity{}, ErrCLIKey
	}
	name = strings.TrimSpace(name)
	if !validCLIName(name) {
		return CLIAuthorIdentity{}, ErrCLIName
	}
	if s.publicIDs == nil || s.publicIDError != nil {
		return CLIAuthorIdentity{}, errors.New("实例公开编号不可用")
	}
	if a := s.cliAuthor(g.ID, keyHash); a.ID != "" {
		return s.cliAuthorIdentity(a), nil
	}
	id, err := uuidV4()
	if err != nil {
		return CLIAuthorIdentity{}, err
	}
	a := CLIAuthor{ID: id, ClientID: g.ID, Name: name, Hash: keyHash}
	return s.saveCLIAuthor(a)
}

func (s *Store) RenameCLIAuthor(clientKey, authorKey, name string) (CLIAuthorIdentity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, err := s.cliClient(clientKey)
	if err != nil {
		return CLIAuthorIdentity{}, err
	}
	a := s.cliAuthor(g.ID, Hash(authorKey))
	if !validDigest(authorKey) || a.ID == "" || s.publicNumber("author", a.ID) == 0 {
		return CLIAuthorIdentity{}, ErrCLIAuthor
	}
	name = strings.TrimSpace(name)
	if !validCLIName(name) {
		return CLIAuthorIdentity{}, ErrCLIName
	}
	if a.Name == name {
		return s.cliAuthorIdentity(a), nil
	}
	a.Name = name
	return s.saveCLIAuthor(a)
}

func validCLIName(s string) bool {
	return len(s) <= 128 && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}

func (s *Store) saveCLIAuthor(a CLIAuthor) (CLIAuthorIdentity, error) {
	next := s.state
	next.Authors = maps.Clone(next.Authors)
	if next.Authors == nil {
		next.Authors = map[string]CLIAuthor{}
	}
	next.Authors[a.ID] = a
	if err := s.commitLocked(next.Revision, next); err != nil {
		return CLIAuthorIdentity{}, err
	}
	return s.cliAuthorIdentity(a), nil
}

func (s *Store) CLIAuthorAllowed(client, author, repo string, revision uint64) bool {
	return s.cliAuthorCanView(client, author, repo, revision, false)
}

func (s *Store) CLIAuthorMayNavigate(client, author, repo string, revision uint64) bool {
	return s.cliAuthorCanView(client, author, repo, revision, true)
}

func (s *Store) cliAuthorCanView(client, author, repo string, revision uint64, navigate bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, identity := s.state.Grants[client], s.state.Authors[author]
	return !s.closed && g.Revision == revision && identity.ID != "" && identity.ClientID == client && g.Allows(repo) &&
		ValidCLIAccess(g.CLIAccess) && (!navigate || g.CLIAccess == CLICollaborate)
}

// LocalAuthor keeps attribution independent of legacy client grants. Reads
// never allocate an author number or touch disk.
const LocalCLI = "xggit-local-cli"

func (s *Store) LocalAuthor(create bool) (CLIAuthorIdentity, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.publicIDs == nil || s.publicIDError != nil {
		return CLIAuthorIdentity{}, ErrCLIAuthor
	}
	a := s.state.Authors[LocalCLI]
	if a.ID != "" {
		return s.cliAuthorIdentity(a), nil
	}
	a = CLIAuthor{ID: LocalCLI, ClientID: LocalCLI, Name: "CLI"}
	if !create {
		return s.cliAuthorIdentity(a), nil
	}
	return s.saveCLIAuthor(a)
}
func (s *Store) LocalReceipt(repo, key string) (Result, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.state.Receipts[receiptKey(repo, key, Actor{ID: LocalCLI, ClientID: LocalCLI})]
	return r.Result, ok
}
