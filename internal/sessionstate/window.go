package sessionstate

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// WindowStore is isolated under the same state root. Only the caller
// knows the native window value type.
type WindowStore[T any] struct{ path string }

func Window[T any](directory string) WindowStore[T] {
	return WindowStore[T]{filepath.Join(directory, "window.json")}
}

func (s WindowStore[T]) LoadWindowStates() (map[string]T, error) {
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var states map[string]T
	err = json.Unmarshal(data, &states)
	return states, err
}
func (s WindowStore[T]) SaveWindowStates(states map[string]T) error {
	data, err := json.Marshal(states)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(s.path), ".window-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	ce := f.Close()
	if err == nil {
		err = ce
	}
	if err == nil {
		err = os.Rename(name, s.path)
	}
	return err
}
