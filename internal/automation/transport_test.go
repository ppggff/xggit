package automation

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func startTest(t *testing.T, q Query) (string, *Server) {
	t.Helper()
	dir := t.TempDir()
	s, e := Start(dir, q)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.Close)
	return dir, s
}
func testQuery(context.Context, Request) Response {
	return Response{Data: json.RawMessage(`{"readOnly":true}`), Ready: true, Key: "key"}
}
func TestPrivateTransportAuthorizationAndReadOnly(t *testing.T) {
	dir, s := startTest(t, testQuery)
	d, e := ReadDiscoveryFile(DiscoveryPath(dir))
	if e != nil || d.Instance != s.info.Instance {
		t.Fatal(e)
	}
	st, _ := os.Stat(DiscoveryPath(dir))
	if st.Mode().Perm() != 0600 {
		t.Fatal(st.Mode())
	}
	cases := []struct {
		body, token, origin, host string
		want                      int
	}{
		{`{"method":"state"}`, d.Token, "", "", 200},
		{`{"method":"state"}`, "bad", "", "", 401},
		{`{"method":"state"}`, d.Token, "http://other.invalid", "", 403},
		{`{"method":"state"}`, d.Token, "", "other.invalid", 403},
		{`{"method":"execute","id":"app.restart"}`, d.Token, "", "", 400},
		{`{"method":"state","arguments":{}}`, d.Token, "", "", 400},
		{`{"method":"state"} {}`, d.Token, "", "", 400},
		{`{"method":"commands","query":"` + strings.Repeat("a", 5000) + `"}`, d.Token, "", "", 400},
	}
	for _, c := range cases {
		r, _ := http.NewRequest("POST", d.URL, strings.NewReader(c.body))
		r.Header.Set("Authorization", "Bearer "+c.token)
		r.Header.Set("Origin", c.origin)
		if c.host != "" {
			r.Host = c.host
		}
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		if res.StatusCode != c.want {
			t.Fatalf("%d want %d", res.StatusCode, c.want)
		}
	}
	got, err := Call(context.Background(), dir, Request{Method: "state"})
	if err != nil || !got.Ready {
		t.Fatal(got, err)
	}
	s.Close()
	if _, err = os.Stat(DiscoveryPath(dir)); !os.IsNotExist(err) {
		t.Fatal("manifest remains", err)
	}
	if _, err = Call(context.Background(), dir, Request{Method: "state"}); err == nil {
		t.Fatal("disabled accepted")
	}
}
func TestTransportWaitChangeCompletionCancellationAndRestart(t *testing.T) {
	var count atomic.Int32
	var terminal atomic.Bool
	dir, s := startTest(t, func(_ context.Context, _ Request) Response {
		n := count.Add(1)
		return Response{Data: json.RawMessage(`{}`), Key: map[bool]string{true: "next", false: "first"}[n > 1], Ready: terminal.Load()}
	})
	got, err := Call(context.Background(), dir, Request{Method: "wait", Run: "run", RequestID: "id", After: "first", WaitMillis: 1000})
	if err != nil || got.Key != "next" || got.Ready {
		t.Fatal(got, err)
	}
	terminal.Store(true)
	got, err = Call(context.Background(), dir, Request{Method: "wait", Run: "run", RequestID: "id", After: "next"})
	if err != nil || !got.Ready {
		t.Fatal(got, err)
	}
	terminal.Store(false)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	_, err = Call(ctx, dir, Request{Method: "wait", Run: "run", RequestID: "id", WaitMillis: 1000})
	if err == nil || terminal.Load() {
		t.Fatal("canceled wait affected task", err)
	}
	old := s.info
	next, err := Start(dir, testQuery)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	s.Close()
	d, err := ReadDiscoveryFile(DiscoveryPath(dir))
	if err != nil || d.Instance != next.info.Instance || d.Token == old.Token || d.Instance == old.Instance {
		t.Fatal("old close removed new manifest or reused credentials", d, err)
	}
	if _, err = Call(context.Background(), dir, Request{Method: "state"}); err != nil {
		t.Fatal("client did not rediscover", err)
	}
}
func TestDiscoveryRejectsUnsafeFilesAndRemoteEndpoints(t *testing.T) {
	dir, _ := startTest(t, testQuery)
	file := DiscoveryPath(dir)
	original, _ := os.ReadFile(file)
	var d Discovery
	json.Unmarshal(original, &d)
	d.URL = "http://example.com/query"
	b, _ := json.Marshal(d)
	os.WriteFile(file, b, 0600)
	if _, err := ReadDiscoveryFile(file); err == nil {
		t.Fatal("remote endpoint accepted")
	}
	os.WriteFile(file, original, 0600)
	os.Chmod(file, 0644)
	if _, err := ReadDiscoveryFile(file); err == nil {
		t.Fatal("public credential accepted")
	}
	os.Chmod(file, 0600)
	link := filepath.Join(dir, "link")
	os.Symlink(file, link)
	if _, err := ReadDiscoveryFile(link); err == nil {
		t.Fatal("symlink accepted")
	}
	outside := t.TempDir()
	os.RemoveAll(filepath.Dir(file))
	os.Symlink(outside, filepath.Dir(file))
	if _, err := Start(dir, testQuery); err == nil {
		t.Fatal("symlink directory accepted")
	}
}
func TestQueryBounds(t *testing.T) {
	for _, r := range []Request{{Method: "execute"}, {Method: "state", Query: "x"}, {Method: "result", Run: "x"}, {Method: "wait", Run: "x", RequestID: "y", WaitMillis: 15001}, {Method: "commands", Query: strings.Repeat("x", 257)}} {
		if Validate(r) == nil {
			t.Fatal("unbounded query accepted", r)
		}
	}
}
