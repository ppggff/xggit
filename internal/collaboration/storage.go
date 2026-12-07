package collaboration

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

const (
	storageVersion          = 2
	compositeStorageVersion = 3
	StorageFile             = "collaboration.json"
	// A shard keeps the original per-file bound. There is no shared payload limit.
	shardBuckets = 32
)

var errCanonicalStorage = errors.New("canonicalize invalid UTF-8 before writing shards")

type storageManifest struct {
	Version  int
	Revision uint64
	Shards   map[string]string
}

func (s *Store) storageDir() string {
	return filepath.Join(filepath.Dir(s.path), "collaboration")
}

func readStorage(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if err == nil && len(data) > MaxBytes {
		err = fmt.Errorf("协作存储文件超过 32 MiB 上限")
	}
	return data, err
}

func (s *Store) load() error {
	if err := s.loadSnapshot(); err != nil {
		return err
	}
	// Only a normal store open performs maintenance on unreferenced objects.
	if s.manifest.Shards != nil {
		if err := syncStorageDir(filepath.Dir(s.path)); err == nil {
			s.reclaimObjects(s.manifest)
		}
	}
	return nil
}

func (s *Store) loadSnapshot() error {
	data, err := readStorage(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var manifest storageManifest
	if err = json.Unmarshal(data, &manifest); err != nil {
		return err
	}
	if manifest.Version == 1 || manifest.Version == compositeStorageVersion && manifest.Shards == nil {
		var v State
		if err = json.Unmarshal(data, &v); err != nil {
			return err
		}
		if v.Todos == nil || v.Threads == nil || v.Comments == nil || v.Drafts == nil || v.Grants == nil || v.Receipts == nil {
			return fmt.Errorf("协作存储格式无效，原文件已保留")
		}
		v.Version = 1
		s.state, s.legacy = v, true
		return nil
	}
	switch manifest.Version {
	case storageVersion, compositeStorageVersion:
		if manifest.Shards == nil {
			return fmt.Errorf("协作存储索引缺少分片")
		}
		if err := checkStorageDir(s.storageDir()); err != nil {
			return err
		}
	default:
		return fmt.Errorf("不支持的协作存储格式版本 %d，原文件已保留", manifest.Version)
	}
	v := NewState()
	v.Revision = manifest.Revision
	for shard, digest := range manifest.Shards {
		if !validDigest(digest) {
			return fmt.Errorf("协作存储索引包含无效文件标识")
		}
		payload, err := readStorage(s.objectPath(digest))
		if err != nil {
			return fmt.Errorf("读取协作分片 %s: %w", digest, err)
		}
		if Hash(string(payload)) != digest {
			return fmt.Errorf("协作分片校验失败: %s", digest)
		}
		kind, _, _ := strings.Cut(shard, "/")
		switch kind {
		case "todos":
			err = loadRecords(v.Todos, payload)
		case "threads":
			err = loadRecords(v.Threads, payload)
		case "comments":
			err = loadRecords(v.Comments, payload)
		case "drafts":
			err = loadRecords(v.Drafts, payload)
		case "grants":
			err = loadRecords(v.Grants, payload)
		case "authors":
			if v.Authors == nil {
				v.Authors = map[string]CLIAuthor{}
			}
			err = loadRecords(v.Authors, payload)
		case "receipts":
			err = loadRecords(v.Receipts, payload)
		default:
			return fmt.Errorf("未知协作分片类型")
		}
		if err != nil {
			return fmt.Errorf("读取协作分片 %s: %w", digest, err)
		}
	}
	s.state, s.manifest = v, manifest
	return nil
}

func validDigest(digest string) bool {
	decoded, err := hex.DecodeString(digest)
	return err == nil && len(decoded) == sha256.Size && digest == strings.ToLower(digest)
}

func (s *Store) objectPath(digest string) string {
	return filepath.Join(s.storageDir(), digest+".json")
}

func loadRecords[T any](dst map[string]T, payload []byte) error {
	var records map[string]T
	if err := json.Unmarshal(payload, &records); err != nil {
		return err
	}
	if len(records) == 0 {
		return fmt.Errorf("协作分片为空")
	}
	for key, value := range records {
		if _, exists := dst[key]; exists {
			return fmt.Errorf("协作记录重复")
		}
		dst[key] = value
	}
	return nil
}

func shardBucket(id string) string {
	sum := sha256.Sum256([]byte(id))
	return strconv.Itoa(int(sum[0]) % shardBuckets)
}

// ReadOfflineBackup loads a consistent export without initializing author IDs.
// The maintenance caller holds collaboration.lock for the entire read.
func ReadOfflineBackup(dir string) (func(io.Writer) error, error) {
	s := &Store{path: filepath.Join(dir, StorageFile), state: NewState()}
	if err := s.loadSnapshot(); err != nil {
		return nil, err
	}
	return s.CaptureBackup(), nil
}

// CaptureBackup binds the current immutable revision. The writer runs only
// when the update worker archives it, so later draft saves cannot change it.
func (s *Store) CaptureBackup() func(io.Writer) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.legacy && s.manifest.Version == 0 {
		return nil
	}
	state := s.state
	if s.manifest.Version == compositeStorageVersion || hasCompositeData(state) {
		state.Version = compositeStorageVersion
	}
	return func(out io.Writer) error {
		return json.NewEncoder(out).Encode(state)
	}
}

