package gitread

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"xggit/internal/diagnostic"
)

func detailedConfig(t *testing.T) {
	t.Helper()
	before := diagnostic.Default.Config()
	cfg := diagnostic.Defaults()
	cfg.Level = "debug"
	cfg.CaptureGit = true
	cfg.OutputKiB = 8
	diagnostic.Default.Configure(cfg)
	clearDiagnosticFixture(t)
	t.Cleanup(func() { diagnostic.Default.Configure(before); clearDiagnosticFixture(t) })
}
func TestActualCommandAndExactBoundedStreams(t *testing.T) {
	d, g := fixture(t)
	payload := append([]byte{0, 255, 1}, bytes.Repeat([]byte("payload\n"), 2048)...)
	write(t, d, "private file.bin", string(payload))
	g("add", ".")
	g("commit", "-m", "test")
	detailedConfig(t)
	out, err := run(context.Background(), d, MaxOutput, "show", "HEAD:private file.bin")
	if err != nil || !bytes.Equal(out, payload) {
		t.Fatal("logging changed output", err)
	}
	entries := Diagnostics()
	e := entries[len(entries)-1]
	v := e.Detail
	if v == nil || v.Executable == "" || !strings.Contains(strings.Join(v.Args, " "), d) || !strings.Contains(strings.Join(v.Args, " "), "--no-lazy-fetch") || !bytes.Equal(v.Stdout, payload[:8<<10]) || !v.OutputTruncated || v.OutputBytes != int64(len(payload)) || v.Incomplete || e.ExitCode != 0 {
		t.Fatal(e)
	}
	_, err = run(context.Background(), d, 4096, "rev-parse", "--verify", "missing-ref")
	if err == nil {
		t.Fatal("missing ref succeeded")
	}
	entries = Diagnostics()
	e = entries[len(entries)-1]
	if e.Detail == nil || len(e.Detail.Stderr) == 0 || e.ExitCode != 128 {
		t.Fatal(e)
	}
}
func TestStreamInputCaptureAndParserFailureIsIncomplete(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "file", "text\n")
	g("add", ".")
	g("commit", "-m", "message")
	detailedConfig(t)
	var body bytes.Buffer
	err := streamHistoryCommand(context.Background(), d, []string{"cat-file", "--batch-check"}, strings.NewReader("HEAD\n"), func(r io.Reader) error { _, e := io.Copy(&body, r); return e })
	if err != nil {
		t.Fatal(err)
	}
	entries := Diagnostics()
	v := entries[len(entries)-1].Detail
	if v == nil || string(v.Stdin) != "HEAD\n" || !bytes.Equal(v.Stdout, body.Bytes()) || v.Incomplete {
		t.Fatal(v)
	}
	sentinel := errors.New("parser rejected record")
	err = streamHistoryCommand(context.Background(), d, []string{"log", "--all"}, nil, func(r io.Reader) error { var b [1]byte; _, _ = r.Read(b[:]); return sentinel })
	if !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	entries = Diagnostics()
	v = entries[len(entries)-1].Detail
	if v == nil || !v.Incomplete {
		t.Fatal("premature output labeled complete", v)
	}
}
func TestDetailedCaptureRequiresBothExplicitOptInAndDebug(t *testing.T) {
	d, _ := fixture(t)
	before := diagnostic.Default.Config()
	defer diagnostic.Default.Configure(before)
	for _, cfg := range []diagnostic.Config{diagnostic.Defaults(), {Level: "debug", Save: false, FileMiB: 1, Files: 3, Days: 7, OutputKiB: 64}, {Level: "info", CaptureGit: true, Save: false, FileMiB: 1, Files: 3, Days: 7, OutputKiB: 64}} {
		diagnostic.Default.Configure(cfg)
		clearDiagnosticFixture(t)
		_, _ = run(context.Background(), d, 4096, "rev-parse", "--git-dir")
		for _, e := range Diagnostics() {
			if e.Detail != nil {
				t.Fatal("raw command captured without opt-in and Debug")
			}
		}
	}
	clearDiagnosticFixture(t)
}
