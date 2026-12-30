package collaboration

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// The checkpoint and ledger live beside the business store, outside its
// snapshots. Only the collaboration lock holder reads or updates this pair.
const (
	publicCheckpointFile = "collaboration-instance.json"
	publicLedgerFile     = "collaboration-public-numbers.json"
)

type publicCheckpoint struct {
	Instance string `json:"instanceId"`
	High     uint64 `json:"highWater"`
	Digest   string `json:"digest"`
}

type publicLedger struct {
	publicCheckpoint
	Numbers map[string]uint64 `json:"numbers"`
}

type publicIDs struct {
	dir string
	publicLedger
}

func openPublicIDs(dir string, state State) (*publicIDs, error) {
	p := &publicIDs{dir: dir}
	var checkpoint publicCheckpoint
	checkpointErr := readPublicFile(dir, publicCheckpointFile, &checkpoint)
	ledgerErr := readPublicFile(dir, publicLedgerFile, &p.publicLedger)
	switch {
	case errors.Is(checkpointErr, os.ErrNotExist) && errors.Is(ledgerErr, os.ErrNotExist):
		instance, err := uuidV4()
		if err != nil {
			return nil, err
		}
		checkpoint.Instance = instance
		checkpoint.Digest = numberDigest(map[string]uint64{})
		if err := writePublicFile(dir, publicCheckpointFile, checkpoint); err != nil {
			return nil, err
		}
		fallthrough
	case checkpointErr == nil && errors.Is(ledgerErr, os.ErrNotExist) && checkpoint.High == 0:
		// A first startup can stop after creating the instance, before any reservation.
		p.publicLedger = publicLedger{publicCheckpoint: checkpoint, Numbers: map[string]uint64{}}
	case checkpointErr != nil || ledgerErr != nil:
		return nil, fmt.Errorf("公开编号记录不可用: %w", errors.Join(checkpointErr, ledgerErr))
	}
	if err := p.validate(checkpoint); err != nil {
		return nil, err
	}
	if p.High > checkpoint.High {
		// Complete a reservation interrupted after the ledger reached disk.
		if err := syncStorageDir(dir); err != nil {
			return nil, err
		}
		if err := writePublicFile(dir, publicCheckpointFile, p.publicCheckpoint); err != nil {
			return nil, err
		}
	}
	if err := p.reserve(p.missingNumbers(state)); err != nil {
		return nil, err
	}
	return p, nil
}

