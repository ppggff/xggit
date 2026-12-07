package gitread

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/pkg/sftp"
)

type stdioSFTP struct {
	io.Reader
	io.Writer
}

func (stdioSFTP) Close() error { return nil }
func TestNativeSFTPServerProcess(t *testing.T) {
	if os.Getenv("XGGIT_TEST_SFTP_SERVER") != "1" {
		return
	}
	server, err := sftp.NewServer(stdioSFTP{os.Stdin, os.Stdout}, sftp.ReadOnly())
	if err != nil {
		os.Exit(2)
	}
	err = server.Serve()
	server.Close()
	if err != nil && !errors.Is(err, io.EOF) {
		os.Exit(3)
	}
	os.Exit(0)
}
func nativeFixtureConfig(t *testing.T, mode string) SSHConfig {
	t.Helper()
	client := filepath.Join(t.TempDir(), "ssh-native-fixture")
	script := "#!/bin/sh\nfor last do :; done\nif [ \"$last\" = sftp ]; then\n"
	switch mode {
	case "sftp":
		script += "exec env XGGIT_TEST_SFTP_SERVER=1 " + shellQuote(os.Args[0]) + " -test.run='^TestNativeSFTPServerProcess$'\n"
	case "tools":
		script += "printf 'subsystem request failed on channel 0\\n' >&2\nexit 255\n"
	case "version":
		script += "printf '\\000\\000\\000\\005\\002\\000\\000\\000\\004'\nexit 0\n"
	case "denied":
		script += "printf 'Permission denied (publickey).\\n' >&2\nexit 255\n"
	case "slow":
		script += "exec sleep 30\n"
	case "stderr":
		script += "head -c 70000 /dev/zero >&2\nexec sleep 30\n"
	default:
		script += "printf 'bad protocol'\nexit 0\n"
	}
	script += "fi\nexec 3<&0\n/bin/sh -c \"$last\" <&3 &\nwait \"$!\"\n"
	if err := os.WriteFile(client, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	return SSHConfig{Host: "native-files-fixture", Adapter: "ssh-native", Python: "/must/not/run/python", client: client}
}
func TestNativeFilesBytePathsAndFiniteErrors(t *testing.T) {
	for _, mode := range []string{"sftp", "tools", "version"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			cfg := nativeFixtureConfig(t, mode)
			b := NewBinding(Executor{SSH: cfg})
			ctx := WithBinding(context.Background(), b)
			r := &Repo{Path: root, Common: filepath.Join(root, ".git"), Endpoint: cfg, binding: b}
			for _, name := range []string{"new\nline ' $ [x].bin", string([]byte{'x', 0xff, 'y'})} {
				data := []byte{'a', 0, 0xff, '\n'}
				if err := os.WriteFile(filepath.Join(root, name), data, 0600); err != nil {
					if !utf8.ValidString(name) {
						t.Log("host filesystem cannot create raw-byte filename:", err)
						continue
					}
					t.Fatal(err)
				}
				got, err := r.WorkingFileContext(ctx, name, 100)
				if err != nil || !bytes.Equal(got, data) {
					t.Fatal(name, got, err)
				}
			}
			linkText := "not-present\n\n"
			if err := os.Symlink(linkText, filepath.Join(root, "link")); err != nil {
				t.Fatal(err)
			}
			raw, err := r.WorkingFileContext(ctx, "link", len(linkText))
			if err != nil || string(raw) != linkText {
				t.Fatal("link newlines changed", string(raw), err)
			}
			size, err := r.BlobSize(ctx, "WORKTREE", "link")
			if err != nil || size != int64(len(linkText)) {
				t.Fatal("link size", size, err)
			}
			if _, err := r.WorkingFileContext(ctx, "missing", 100); !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			want := map[string]string{"sftp": "sftp", "tools": "ssh-tools", "version": "ssh-tools"}[mode]
			if info := b.Info(); info.Files.Backend != want || info.Files.Scope != "client-path-checks" {
				t.Fatal(info)
			}
			if info := r.ProviderInfo(); info.Backend != "ssh-native" || info.Files.Backend != want {
				t.Fatal(info)
			}
			// A file failure must never turn a working SFTP channel into tool fallback.
			if mode == "sftp" && b.Info().Files.FallbackReason != "" {
				t.Fatal(b.Info())
			}
		})
	}
}
func TestNativeSFTPFailureDoesNotDowngrade(t *testing.T) {
	for _, mode := range []string{"denied", "malformed", "slow"} {
		t.Run(mode, func(t *testing.T) {
			cfg := nativeFixtureConfig(t, mode)
			f := newNativeFiles(cfg)
			budget := 3 * time.Second
			if mode == "slow" {
				budget = 150 * time.Millisecond
			}
			ctx, cancel := context.WithTimeout(context.Background(), budget)
			defer cancel()
			_, err := f.Read(WithExecutor(ctx, Executor{SSH: cfg}), repositoryRoot{path: t.TempDir()}, "file", 100)
			if err == nil || errors.Is(err, errSFTPUnavailable) || f.Info().Backend == "ssh-tools" {
				t.Fatal("downgraded", mode, err, f.Info())
			}
			if mode == "slow" && !errors.Is(err, context.DeadlineExceeded) {
				t.Fatal(err)
			}
			if mode != "slow" && !errors.Is(err, ErrSSH) {
				t.Fatal("unclassified handshake failure", err)
			}
		})
	}
}
func TestNativeSFTPClassifierIsNarrow(t *testing.T) {
	for _, text := range []string{"Permission denied", "Connection closed", "Host key verification failed", "subsystem request failed in a path", ""} {
		if sftpUnavailableMessage(text) {
			t.Fatal(text)
		}
	}
	if !sftpUnavailableMessage("subsystem request failed on channel 0\n") {
		t.Fatal("no subsystem rejection")
	}
	if strings.Contains(basicFilesScript, "python") {
		t.Fatal("tool fallback invokes helper")
	}
}

