package diagnostic

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// FileEffect describes an actual completed metadata operation, never a plan.
// Names are managed basenames; raw contents and directory capabilities stay here.
type FileEffect struct {
	Name                    string
	Kind                    string
	BeforeBytes, AfterBytes int64
}

type maintenanceFileChange struct {
	name, temporary string
	before          os.FileInfo
	afterBytes      int64
}

type maintenanceFiles struct {
	dir     string
	changes []maintenanceFileChange
	closed  bool
}

var errMaintenanceFileChanged = errors.New("diagnostic maintenance file changed")
var errMaintenancePlanClosed = errors.New("diagnostic maintenance plan closed")

// The disk owner is paused while this private plan exists. Preparation may only
// create disposable siblings; it never deletes or replaces retained records.
func prepareMaintenanceFiles(ctx context.Context, dir string, c Config, mode string, now time.Time) (_ *maintenanceFiles, err error) {
	if mode != "expired" && mode != "all" {
		return nil, errors.New("invalid diagnostic maintenance mode")
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	p := &maintenanceFiles{dir: dir}
	defer func() {
		if err != nil {
			p.discard()
		}
	}()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		if strings.HasPrefix(e.Name(), ".log-clean-") && e.Type().IsRegular() {
			st, e2 := e.Info()
			if e2 != nil {
				return nil, e2
			}
			p.changes = append(p.changes, maintenanceFileChange{name: e.Name(), before: st})
		}
	}
	keep := map[string]bool{}
	for _, name := range logFilenames(c.Files) {
		keep[name] = true
	}
	for _, name := range logFilenames(8) {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		path := filepath.Join(dir, name)
		st, e := os.Lstat(path)
		if os.IsNotExist(e) {
			continue
		}
		if e != nil {
			return nil, e
		}
		if !st.Mode().IsRegular() {
			return nil, errors.New("not a regular log file")
		}
		change := maintenanceFileChange{name: name, before: st}
		if mode == "all" || !keep[name] {
			p.changes = append(p.changes, change)
			continue
		}
		f, e := os.Open(path)
		if e != nil {
			return nil, e
		}
		actual, e := f.Stat()
		if e != nil || !sameMaintenanceFile(st, actual) {
			f.Close()
			if e != nil {
				return nil, e
			}
			return nil, errMaintenanceFileChanged
		}
		if st.Size() > 8<<20 {
			if _, e = f.Seek(st.Size()-(8<<20), io.SeekStart); e != nil {
				f.Close()
				return nil, e
			}
		}
		data, changed, e := retainedLogData(ctx, f, c, now, st.Size())
		closeErr := f.Close()
		if e == nil {
			e = closeErr
		}
		if e != nil {
			return nil, e
		}
		if !changed {
			continue
		}
		if len(data) > 0 {
			temp, e := os.CreateTemp(dir, ".log-clean-*")
			if e != nil {
				return nil, e
			}
			change.temporary = temp.Name()
			p.changes = append(p.changes, change) // Own the sibling before any write can fail.
			if _, e = temp.Write(data); e == nil {
				e = temp.Sync()
			}
			closeErr := temp.Close()
			if e == nil {
				e = closeErr
			}
			if e != nil {
				return nil, e
			}
			p.changes[len(p.changes)-1].afterBytes = int64(len(data))
		} else {
			p.changes = append(p.changes, change)
		}
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	return p, nil
}

func retainedLogData(ctx context.Context, in io.Reader, c Config, now time.Time, size int64) ([]byte, bool, error) {
	changed := size > int64(c.FileBytes())
	scan := bufio.NewScanner(io.LimitReader(in, 8<<20))
	scan.Buffer(make([]byte, 4096), 8<<20)
	var data []byte
	for scan.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		var e Entry
		if json.Unmarshal(scan.Bytes(), &e) != nil || !validEntry(e) || c.Days > 0 && e.Started.Before(now.AddDate(0, 0, -c.Days)) {
			changed = true
			continue
		}
		data = append(data, scan.Bytes()...)
		data = append(data, '\n')
		for len(data) > c.FileBytes() {
			i := bytes.IndexByte(data, '\n')
			if i < 0 {
				data = nil
				break
			}
			data = data[i+1:]
			changed = true
		}
	}
	if err := scan.Err(); err != nil {
		return nil, false, err
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	return data, changed, nil
}

func sameMaintenanceFile(before, after os.FileInfo) bool {
	return before != nil && after != nil && after.Mode().IsRegular() && os.SameFile(before, after) && before.Size() == after.Size() && before.ModTime().Equal(after.ModTime()) && before.Mode() == after.Mode()
}

// Only the owner which pauses the writer may call commit. Once admitted, the
// bounded final metadata operations settle serially, retaining a real prefix.
func (p *maintenanceFiles) commit() ([]FileEffect, error) {
	if p == nil || p.closed {
		return nil, errMaintenancePlanClosed
	}
	p.closed = true
	var effects []FileEffect
	for i := range p.changes {
		c := &p.changes[i]
		path := filepath.Join(p.dir, c.name)
		st, err := os.Lstat(path)
		if err != nil {
			return effects, err
		}
		if !sameMaintenanceFile(c.before, st) {
			return effects, errMaintenanceFileChanged
		}
		kind := "removed"
		if c.temporary != "" {
			if err = os.Rename(c.temporary, path); err != nil {
				return effects, err
			}
			c.temporary = ""
			kind = "rewritten"
		} else if err = os.Remove(path); err != nil {
			return effects, err
		}
		effects = append(effects, FileEffect{Name: c.name, Kind: kind, BeforeBytes: c.before.Size(), AfterBytes: c.afterBytes})
	}
	return effects, nil
}

func (p *maintenanceFiles) discard() {
	if p == nil {
		return
	}
	p.closed = true
	for i := range p.changes {
		if p.changes[i].temporary != "" {
			_ = os.Remove(p.changes[i].temporary)
			p.changes[i].temporary = ""
		}
	}
}
