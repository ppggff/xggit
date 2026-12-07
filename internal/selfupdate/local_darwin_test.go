package selfupdate

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// The fixture's version never changes. plutil reads actual bundle build
// metadata, while the marker file simulates the fixture signature check.
func TestLocalBuildTransaction(t *testing.T) {
	for _, mode := range []string{"health", "wrong-swap", "interrupted"} {
		t.Run(mode, func(t *testing.T) {
			m := fixture(t)
			const ver = "1.0.0"
			plist := func(build string) []byte {
				return []byte(fmt.Sprintf(`<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleVersion</key><string>%s</string></dict></plist>`, build))
			}
			writeBuild := func(build string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(m.Target, "Contents", "Info.plist"), plist(build), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Mkdir(filepath.Join(m.Target, "Contents"), 0700); err != nil {
				t.Fatal(err)
			}
			writeBuild("323")
			m.copy = CopyBundle
			tx, err := m.PrepareLocal(t.Context(), ver, "323", "324", files())
			if err != nil {
				t.Fatal(err)
			}
			if mode == "interrupted" {
				tx.Phase = "installing"
				if err := m.save(tx); err != nil {
					t.Fatal(err)
				}
				writeBuild("324")
				m = reopenHealthFixture(t, m, ver)
				if _, err := m.Healthy(t.Context(), tx, "324"); err == nil {
					t.Fatal("confirmed interrupted exchange")
				}
				if err := m.Recover(t.Context(), tx.ID); err != nil {
					t.Fatal(err)
				}
				if err := m.verifyBuild(t.Context(), m.Target, ver, "323"); err != nil {
					t.Fatal(err)
				}
				return
			}
			out, err := m.Install(t.Context(), tx, func(context.Context) error {
				if mode == "wrong-swap" {
					writeBuild("325")
				} else {
					writeBuild("324")
				}
				return nil
			})
			if mode == "wrong-swap" {
				if err == nil || !out.Restored || out.PreviousVerified || out.Phase != "failed" {
					t.Fatal(out, err)
				}
				if err := m.verifyBuild(t.Context(), m.Target, ver, "323"); err != nil {
					t.Fatal(err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			m = reopenHealthFixture(t, m, ver)
			if _, err := m.Healthy(t.Context(), out.LastSaved, "323"); err == nil {
				t.Fatal("old process confirmed new build")
			}
			writeBuild("323")
			if _, err := m.Healthy(t.Context(), out.LastSaved, "324"); err == nil {
				t.Fatal("confirmed wrong target build")
			}
			writeBuild("324")
			healthy, err := m.Healthy(t.Context(), out.LastSaved, "324")
			if err != nil || healthy.Phase != "healthy" || healthy.Build != "324" {
				t.Fatal(healthy, err)
			}
		})
	}
}
