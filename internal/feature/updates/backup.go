package updates

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"xggit/internal/collaboration"
	"xggit/internal/selfupdate"

	"github.com/egoist/mygo"
)

// Backup is used synchronously at the admitted checkpoint. The returned
// writer captures the collaboration snapshot, never the live application.
type Backup struct {
	Directory, Workspace string
	Window               func() (mygo.WindowState, bool)
	CollaborationBackup  func() func(io.Writer) error
}

// StateFiles preserves the byte-exact catalog, the current window's normal
// bounds and the distinction between a missing file and an empty file.
func (b Backup) StateFiles(settings, workspace []byte) ([]selfupdate.StateFile, error) {
	files := []selfupdate.StateFile{{Path: "settings.json", Data: settings, Exists: true}, {Path: "workspace/session.json", Data: workspace, Exists: true}}
	path := filepath.Join(b.Workspace, "window.json")
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	exists := err == nil
	if current, ok := b.Window(); ok {
		if (current.Maximized || current.FullScreen) && exists {
			var saved map[string]mygo.WindowState
			if json.Unmarshal(data, &saved) == nil {
				if v, ok := saved["main"]; ok {
					v.Maximized = current.Maximized
					v.FullScreen = current.FullScreen
					current = v
				}
			}
		}
		data, err = json.Marshal(map[string]mygo.WindowState{"main": current})
		if err != nil {
			return nil, err
		}
		exists = true
	}
	files = append(files, selfupdate.StateFile{Path: "workspace/window.json", Data: data, Exists: exists})
	// Preserve the exact catalog bytes, including a version this build cannot
	// interpret. Installing an update must not replace them with an empty model.
	data, err = os.ReadFile(filepath.Join(b.Directory, "catalog.json"))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	files = append(files, selfupdate.StateFile{Path: "catalog.json", Data: data, Exists: err == nil})
	collaborationBackup := selfupdate.StateFile{Path: collaboration.StorageFile}
	if b.CollaborationBackup != nil {
		collaborationBackup.WriteBackup = b.CollaborationBackup()
		collaborationBackup.Exists = collaborationBackup.WriteBackup != nil
	} else if _, err := os.Stat(filepath.Join(b.Directory, collaboration.StorageFile)); !os.IsNotExist(err) {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("协作存储不可用，无法备份更新前的 Todo、评论和草稿")
	}
	files = append(files, collaborationBackup)
	return files, nil
}
