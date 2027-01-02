// Package selfupdate adds retained application/state recovery to MyGo updates.
package selfupdate

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
	"xggit/internal/filelock"
)

const MaxState = 40 << 20

var stateFiles = []string{"settings.json", "workspace/session.json", "workspace/window.json", "catalog.json", "collaboration.json"}

type StateFile struct {
	Path   string
	Data   []byte
	Exists bool
	// WriteBackup is used only for the separately retained collaboration export.
	// It is neither included in UI restore nor subject to the UI snapshot cap.
	WriteBackup func(io.Writer) error `json:"-"`
}
type Transaction struct {
	Schema                                                          int
	ID, Target, Identity, From, Version, Architecture, Phase, Error string
	FromBuild                                                       string `json:",omitempty"`
	Build                                                           string `json:",omitempty"`
	Created                                                         time.Time
}

// InstallOutcome records actual completed stages, independently of task-context
// cancellation. LastSaved is the last successful journal write for this exact
// transaction, not a claim that a later read cannot fail. Phase is the terminal
// business outcome; TerminalSaved distinguishes it from its durable recording.
// These values contain no manager, IO capability, or writable shared payload.
type InstallOutcome struct {
	LastSaved                                                             Transaction
	Phase                                                                 string
	Started, CandidateVerified, PreviousVerified, Restored, TerminalSaved bool
}

type Manager struct {
	lifetime                                          context.Context
	cancelLifetime                                    context.CancelFunc
	generation                                        uint64
	activeScopes                                      int
	targetLock                                        *os.File
	Target, StateDir, Identity, Version, Architecture string
	root                                              string
	lock                                              *os.File
	mu                                                sync.Mutex
	journalMu                                         sync.Mutex
	copy                                              func(context.Context, string, string) error
	verify                                            func(context.Context, string, string, string, string) error
}

