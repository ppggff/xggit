//go:build darwin || linux

package sessionstate

import (
	"syscall"
	"testing"
)

func TestCloseReleasesLockWithInheritedDescriptor(t *testing.T) {
	dir := t.TempDir()
	s, _, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Save([]byte(`{"draft":"preserved"}`)); err != nil {
		t.Fatal(err)
	}
	// dup keeps the same open description, as a forked child's pre-exec fd does.
	inherited, err := syscall.Dup(int(s.lock.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(inherited)
	if other, _, err := Open(dir); err == nil {
		other.Close()
		t.Fatal("writer lock released too early")
	}
	s.Close()
	next, data, err := Open(dir)
	if err != nil {
		t.Fatal("closed owner retained by inherited fd", err)
	}
	defer next.Close()
	if string(data) != `{"draft":"preserved"}` {
		t.Fatal("saved state lost", string(data))
	}
	if other, _, err := Open(dir); err == nil {
		other.Close()
		t.Fatal("new owner not exclusive")
	}
}