func TestNativeFilesBindingSelectionAndEndpointObservationSeparate(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "file"), []byte("content"), 0600)
	transport, err := NewSSHTransport()
	if err != nil {
		t.Fatal(err)
	}
	defer transport.Close()
	cfg, err := transport.Bind(nativeFixtureConfig(t, "tools"))
	if err != nil {
		t.Fatal(err)
	}
	first := newNativeFiles(cfg)
	ctx := WithExecutor(context.Background(), Executor{SSH: cfg})
	if _, err := first.Read(ctx, repositoryRoot{path: root}, "file", 100); err != nil {
		t.Fatal(err)
	}
	sftpCfg := nativeFixtureConfig(t, "sftp")
	script, err := os.ReadFile(sftpCfg.client)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg.client, script, 0700); err != nil {
		t.Fatal(err)
	}
	second := newNativeFiles(cfg)
	if _, err := second.Read(ctx, repositoryRoot{path: root}, "file", 100); err != nil {
		t.Fatal(err)
	}
	if first.Info().Backend != "ssh-tools" || second.Info().Backend != "sftp" || first.LastObservedInfo().Backend != "sftp" {
		t.Fatal(first.Info(), second.Info(), first.LastObservedInfo())
	}
	if _, err := first.Read(ctx, repositoryRoot{path: root}, "file", 100); err != nil {
		t.Fatal(err)
	}
	if first.Info().Backend != "ssh-tools" || second.Info().Backend != "sftp" || second.LastObservedInfo().Backend != "ssh-tools" {
		t.Fatal("binding summary was overwritten", first.Info(), second.Info())
	}
}

func TestNativeSFTPStderrOverflowCancelsSilentHandshake(t *testing.T) {
	cfg := nativeFixtureConfig(t, "stderr")
	files := newNativeFiles(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	start := time.Now()
	_, err := files.Read(WithExecutor(ctx, Executor{SSH: cfg}), repositoryRoot{path: t.TempDir()}, "file", 10)
	if !errors.Is(err, ErrLimit) || time.Since(start) > 2*time.Second || files.Info().Backend == "ssh-tools" {
		t.Fatal(err, time.Since(start), files.Info())
	}
}