func Open(target, stateDir, identity, version, arch string) (*Manager, error) {
	target, err := filepath.Abs(target)
	if err != nil {
		return nil, err
	}
	if real, e := filepath.EvalSymlinks(target); e == nil {
		target = real
	}
	stateDir, err = filepath.Abs(stateDir)
	if err != nil {
		return nil, err
	}
	root := filepath.Join(stateDir, "updates")
	if err = os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(root, "run.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = filelock.TryLock(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("another instance owns updates: %w", err)
	}
	digest := sha256.Sum256([]byte(target))
	tf, err := os.OpenFile(filepath.Join(filepath.Dir(target), ".xggit-update-"+hex.EncodeToString(digest[:8])+".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		f.Close()
		return nil, err
	}
	if err = filelock.TryLock(tf); err != nil {
		tf.Close()
		f.Close()
		return nil, fmt.Errorf("another instance owns this application target: %w", err)
	}
	lifetime, cancelLifetime := context.WithCancel(context.Background())
	return &Manager{lifetime: lifetime, cancelLifetime: cancelLifetime, generation: 1, Target: target, StateDir: stateDir, Identity: identity, Version: version, Architecture: arch, root: root, lock: f, targetLock: tf, copy: CopyBundle, verify: VerifyBundle}, nil
}
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cancelLifetime != nil {
		m.generation++
		m.cancelLifetime()
		m.cancelLifetime = nil
	}
	// Cancel immediately, but retain both ownership locks until admitted IO
	// has acknowledged by releasing its scope. A new manager cannot overlap a
	// late copy/verification/rollback on the same installation or state files.
	if m.activeScopes == 0 {
		m.closeLocksLocked()
	}
}
func (m *Manager) closeLocksLocked() {
	if m.lock != nil {
		m.lock.Close()
		m.lock = nil
	}
	if m.targetLock != nil {
		m.targetLock.Close()
		m.targetLock = nil
	}
}
func (m *Manager) dir(id string) string        { return filepath.Join(m.root, "transactions", id) }
func (m *Manager) Backup(t Transaction) string { return filepath.Join(m.dir(t.ID), "previous.app") }
func (m *Manager) RecoveryScript(t Transaction) string {
	return filepath.Join(m.dir(t.ID), "Recover.command")
}
func (m *Manager) Load() (Transaction, error) {
	var t Transaction
	data, err := readLimited(filepath.Join(m.root, "transaction.json"), 32<<10)
	if errors.Is(err, os.ErrNotExist) {
		return t, nil
	}
	if err != nil {
		return t, err
	}
	if len(data) > 32<<10 {
		return t, fmt.Errorf("invalid update transaction")
	}
	if err = json.Unmarshal(data, &t); err != nil {
		return t, err
	}
	if err = t.validate(); err != nil {
		return Transaction{}, err
	}
	if !m.owns(t) {
		return Transaction{}, m.unfinishedElsewhere(t)
	}
	return t, nil
}
func (m *Manager) validate(t Transaction) error {
	if err := t.validate(); err != nil {
		return err
	}
	if !m.owns(t) {
		return fmt.Errorf("update transaction does not belong to this application")
	}
	return nil
}
func (t Transaction) validate() error {
	if t.Build != "" || t.FromBuild != "" {
		if err := CheckBuildUpgrade(t.FromBuild, t.Build); err != nil {
			return err
		}
	}
	id, err := hex.DecodeString(t.ID)
	if err != nil || len(id) != 16 || t.Schema != 1 || t.Identity == "" || filepath.Ext(t.Target) != ".app" {
		return fmt.Errorf("invalid update transaction")
	}
	if !finished(t.Phase) && !Pending(t.Phase) {
		return fmt.Errorf("unknown update phase %q", t.Phase)
	}
	return nil
}
func journalTransaction(t Transaction) Transaction {
	t.Error = strings.ToValidUTF8(t.Error, "�")
	if len(t.Error) > 4096 {
		end := 4096
		for !utf8.RuneStart(t.Error[end]) {
			end--
		}
		t.Error = t.Error[:end]
	}
	return t
}
func (m *Manager) save(t Transaction) error {
	t = journalTransaction(t)
	if err := m.validate(t); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(t, "", "  ")
	return atomicWrite(filepath.Join(m.root, "transaction.json"), data, 0600)
}
func atomicWrite(path string, data []byte, mode os.FileMode) error {
	return atomicWriteFrom(path, mode, func(out io.Writer) error {
		_, err := out.Write(data)
		return err
	})
}
func atomicWriteFrom(path string, mode os.FileMode, write func(io.Writer) error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".xggit-state-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(mode); err == nil {
		err = write(f)
	}
	if err == nil {
		err = f.Sync()
	}
	ce := f.Close()
	if err == nil {
		err = ce
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	return err
}
func validFiles(files []StateFile) error {
	seen := map[string]bool{}
	total := 0
	for _, f := range files {
		allowed := false
		for _, name := range stateFiles {
			if f.Path == name {
				allowed = true
			}
		}
		if !allowed || seen[f.Path] || f.WriteBackup != nil && (f.Path != "collaboration.json" || !f.Exists || len(f.Data) != 0) {
			return fmt.Errorf("invalid state file")
		}
		seen[f.Path] = true
		total += len(f.Data)
	}
	if total > MaxState {
		return fmt.Errorf("state backup exceeds limit")
	}
	return nil
}
func (m *Manager) Prepare(ctx context.Context, version string, files []StateFile) (Transaction, error) {
	return m.prepare(ctx, version, "", "", files)
}

// PrepareLocal binds a synchronous upgrade to the exact numbered builds.
func (m *Manager) PrepareLocal(ctx context.Context, version, fromBuild, build string, files []StateFile) (Transaction, error) {
	if err := CheckBuildUpgrade(fromBuild, build); err != nil {
		return Transaction{}, err
	}
	return m.prepare(ctx, version, fromBuild, build, files)
}

func CheckBuildUpgrade(from, to string) error {
	old, err1 := strconv.ParseUint(from, 10, 64)
	next, err2 := strconv.ParseUint(to, 10, 64)
	if err1 != nil || err2 != nil || old == 0 || next <= old || strconv.FormatUint(old, 10) != from || strconv.FormatUint(next, 10) != to {
		return fmt.Errorf("expected a strictly newer numeric build, got %q to %q", from, to)
	}
	return nil
}

func (m *Manager) verifyBuild(ctx context.Context, path, version, build string) error {
	if err := m.verify(ctx, path, m.Identity, version, m.Architecture); err != nil || build == "" {
		return err
	}
	info, err := ReadBundle(ctx, path)
	if err != nil {
		return err
	}
	if info.Build != build {
		return fmt.Errorf("expected build %s, found %s", build, info.Build)
	}
	return nil
}

