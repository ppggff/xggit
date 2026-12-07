package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPackValidatesMacOSBundle(t *testing.T) {
	const baseURL = "https://example.test/releases/download/v1.0.0"
	nativeTarget, otherTarget := "darwin-arm64", "darwin-amd64"
	if runtime.GOARCH == "amd64" {
		nativeTarget, otherTarget = otherTarget, nativeTarget
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(t.TempDir(), "release.key")
	if err := os.WriteFile(key, []byte(base64.StdEncoding.EncodeToString(private)), 0600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, target, wantError string
		hasCLI                  bool
	}{
		{name: "valid", target: nativeTarget, hasCLI: true},
		{name: "missing CLI", target: nativeTarget, wantError: "xggitctl is missing"},
		{name: "mislabeled architecture", target: otherTarget, hasCLI: true, wantError: "xggit lacks"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			app := filepath.Join(dir, "xggit.app")
			macOS := filepath.Join(app, "Contents", "MacOS")
			if err := os.MkdirAll(macOS, 0700); err != nil {
				t.Fatal(err)
			}
			plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>test.xggit.release</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleExecutable</key><string>xggit</string>
<key>CFBundleShortVersionString</key><string>1.0.0</string>
<key>XGGitTarget</key><string>%s</string>
<key>XGGitUpdateKey</key><string>%s</string>
</dict></plist>`, tc.target, base64.StdEncoding.EncodeToString(public))
			if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(macOS, "xggit"), binary, 0755); err != nil {
				t.Fatal(err)
			}
			if tc.hasCLI {
				cli := filepath.Join(macOS, "xggitctl")
				if err := os.WriteFile(cli, binary, 0755); err != nil {
					t.Fatal(err)
				}
				signReleaseTestBundle(t, cli)
			}
			signReleaseTestBundle(t, app)

			out := filepath.Join(dir, "release")
			err := pack([]string{"--app", app, "--key", key, "--base-url", baseURL, "--out", out})
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("pack error = %v, want %q", err, tc.wantError)
				}
				if _, err := os.Stat(out); !os.IsNotExist(err) {
					t.Fatalf("rejected bundle left an output directory: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			artifact := "xggit-1.0.0-" + tc.target
			for _, name := range []string{artifact + ".zip", artifact + ".tar.gz", "SHA256SUMS"} {
				if _, err := os.Stat(filepath.Join(out, name)); err != nil {
					t.Fatal(err)
				}
			}
			data, err := os.ReadFile(filepath.Join(out, "update-"+tc.target+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var update manifest
			if err := json.Unmarshal(data, &update); err != nil {
				t.Fatal(err)
			}
			if want := baseURL + "/" + artifact + ".tar.gz"; update.URL != want {
				t.Fatalf("manifest URL = %q, want %q", update.URL, want)
			}
		})
	}
}

func signReleaseTestBundle(t *testing.T, path string) {
	t.Helper()
	if out, err := exec.Command("/usr/bin/codesign", "--force", "--sign", "-", path).CombinedOutput(); err != nil {
		t.Fatalf("signing test bundle: %v: %s", err, out)
	}
}