func uuidV4() (string, error) {
	var uuid [16]byte
	if _, err := rand.Read(uuid[:]); err != nil {
		return "", err
	}
	uuid[6] = uuid[6]&0x0f | 0x40
	uuid[8] = uuid[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", uuid[:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:]), nil
}

func readPublicFile(dir, name string, dst any) error {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

func writePublicFile(dir, name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if err := writeAtomicStorage(filepath.Join(dir, name), data); err != nil {
		return err
	}
	return syncStorageDir(dir)
}

func (p *publicIDs) validate(checkpoint publicCheckpoint) error {
	uuid, err := hex.DecodeString(strings.ReplaceAll(p.Instance, "-", ""))
	if err != nil || len(uuid) != 16 || uuid[6]>>4 != 4 || uuid[8]>>6 != 2 ||
		p.Instance != checkpoint.Instance || p.Numbers == nil || p.High < checkpoint.High || uint64(len(p.Numbers)) != p.High {
		return errors.New("公开编号记录缺失、回退或与实例不符")
	}
	if numberDigest(p.Numbers) != p.Digest {
		return errors.New("公开编号记录校验失败")
	}
	previous := p.Numbers
	if p.High > checkpoint.High {
		previous = make(map[string]uint64, checkpoint.High)
	}
	seen := make(map[uint64]bool, len(p.Numbers))
	for key, n := range p.Numbers {
		kind, id, ok := strings.Cut(key, ":")
		if !ok || kind == "" || id == "" || n == 0 || n > p.High || seen[n] {
			return errors.New("公开编号记录包含无效或重复编号")
		}
		seen[n] = true
		if p.High > checkpoint.High && n <= checkpoint.High {
			previous[key] = n
		}
	}
	if numberDigest(previous) != checkpoint.Digest {
		return errors.New("公开编号与实例已分配记录不符")
	}
	return nil
}

func numberDigest(numbers map[string]uint64) string {
	data, _ := json.Marshal(numbers) // JSON sorts these keys and all values are integers.
	return Hash(string(data))
}

func (p *publicIDs) missingNumbers(state State) []string {
	var missing []string
	collect := func(kind, id string) {
		key := kind + ":" + id
		if id != "" && p.Numbers[key] == 0 {
			missing = append(missing, key)
		}
	}
	for id, t := range state.Todos {
		collect("todo", id)
		for _, item := range t.Items {
			collect("todo-item", item.ID)
		}
	}
	for id := range state.Threads {
		collect("thread", id)
	}
	for id := range state.Comments {
		collect("comment", id)
	}
	for id := range state.Authors {
		collect("author", id)
	}
	return missing
}

func (p *publicIDs) reserve(missing []string) error {
	if len(missing) == 0 {
		return nil
	}
	if uint64(len(missing)) > ^uint64(0)-p.High {
		return errors.New("公开编号已用尽")
	}
	slices.Sort(missing)
	next := publicLedger{publicCheckpoint: p.publicCheckpoint, Numbers: maps.Clone(p.Numbers)}
	for _, key := range missing {
		next.High++
		next.Numbers[key] = next.High
	}
	next.Digest = numberDigest(next.Numbers)
	if err := writePublicFile(p.dir, publicLedgerFile, next); err != nil {
		return err
	}
	if err := writePublicFile(p.dir, publicCheckpointFile, next.publicCheckpoint); err != nil {
		return err
	}
	p.publicLedger = next
	return nil
}

func (s *Store) reservePublicNumbers(next State) error {
	if s.publicIDs == nil {
		return nil // An untrusted ledger disables numbering while leaving the business store usable.
	}
	missing := s.publicIDs.missingNumbers(next)
	if len(missing) == 0 {
		return nil
	}
	return s.reservePublicKeys(missing)
}

func (s *Store) reservePublicKeys(keys []string) error {
	if s.publicIDError != nil {
		// A previous I/O failure may have replaced one of the files. Reopen before writing again.
		return s.publicIDError
	}
	if err := s.publicIDs.reserve(keys); err != nil {
		s.publicIDError = fmt.Errorf("无法保存公开编号，请重启后重试: %w", err)
		return s.publicIDError
	}
	return nil
}

// ReserveMarkNumbers advances the shared public sequence without saving the
// presentation. Each reservation belongs to this installation even after exit.
func (s *Store) ReserveMarkNumbers(count int) ([]uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.publicIDs == nil || count < 1 || count > 9 {
		return nil, errors.New("无法为临时标记分配公开编号")
	}
	batch, err := uuidV4()
	if err != nil {
		return nil, err
	}
	keys := make([]string, count)
	for i := range keys {
		keys[i] = fmt.Sprintf("mark:%s:%d", batch, i)
	}
	if err := s.reservePublicKeys(keys); err != nil {
		return nil, err
	}
	numbers := make([]uint64, count)
	for i, key := range keys {
		numbers[i] = s.publicIDs.Numbers[key]
	}
	return numbers, nil
}

func (s *Store) PublicIdentity() (instance string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.publicIDs != nil {
		instance = s.publicIDs.Instance
	}
	return instance, s.publicIDError
}

func (s *Store) publicNumber(kind, id string) uint64 {
	if s.publicIDs == nil {
		return 0
	}
	return s.publicIDs.Numbers[kind+":"+id]
}

// PublicNumber resolves a published object in the specified repository for copy.
func (s *Store) PublicNumber(space, kind, id string) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.scopedNumber(space, kind, id)
}
func (s *Store) scopedNumber(space, kind, id string) uint64 {
	var owner string
	switch kind {
	case "todo":
		owner = s.state.Todos[id].Space
	case "thread":
		owner = s.state.Threads[id].Space
	case "comment":
		owner = s.state.Threads[s.state.Comments[id].Thread].Space
	}
	if s.closed || space == "" || owner != space {
		return 0
	}
	return s.publicNumber(kind, id)
}

// NumberTarget pairs a stable object ID with its public label in one read.
type NumberTarget struct {
	ID     string
	Number uint64
}

// NumberTargets offers only identifiers accepted by PublicNumber. Keep a
// bounded prefix in public-number order. No message, patch or draft is read
// into the menu, even when the store holds other repositories.
func (s *Store) NumberTargets(space, kind, query string, limit int) []NumberTarget {
	if space == "" || limit <= 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.publicIDs == nil {
		return nil
	}
	query = strings.TrimSpace(query)
	digits := strings.TrimPrefix(query, "#")
	var rows []NumberTarget
	add := func(id string) {
		n := s.scopedNumber(space, kind, id)
		if n == 0 || len(rows) == limit && n >= rows[len(rows)-1].Number {
			return
		}
		if query != "" && !strings.HasPrefix(id, query) && !strings.HasPrefix(strconv.FormatUint(n, 10), digits) {
			return
		}
		i, _ := slices.BinarySearchFunc(rows, n, func(v NumberTarget, n uint64) int { return cmp.Compare(v.Number, n) })
		if len(rows) == limit {
			rows = rows[:limit-1]
		}
		rows = slices.Insert(rows, i, NumberTarget{id, n})
	}
	switch kind {
	case "todo":
		for id := range s.state.Todos {
			add(id)
		}
	case "thread":
		for id := range s.state.Threads {
			add(id)
		}
	case "comment":
		for id := range s.state.Comments {
			add(id)
		}
	}
	return rows
}

func (s *Store) NumberedSnapshot() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := Clone(s.state)
	for id, item := range v.Todos {
		v.Todos[id] = s.numberedTodo(id, item)
	}
	for id, item := range v.Threads {
		item.PublicNumber = s.publicNumber("thread", id)
		v.Threads[id] = item
	}
	for id, item := range v.Comments {
		item.PublicNumber = s.publicNumber("comment", id)
		v.Comments[id] = item
	}
	return v
}
