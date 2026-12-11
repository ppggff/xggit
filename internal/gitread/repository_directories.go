package gitread

import (
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxRepositoryDirectories = 8192

type RepositoryDirectories struct {
	Path    string
	Entries []RepositoryDirectory
}

type RepositoryDirectory struct {
	Name     string `json:"name"`
	Modified int64  `json:"modified,omitempty"`
	Symlink  bool   `json:"symlink,omitempty"`
}

// These reads browse one directory on a user-selected endpoint before a Git
// root exists. They never run Git or recursively enumerate the filesystem.
func (b *Binding) RepositoryDirectories(parent context.Context, directory string) (RepositoryDirectories, error) {
	if b.executor.SSH.Host == "" {
		return localRepositoryDirectories(parent, directory)
	}
	return sshRepositoryDirectories(parent, b.executor.SSH, directory)
}

func localRepositoryDirectories(ctx context.Context, directory string) (RepositoryDirectories, error) {
	if directory == "" {
		var err error
		directory, err = os.UserHomeDir()
		if err != nil {
			return RepositoryDirectories{}, err
		}
	}
	if !filepath.IsAbs(directory) {
		return RepositoryDirectories{}, fmt.Errorf("仓库目录须为绝对路径")
	}
	directory = filepath.Clean(directory)
	f, err := os.Open(directory)
	if err != nil {
		return RepositoryDirectories{}, err
	}
	defer f.Close()
	result := RepositoryDirectories{Path: directory}
	for {
		if err := ctx.Err(); err != nil {
			return RepositoryDirectories{}, err
		}
		entries, err := f.ReadDir(256)
		for _, entry := range entries {
			if !repositoryDirectoryName(entry.Name()) {
				continue
			}
			symlink := entry.Type()&os.ModeSymlink != 0
			if !entry.IsDir() && !symlink {
				continue
			}
			row := RepositoryDirectory{Name: entry.Name(), Symlink: symlink}
			if symlink {
				info, err := os.Stat(filepath.Join(directory, entry.Name()))
				if err != nil || !info.IsDir() {
					continue
				}
			}
			if info, err := entry.Info(); err == nil {
				row.Modified = info.ModTime().Unix()
			}
			result.Entries = append(result.Entries, row)
		}
		if len(result.Entries) > maxRepositoryDirectories {
			return RepositoryDirectories{}, ErrLimit
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return RepositoryDirectories{}, err
		}
	}
	return result, nil
}

const listRepositoryDirectories = `
directory=${1:-"$HOME"}
CDPATH= cd -P "$directory" || exit 1
printf '%s\0' "$PWD"
if stat -c %Y . >/dev/null 2>&1; then
    format=gnu
elif stat -f %m . >/dev/null 2>&1; then
    format=bsd
else
    format=none
fi
nl='
'
emit_batch() {
    times=
    case "$format" in
        gnu) times=$(stat -c %Y "$@" 2>/dev/null) || times= ;;
        bsd) times=$(stat -f %m "$@" 2>/dev/null) || times= ;;
    esac
    # stat emits one numeric line per argument. On a failed batch, keep the
    # directory rows and leave their timestamps unknown rather than shifting them.
    for item do
        stamp=${times%%"$nl"*}
        case "$times" in *"$nl"*) times=${times#*"$nl"} ;; *) times= ;; esac
        kind=d
        if [ -L "$item" ]; then kind=l; fi
        printf '%s\0%s\0%s\0' "${item#./}" "$kind" "$stamp"
    done
}
set --
for entry in ./* ./.[!.]* ./..?*; do
    if [ -d "$entry" ]; then
        set -- "$@" "$entry"
        if [ "$#" -eq 64 ]; then
            emit_batch "$@"
            set --
        fi
    fi
done
if [ "$#" -ne 0 ]; then emit_batch "$@"; fi
`

func sshRepositoryDirectories(parent context.Context, cfg SSHConfig, directory string) (RepositoryDirectories, error) {
	if directory != "" && (!path.IsAbs(directory) || strings.ContainsAny(directory, "\x00\r\n") || !utf8.ValidString(directory)) {
		return RepositoryDirectories{}, fmt.Errorf("仓库目录须为绝对路径")
	}
	ctx, cancel := context.WithTimeout(WithSSH(parent, cfg), 12*time.Second)
	defer cancel()
	remote := "/bin/sh -c " + shellQuote(listRepositoryDirectories) + " xggit-browse " + shellQuote(directory)
	cmd := sshRemoteCommand(ctx, cfg, remote)
	result := executeBuffered(ctx, gitQuery{Dir: cfg.Location(directory), Operation: "browse-directories", Limit: 4 << 20}, cmd, commandFailure)
	if result.Err != nil {
		return RepositoryDirectories{}, result.Err
	}
	data := string(result.Output)
	if !strings.HasSuffix(data, "\x00") {
		return RepositoryDirectories{}, fmt.Errorf("远程目录响应无效")
	}
	records := strings.Split(strings.TrimSuffix(data, "\x00"), "\x00")
	if !path.IsAbs(records[0]) || strings.ContainsAny(records[0], "\r\n") || !utf8.ValidString(records[0]) {
		return RepositoryDirectories{}, fmt.Errorf("远程目录响应无效")
	}
	if (len(records)-1)%3 != 0 {
		return RepositoryDirectories{}, fmt.Errorf("远程目录响应无效")
	}
	if (len(records)-1)/3 > maxRepositoryDirectories {
		return RepositoryDirectories{}, ErrLimit
	}
	browse := RepositoryDirectories{Path: records[0]}
	seen := map[string]bool{}
	for i := 1; i < len(records); i += 3 {
		name, kind := records[i], records[i+1]
		if !repositoryDirectoryName(name) || seen[name] || kind != "d" && kind != "l" {
			continue
		}
		seen[name] = true
		stamp, _ := strconv.ParseInt(records[i+2], 10, 64)
		browse.Entries = append(browse.Entries, RepositoryDirectory{Name: name, Symlink: kind == "l", Modified: stamp})
	}
	return browse, nil
}

func repositoryDirectoryName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\x00\r\n") && utf8.ValidString(name)
}