func (m *Manager) prepare(ctx context.Context, version, fromBuild, build string, files []StateFile) (Transaction, error) {
	bound, release, ownershipErr := m.beginTransaction(ctx)
	if ownershipErr != nil {
		return Transaction{}, ownershipErr
	}
	defer release()
	ctx = bound

	if err := validFiles(files); err != nil {
		return Transaction{}, err
	}
	if previous, err := m.Load(); err != nil {
		return Transaction{}, err
	} else if previous.ID != "" && (Pending(previous.Phase) || previous.CanConfirm(m.Version)) {
		return Transaction{}, fmt.Errorf("restart the installed update before installing another")
	}
	if err := m.verifyBuild(ctx, m.Target, m.Version, fromBuild); err != nil {
		return Transaction{}, err
	}
	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return Transaction{}, err
	}
	t := Transaction{Schema: 1, ID: hex.EncodeToString(token), Target: m.Target, Identity: m.Identity, From: m.Version, Version: version, Architecture: m.Architecture, Phase: "preparing", FromBuild: fromBuild, Build: build, Created: time.Now().UTC()}
	if err := os.MkdirAll(m.dir(t.ID), 0700); err != nil {
		return t, err
	}
	// Until the journal is committed this directory cannot be recovered through
	// the UI/CLI. A canceled or out-of-space backup must not accumulate partial
	// application copies on every retry. Earlier published transactions stay.
	published := false
	defer func() {
		if !published {
			_ = os.RemoveAll(m.dir(t.ID))
		}
	}()
	if err := m.copy(ctx, m.Target, m.Backup(t)); err != nil {
		return t, err
	}
	if build != "" {
		if err := m.verifyBuild(ctx, m.Backup(t), m.Version, fromBuild); err != nil {
			return t, err
		}
	}
	uiFiles := []StateFile{}
	for _, f := range files {
		if f.Path == "collaboration.json" {
			if f.Exists {
				path := filepath.Join(m.dir(t.ID), "collaboration-backup.json")
				var err error
				if f.WriteBackup != nil {
					err = atomicWriteFrom(path, 0600, f.WriteBackup)
				} else {
					err = atomicWrite(path, f.Data, 0600)
				}
				if err != nil {
					return t, err
				}
			}
		} else {
			uiFiles = append(uiFiles, f)
		}
	}
	data, _ := json.Marshal(uiFiles)
	if err := atomicWrite(filepath.Join(m.dir(t.ID), "state.json"), data, 0600); err != nil {
		return t, err
	}
	script := "#!/bin/sh\nset -eu\nexport XGGIT_STATE_DIR=" + shellQuote(m.StateDir) + "\n" + shellQuote(filepath.Join(m.Backup(t), "Contents/MacOS/xggit")) + " --xggit-recover-update " + shellQuote(t.ID) + "\n"
	if err := atomicWrite(m.RecoveryScript(t), []byte(script), 0700); err != nil {
		return t, err
	}
	if err := m.save(t); err != nil {
		return t, err
	}
	published = true
	return t, nil
}
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }

// Install leaves the old signed application and its exact UI snapshot available.
// Cancellation only cancels download; a completed install remains completed.
func (m *Manager) Install(ctx context.Context, t Transaction, install func(context.Context) error) (InstallOutcome, error) {
	return m.install(ctx, t, install, false)
}

// StageOnExit records a framework handoff. The helper replaces the target only
// after this process exits, so only the next running version can verify it.
func (m *Manager) StageOnExit(ctx context.Context, t Transaction, stage func(context.Context) error) (InstallOutcome, error) {
	return m.install(ctx, t, stage, true)
}

