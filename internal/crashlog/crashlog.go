// Package crashlog keeps the report that the Go runtime writes when a panic or
// another fatal error ends the application.
package crashlog

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"xggit/internal/filelock"
)

const (
	kept     = 5
	lockWait = 2 * time.Second
)

// Log receives the report of one run. Its lock tells other runs that the file
// is in use.
type Log struct{ file *os.File }

// Open directs the report of a crash to a file of its own in dir. It returns
// the reports that runs since the last call left there, oldest first.
func Open(dir, build string, now time.Time) (*Log, []string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, err
	}
	starting, err := lock(filepath.Join(dir, "lock"))
	if err != nil {
		return nil, nil, err
	}
	defer starting.Close()
	reports, err := collect(dir)
	if err != nil {
		return nil, reports, err
	}
	f, err := os.OpenFile(filepath.Join(dir, fmt.Sprintf("run-%d.log", os.Getpid())), os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, reports, err
	}
	err = filelock.TryLock(f)
	if err == nil {
		_, err = fmt.Fprintf(f, "%s, started %s\n", build, now.Format(time.RFC3339))
	}
	l := &Log{f}
	if err == nil {
		err = l.Arm()
	}
	if err != nil {
		f.Close()
		return nil, reports, err
	}
	return l, reports, nil
}

// lock lets one run at a time sort out the directory. Without it a run could
// remove the file that another has created but not locked yet.
func lock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	for end := time.Now().Add(lockWait); ; time.Sleep(5 * time.Millisecond) {
		if err = filelock.TryLock(f); err == nil {
			return f, nil
		}
		if time.Now().After(end) {
			f.Close()
			return nil, err
		}
	}
}

// files lists the logs in dir whose names start with prefix, in name order.
func files(dir, prefix string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), prefix) && strings.HasSuffix(e.Name(), ".log") {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	return paths, nil
}

// Arm directs the report here again after something else has redirected it.
func (l *Log) Arm() error {
	if l == nil {
		return nil
	}
	return debug.SetCrashOutput(l.file, debug.CrashOptions{})
}

// collect names the reports of ended runs and removes the files of those that
// ended without one.
func collect(dir string) ([]string, error) {
	ended, err := files(dir, "run-")
	if err != nil {
		return nil, err
	}
	var reports []string
	for _, path := range ended {
		written, at, err := report(path)
		if err != nil {
			continue
		}
		if !written {
			_ = os.Remove(path)
			continue
		}
		name := filepath.Join(dir, fmt.Sprintf("crash-%s-%s", at.Format("20060102-150405"), filepath.Base(path)[len("run-"):]))
		if err := os.Rename(path, name); err == nil {
			reports = append(reports, name)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return reports, err
		}
	}
	all, err := files(dir, "crash-")
	if err != nil {
		return reports, err
	}
	for _, old := range all[:max(0, len(all)-kept)] {
		_ = os.Remove(old)
		reports = slices.DeleteFunc(reports, func(path string) bool { return path == old })
	}
	slices.Sort(reports)
	return reports, nil
}

// report tells whether an ended run wrote anything after the line that names
// its build, and when. A run that has not ended is an error.
func report(path string) (bool, time.Time, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return false, time.Time{}, err
	}
	defer f.Close()
	if err := filelock.TryLock(f); err != nil {
		return false, time.Time{}, err
	}
	info, err := f.Stat()
	if err != nil {
		return false, time.Time{}, err
	}
	r := bufio.NewReader(f)
	if _, err := r.ReadString('\n'); err != nil && err != io.EOF {
		return false, time.Time{}, err
	}
	_, err = r.ReadByte()
	return err == nil, info.ModTime(), nil
}
