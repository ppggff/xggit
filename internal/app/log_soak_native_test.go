//go:build xggit_log_soak

package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNativeLogSoakFinalReceiptWaitsForWriterAndFailures(t *testing.T) {
	for _, broken := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "writer-failure"}[broken], func(t *testing.T) {
			root := t.TempDir()
			if broken {
				if err := os.Mkdir(filepath.Join(root, "sample.json"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			p := &nativeLogSoak{root: root, writer: make(chan logSoakMessage, 2), writeFailure: make(chan string, 1)}
			go p.writeLoop()
			p.publish("sample.json", map[string]any{"sample": true}, false)
			p.finish(map[string]any{"Complete": true, "Validated": true})
			deadline := time.Now().Add(3 * time.Second)
			for {
				data, err := os.ReadFile(filepath.Join(root, "native-soak-result.json"))
				if err == nil {
					var result struct {
						Validated bool
						Issues    []string
					}
					if err := json.Unmarshal(data, &result); err != nil {
						t.Fatal(err)
					}
					if result.Validated == broken || broken && len(result.Issues) == 0 {
						t.Fatalf("wrong receipt: %s", data)
					}
					if _, err := os.Stat(filepath.Join(root, "control.json")); err != nil {
						t.Fatal("receipt preceded stop request", err)
					}
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("writer never finalized", err)
				}
				time.Sleep(time.Millisecond)
			}
		})
	}
}
