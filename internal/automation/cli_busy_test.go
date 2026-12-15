package automation

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestLocalBusyRetriesOnlyRefusedReads(t *testing.T) {
	const id = "aaaa0000-0000-4000-8000-000000000001"
	for _, tc := range []struct {
		action     string
		busy, want int
		code       string
	}{
		{"read", 1, 2, ""}, {"read", 10, 4, "server_busy"}, {"open", 1, 1, "server_busy"},
	} {
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if int(calls.Add(1)) <= tc.busy {
				http.Error(w, "busy", http.StatusTooManyRequests)
				return
			}
			w.Header().Set("X-Xggit-Instance", id)
			w.Header().Set("X-Xggit-Run", "run")
			w.Write([]byte(`{"data":{"ok":true}}`))
		}))
		dir := t.TempDir()
		file := DiscoveryPath(dir)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(Discovery{Version: CLIProtocol, Instance: id, Run: "run", URL: server.URL + "/query", Token: strings.Repeat("a", 64)})
		if err := os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
		args, _ := json.Marshal(ObjectRequest{Action: tc.action, URI: "xggit://ui/history/latest"})
		_, err := CallCLI(context.Background(), dir, id, Request{Local: true, Method: "cli.object", Arguments: args})
		server.Close()
		var e *Error
		if int(calls.Load()) != tc.want || tc.code == "" && err != nil || tc.code != "" && (!errors.As(err, &e) || e.Code != tc.code) {
			t.Fatal(tc, calls.Load(), err)
		}
	}
}
