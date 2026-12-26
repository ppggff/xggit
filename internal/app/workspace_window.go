// Native mounting. Preserve per-instance window geometry.
package app

import (
	"encoding/json"
	"github.com/egoist/mygo"
	"os"
	"path/filepath"
)

// Window geometry uses the same per-instance state directory, including QA.
type workspaceWindowStore struct{ path string }

func (s workspaceWindowStore) LoadWindowStates() (map[string]mygo.WindowState, error) {
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var states map[string]mygo.WindowState
	err = json.Unmarshal(data, &states)
	return states, err
}
func (s workspaceWindowStore) SaveWindowStates(states map[string]mygo.WindowState) error {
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