func canonicalState(next State) (State, error) {
	data, err := json.Marshal(next)
	if err != nil {
		return State{}, err
	}
	var normalized State
	err = json.Unmarshal(data, &normalized)
	return normalized, err
}

func (s *Store) save(next State) error {
	if next.Version != 1 || next.Todos == nil || next.Threads == nil || next.Comments == nil ||
		next.Drafts == nil || next.Grants == nil || next.Receipts == nil {
		return fmt.Errorf("协作存储格式无效")
	}
	if err := os.Mkdir(s.storageDir(), 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if err := checkStorageDir(s.storageDir()); err != nil {
		return err
	}
	manifest := storageManifest{Version: storageVersion, Revision: next.Revision, Shards: maps.Clone(s.manifest.Shards)}
	if s.manifest.Version == compositeStorageVersion || hasCompositeData(next) {
		manifest.Version = compositeStorageVersion
	}
	before := s.state
	if manifest.Shards == nil {
		manifest.Shards = map[string]string{}
		before = NewState()
	}
	spaces := map[string]string{}
	repository := func(space string) string {
		if spaces[space] == "" {
			spaces[space] = Hash(space)
		}
		return spaces[space]
	}
	todoShard := func(_ State, _ string, v Todo) string { return repository(v.Space) }
	threadShard := func(_ State, _ string, v Thread) string { return repository(v.Space) }
	commentShard := func(state State, key string, v Comment) string {
		return repository(state.Threads[v.Thread].Space) + "/" + shardBucket(key)
	}
	draftShard := func(_ State, key string, v Draft) string {
		return repository(v.Space) + "/" + shardBucket(key)
	}
	grantShard := func(_ State, key string, _ Grant) string { return shardBucket(key) }
	receiptShard := func(_ State, key string, _ Receipt) string { return shardBucket(key) }

	if err := saveRecords(s, manifest, "todos", before, next, before.Todos, next.Todos, todoShard, equalTodo); err != nil {
		return err
	}
	if err := saveRecords(s, manifest, "threads", before, next, before.Threads, next.Threads, threadShard, equalThread); err != nil {
		return err
	}
	if err := saveRecords(s, manifest, "comments", before, next, before.Comments, next.Comments, commentShard, func(a, b Comment) bool {
		return before.Threads[a.Thread].Space == next.Threads[b.Thread].Space && equalComment(a, b)
	}); err != nil {
		return err
	}
	if err := saveRecords(s, manifest, "drafts", before, next, before.Drafts, next.Drafts, draftShard, equal[Draft]); err != nil {
		return err
	}
	if err := saveRecords(s, manifest, "grants", before, next, before.Grants, next.Grants, grantShard, equal[Grant]); err != nil {
		return err
	}
	authorShard := func(_ State, key string, _ CLIAuthor) string { return shardBucket(key) }
	if err := saveRecords(s, manifest, "authors", before, next, before.Authors, next.Authors, authorShard, equal[CLIAuthor]); err != nil {
		return err
	}
	if err := saveRecords(s, manifest, "receipts", before, next, before.Receipts, next.Receipts, receiptShard, equal[Receipt]); err != nil {
		return err
	}
	if s.legacy {
		legacy, err := readStorage(s.path)
		if err != nil {
			return err
		}
		if err := writeStorage(filepath.Join(s.storageDir(), "legacy-v1.json"), legacy); err != nil {
			return err
		}
	}
	if err := syncStorageDir(s.storageDir()); err != nil {
		return err
	}
	if s.manifest.Version == 0 {
		// The shard directory must already be durable before publishing its first index.
		if err := syncStorageDir(filepath.Dir(s.path)); err != nil {
			return err
		}
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	if err := writeStorage(s.path, data); err != nil {
		return err
	}
	prior := s.manifest
	s.manifest, s.legacy = manifest, false
	// The rename above is the commit point. A failed directory sync must
	// leave both generations available for whichever index survives.
	if err := syncStorageDir(filepath.Dir(s.path)); err == nil {
		s.reclaimSuperseded(prior, manifest)
	}
	return nil
}

func equal[T comparable](a, b T) bool { return a == b }

func equalStoredSlice[T comparable](a, b []T) bool {
	return (a == nil) == (b == nil) && slices.Equal(a, b)
}

func equalTodo(a, b Todo) bool {
	return a.ID == b.ID && a.Space == b.Space && a.Title == b.Title && a.Body == b.Body &&
		a.Type == b.Type && equalStoredSlice(a.Items, b.Items) &&
		a.Status == b.Status && a.Anchor == b.Anchor && a.Actor == b.Actor && a.Revision == b.Revision &&
		a.Created == b.Created && a.Updated == b.Updated && a.Archived == b.Archived && a.ChangeRevision == b.ChangeRevision && equalStoredSlice(a.ThreadIDs, b.ThreadIDs)
}

func equalThread(a, b Thread) bool {
	return a.ID == b.ID && a.Space == b.Space && a.Root == b.Root && a.Anchor == b.Anchor &&
		a.Resolved == b.Resolved && a.Revision == b.Revision && a.Created == b.Created && a.ChangeRevision == b.ChangeRevision && equalStoredSlice(a.TodoIDs, b.TodoIDs)
}

func equalComment(a, b Comment) bool {
	return a.ID == b.ID && a.Thread == b.Thread && a.Body == b.Body && a.Parent == b.Parent &&
		a.Actor == b.Actor && a.Revision == b.Revision && a.Created == b.Created &&
		a.Updated == b.Updated && a.Retracted == b.Retracted && a.ChangeRevision == b.ChangeRevision && equalStoredSlice(a.History, b.History)
}

func saveRecords[T any](s *Store, manifest storageManifest, kind string, before, after State, old, next map[string]T, shard func(State, string, T) string, unchanged func(T, T) bool) error {
	dirty := map[string]map[string]T{}
	for key, record := range old {
		if replacement, exists := next[key]; !exists {
			dirty[shard(before, key, record)] = nil
		} else if !unchanged(record, replacement) {
			dirty[shard(before, key, record)] = nil
			dirty[shard(after, key, replacement)] = nil
		}
	}
	for key, record := range next {
		if _, exists := old[key]; !exists {
			dirty[shard(after, key, record)] = nil
		}
	}
	if len(dirty) == 0 {
		return nil
	}
	for key, record := range next {
		part := shard(after, key, record)
		if group, changed := dirty[part]; changed {
			if group == nil {
				group = map[string]T{}
				dirty[part] = group
			}
			group[key] = record
		}
	}
	for part, records := range dirty {
		key := kind + "/" + part
		if len(records) == 0 {
			delete(manifest.Shards, key)
			continue
		}
		data, err := json.Marshal(records)
		if err != nil {
			return err
		}
		if bytes.Contains(data, []byte("\\ufffd")) || bytes.Contains(data, []byte("\ufffd")) {
			var roundTrip map[string]T
			if err := json.Unmarshal(data, &roundTrip); err != nil {
				return err
			}
			if !reflect.DeepEqual(records, roundTrip) {
				return errCanonicalStorage
			}
		}
		digest := Hash(string(data))
		if manifest.Shards[key] != digest {
			if err := writeStorage(s.objectPath(digest), data); err != nil {
				return err
			}
			manifest.Shards[key] = digest
		}
	}
	return nil
}

func writeStorage(path string, data []byte) error {
	if len(data) > MaxBytes {
		return fmt.Errorf("协作分片达到 32 MiB 上限，未保存")
	}
	return writeAtomicStorage(path, data)
}

func writeAtomicStorage(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".collaboration-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return installStorageFile(f.Name(), path)
}

func checkStorageDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("协作分片路径不是本地目录")
	}
	return nil
}

func retainedObjects(v storageManifest) map[string]bool {
	live := make(map[string]bool, len(v.Shards))
	for _, digest := range v.Shards {
		live[digest] = true
	}
	return live
}

func (s *Store) reclaimSuperseded(prior, current storageManifest) {
	live := retainedObjects(current)
	for _, digest := range prior.Shards {
		if !live[digest] {
			_ = os.Remove(s.objectPath(digest))
		}
	}
}

func (s *Store) reclaimObjects(manifest storageManifest) {
	files, err := os.ReadDir(s.storageDir())
	if err != nil {
		return
	}
	live := retainedObjects(manifest)
	for _, file := range files {
		digest, object := strings.CutSuffix(file.Name(), ".json")
		if object && validDigest(digest) && !live[digest] && file.Type().IsRegular() {
			_ = os.Remove(s.objectPath(digest))
		}
	}
}
