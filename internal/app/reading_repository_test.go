package app

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type repositoryEntry struct {
	name string
	mode fs.FileMode
	data []byte
}

// Only the files at the end of setup are shared, never a checkout, an inode,
// a Git process or an App. Some tests remove objects or damage the index.
var readingRepositories sync.Map // Git environment and object format -> []repositoryEntry

func readingRepository(t *testing.T, format string) string {
	t.Helper()
	dir := t.TempDir()
	key := []string{format}
	for _, v := range os.Environ() {
		if strings.HasPrefix(v, "GIT_") || strings.HasPrefix(v, "HOME=") || strings.HasPrefix(v, "XDG_CONFIG_HOME=") || strings.HasPrefix(v, "PATH=") {
			key = append(key, v)
		}
	}
	env := strings.Join(key, "\x00")
	if cached, ok := readingRepositories.Load(env); ok {
		for _, file := range cached.([]repositoryEntry) {
			path := filepath.Join(dir, file.name)
			var err error
			switch {
			case file.mode.IsDir():
				err = os.Mkdir(path, file.mode.Perm())
			case file.mode&os.ModeSymlink != 0:
				err = os.Symlink(string(file.data), path)
			default:
				err = os.WriteFile(path, file.data, file.mode.Perm())
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		// The index records stat information for the original checkout.
		creationGit(t, dir, "update-index", "--refresh")
		return dir
	}
	initArgs := []string{"init"}
	if format != "" {
		initArgs = append(initArgs, "--object-format="+format)
	}
	creationGit(t, dir, initArgs...)
	creationGit(t, dir, "config", "user.name", "Reading Fixture")
	creationGit(t, dir, "config", "user.email", "reading@example.test")
	if err := os.MkdirAll(filepath.Join(dir, "deep/nested"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"README.md": "# First\n", "other.txt": "old\n", "deep/nested/你好 file.go": "package main\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("deep", filepath.Join(dir, "linked")); err != nil {
		t.Fatal(err)
	}
	// Git can otherwise leave a detached maintenance process creating and
	// removing .git/objects/maintenance.lock while we copy the repository.
	commit := func(args ...string) {
		t.Helper()
		creationGit(t, dir, append([]string{"-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit"}, args...)...)
	}
	creationGit(t, dir, "add", ".")
	commit("-m", "First")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Second\n\nhello\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "other.txt"), []byte("new\n"), 0600); err != nil {
		t.Fatal(err)
	}
	commit("-am", "Second")
	readingRepositories.Store(env, repositoryFiles(t, dir))
	return dir
}

func repositoryFiles(t *testing.T, root string) []repositoryEntry {
	t.Helper()
	var files []repositoryEntry
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || path == root {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		name, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		file := repositoryEntry{name: name, mode: info.Mode()}
		switch {
		case entry.IsDir():
		case file.mode&os.ModeSymlink != 0:
			var target string
			target, err = os.Readlink(path)
			file.data = []byte(target)
		default:
			file.data, err = os.ReadFile(path)
		}
		files = append(files, file)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}