func (m *Manager) install(ctx context.Context, t Transaction, install func(context.Context) error, onExit bool) (InstallOutcome, error) {
	if ctx == nil {
		return InstallOutcome{}, fmt.Errorf("missing installation context")
	}
	// A prepared transaction must settle even when cancellation arrived just
	// before Install. Admission retains the original manager, while the actual
	// installer still sees the original cancellation and is never started then.
	bound, release, ownershipErr := m.beginTransaction(context.WithoutCancel(ctx))
	if ownershipErr != nil {
		return InstallOutcome{}, ownershipErr
	}
	defer release()
	work, cancelWork := context.WithCancel(ctx)
	stopOwnership := context.AfterFunc(bound, cancelWork)
	defer stopOwnership()
	defer cancelWork()
	if bound.Err() != nil {
		cancelWork()
	}
	ctx = work

	var outcome InstallOutcome
	if err := m.validate(t); err != nil {
		return outcome, err
	}
	active, err := m.Load()
	if err != nil {
		return outcome, err
	}
	if active.ID != t.ID || active.Phase != "preparing" || active != t {
		return outcome, fmt.Errorf("update preparation is no longer current")
	}
	outcome.LastSaved = active
	if install == nil {
		return outcome, fmt.Errorf("missing update installer")
	}
	t.Phase = "installing"
	if onExit {
		t.Phase = "staging"
	}
	if err := m.save(t); err != nil {
		return outcome, err
	}
	outcome.Started = true
	outcome.LastSaved = t
	err = ctx.Err()
	if err == nil {
		err = install(ctx)
	}
	if onExit && err == nil {
		// The helper is already armed even if the last journal write fails.
		// Keep the recoverable staging record and never race it with a restore.
		t.Phase = "staged"
		outcome.Phase = t.Phase
		if err := m.save(t); err != nil {
			return outcome, err
		}
		outcome.LastSaved, outcome.TerminalSaved = t, true
		return outcome, nil
	}
	verifyCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err == nil {
		err = m.verifyBuild(verifyCtx, m.Target, t.Version, t.Build)
		outcome.CandidateVerified = err == nil
	}
	if err == nil {
		t.Phase = "installed"
		err = m.save(t)
		if err == nil {
			outcome.Phase = "installed"
			outcome.LastSaved = t
			outcome.TerminalSaved = true
			if t.Build == "" {
				m.prune(t.ID)
			}
			return outcome, nil
		}
	}
	// The framework may have swapped the bundle before reporting cancellation
	// or failure. Retain its actual result and wait for verification/restoration.
	var restoreErr error
	if oldErr := m.verifyBuild(verifyCtx, m.Target, t.From, t.FromBuild); oldErr == nil {
		outcome.PreviousVerified = true
	} else {
		restoreErr = m.restoreBundle(verifyCtx, t)
		outcome.Restored = restoreErr == nil
	}
	t.Phase = "failed"
	t.Error = err.Error()
	failure := err
	if restoreErr != nil {
		t.Phase = "recovery-failed"
		t.Error += "; restoring previous application: " + restoreErr.Error()
		failure = errors.Join(failure, fmt.Errorf("restoring previous application: %w", restoreErr))
	}
	outcome.Phase = t.Phase
	t = journalTransaction(t)
	if saveErr := m.save(t); saveErr != nil {
		failure = errors.Join(failure, fmt.Errorf("saving failed update transaction: %w", saveErr))
	} else {
		outcome.LastSaved = t
		outcome.TerminalSaved = true
	}
	return outcome, failure
}
func (m *Manager) restoreBundle(ctx context.Context, t Transaction) error {
	if err := m.verifyBuild(ctx, m.Backup(t), t.From, t.FromBuild); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(m.Target), ".xggit-restore-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	candidate := filepath.Join(dir, "previous.app")
	if err = m.copy(ctx, m.Backup(t), candidate); err != nil {
		return err
	}
	aside := filepath.Join(dir, "replaced.app")
	moved := false
	if _, e := os.Lstat(m.Target); e == nil {
		if err = os.Rename(m.Target, aside); err != nil {
			return err
		}
		moved = true
	} else if !os.IsNotExist(e) {
		return e
	}
	if err = os.Rename(candidate, m.Target); err != nil {
		if moved {
			_ = os.Rename(aside, m.Target)
		}
		return err
	}
	return nil
}

func (t Transaction) AwaitingSwap() bool { return t.Phase == "staging" || t.Phase == "staged" }

func (t Transaction) MatchesRunning(version, build string) bool {
	return t.Version == version && (t.Build == "" || t.Build == build)
}

func (t Transaction) CanConfirm(version string) bool {
	if t.ID == "" || t.Version != version {
		return false
	}
	if t.Phase == "installed" {
		return true
	}
	// Older clients checked the target while it still contained the old app.
	return t.From != version && (t.AwaitingSwap() || t.Phase == "failed" && t.Error == bundleMismatch)
}

// Healthy confirms exactly the installed transaction owned by this running
// version. A saved result remains an actual fact if cancellation arrives late.
func (m *Manager) Healthy(ctx context.Context, expected Transaction, runningBuild string) (Transaction, error) {
	bound, release, err := m.beginTransaction(ctx)
	if err != nil {
		return Transaction{}, err
	}
	defer release()
	current, err := m.Load()
	if err != nil {
		return Transaction{}, err
	}
	if current != expected || !current.CanConfirm(m.Version) || !current.MatchesRunning(m.Version, runningBuild) {
		return Transaction{}, fmt.Errorf("installed update no longer matches this running version and transaction")
	}
	if current.Phase != "installed" || current.Build != "" {
		if current.Architecture != m.Architecture {
			return Transaction{}, errors.New(bundleMismatch)
		}
		if err := m.verifyBuild(bound, m.Target, current.Version, current.Build); err != nil {
			return Transaction{}, err
		}
	}
	if err := bound.Err(); err != nil {
		return Transaction{}, err
	}
	current.Error = ""
	current.Phase = "healthy"
	if err := m.save(current); err != nil {
		return Transaction{}, err
	}
	if expected.Phase != "installed" || expected.Build != "" {
		m.prune(current.ID)
	}
	return journalTransaction(current), nil
}

// Recover requires exclusive application ownership. It preserves the current
// files in after-state.json before restoring the pre-upgrade UI snapshot.
func (m *Manager) Recover(ctx context.Context, id string) error {
	bound, release, ownershipErr := m.beginTransaction(ctx)
	if ownershipErr != nil {
		return ownershipErr
	}
	defer release()
	ctx = bound

	if err := os.MkdirAll(filepath.Join(m.StateDir, "workspace"), 0700); err != nil {
		return err
	}
	sf, err := os.OpenFile(filepath.Join(m.StateDir, "workspace/session.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer sf.Close()
	if err = filelock.TryLock(sf); err != nil {
		return fmt.Errorf("quit all instances using this session before recovery: %w", err)
	}
	cf, err := os.OpenFile(filepath.Join(m.StateDir, "catalog.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer cf.Close()
	if err = filelock.TryLock(cf); err != nil {
		return fmt.Errorf("quit all catalog writers before recovery: %w", err)
	}
	t, err := m.Load()
	if err != nil {
		return err
	}
	if t.ID != id || t.ID == "" {
		return fmt.Errorf("recovery identity mismatch")
	}
	data, err := readLimited(filepath.Join(m.dir(t.ID), "state.json"), MaxState*2)
	if err != nil {
		return err
	}
	if len(data) > MaxState*2 {
		return fmt.Errorf("state backup exceeds limit")
	}
	var files []StateFile
	if err = json.Unmarshal(data, &files); err != nil {
		return err
	}
	if err = validFiles(files); err != nil {
		return err
	}
	current := []StateFile{}
	for _, f := range files {
		v := StateFile{Path: f.Path}
		v.Data, err = readLimited(filepath.Join(m.StateDir, f.Path), MaxState)
		v.Exists = err == nil
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		current = append(current, v)
	}
	if err = validFiles(current); err != nil {
		return err
	}
	backup, _ := json.Marshal(current)
	if _, e := os.Stat(filepath.Join(m.dir(t.ID), "after-state.json")); os.IsNotExist(e) {
		if err = atomicWrite(filepath.Join(m.dir(t.ID), "after-state.json"), backup, 0600); err != nil {
			return err
		}
	}
	t.Phase = "recovering"
	t.Error = ""
	if err = m.save(t); err != nil {
		return err
	}
	if err = m.restoreBundle(ctx, t); err != nil {
		t.Phase = "recovery-failed"
		t.Error = err.Error()
		_ = m.save(t)
		return err
	}
	for _, f := range files {
		path := filepath.Join(m.StateDir, f.Path)
		if f.Exists {
			err = atomicWrite(path, f.Data, 0600)
		} else {
			err = os.Remove(path)
			if os.IsNotExist(err) {
				err = nil
			}
		}
		if err != nil {
			t.Phase = "recovery-failed"
			t.Error = err.Error()
			_ = m.save(t)
			return fmt.Errorf("previous application restored; state recovery failed (backup retained): %w", err)
		}
	}
	t.Phase = "recovered"
	return m.save(t)
}

func (m *Manager) prune(keep string) {
	entries, err := os.ReadDir(filepath.Join(m.root, "transactions"))
	if err != nil {
		return
	}
	for _, e := range entries {
		id, err := hex.DecodeString(e.Name())
		if err == nil && len(id) == 16 && e.Name() != keep {
			_ = os.RemoveAll(m.dir(e.Name()))
		}
	}
}

func readLimited(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(data)) > limit {
		return nil, fmt.Errorf("state file exceeds limit")
	}
	return data, err
}

func Pending(phase string) bool {
	return phase == "preparing" || phase == "installing" || phase == "staging" || phase == "staged" || phase == "installed" || phase == "recovering" || phase == "recovery-failed"
}

// OfflineStateFiles reads the closed application's exact UI snapshot under the
// installer's state locks. Collaboration is exported separately for recovery.
func OfflineStateFiles(state string, backup func(io.Writer) error) ([]StateFile, error) {
	var files []StateFile
	total := 0
	for _, path := range stateFiles {
		f := StateFile{Path: path}
		if path == "collaboration.json" {
			f.Exists = backup != nil
			f.WriteBackup = backup
		} else {
			data, err := readLimited(filepath.Join(state, path), int64(MaxState-total))
			if err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			f.Exists = err == nil
			f.Data = data
			total += len(data)
		}
		files = append(files, f)
	}
	return files, nil
}
