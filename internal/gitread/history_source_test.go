package gitread

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

// These three reads are independent, but their results must all belong to
// the initiating task and no worker may outlive an early error or cancellation.
func TestHistorySourceProbesJoinOnFailureAndCancellation(t *testing.T) {
	for _, fail := range []string{"", "rev-parse", "for-each-ref", "config", "cancel"} {
		t.Run("fail_"+fail, func(t *testing.T) {
			repo := &Repo{Common: t.TempDir(), Path: "fixture"}
			b := NewBinding(Executor{})
			ctx, cancel := context.WithCancel(WithBinding(t.Context(), b))
			defer cancel()
			started := make(chan string, 4)
			ended := make(chan string, 4)
			ready := make(chan struct{})
			const head = "false\n/path\nhead\nrefs/heads/main\n"
			const config = "user.name\nExample\x00"
			const refs = "refs/heads/main\x00head\x00\n"
			capture := func(ctx context.Context, q gitQuery) gitResult {
				if BindingFromContext(ctx) != b || q.Dir != repo.Path {
					return gitResult{Err: errors.New("wrong binding")}
				}
				started <- q.Operation
				defer func() { ended <- q.Operation }()
				select {
				case <-ready:
				case <-ctx.Done():
					return gitResult{Err: ctx.Err()}
				}
				if fail == q.Operation {
					return gitResult{Err: errors.New("failed probe")}
				}
				return gitResult{Output: []byte(map[string]string{"rev-parse": head, "config": config, "for-each-ref": refs}[q.Operation])}
			}
			b.runner = fakeGitRunner{run: capture, stream: func(ctx context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
				result := capture(ctx, q)
				if result.Err == nil {
					result.Err = parse(bytes.NewReader(result.Output))
				}
				return result
			}}
			result := make(chan string, 1)
			go func() { result <- repo.MessageHistoryStamp(ctx) }()
			deadline := time.After(3 * time.Second)
			var ops []string
			for range 3 {
				select {
				case op := <-started:
					ops = append(ops, op)
				case <-deadline:
					t.Fatal("probes did not overlap", ops)
				}
			}
			slices.Sort(ops)
			if strings.Join(ops, ",") != "config,for-each-ref,rev-parse" {
				t.Fatal(ops)
			}
			if fail == "cancel" {
				cancel()
			} else {
				close(ready)
			}
			var got string
			select {
			case got = <-result:
			case <-deadline:
				t.Fatal("read did not finish")
			}
			if len(ended) != 3 {
				t.Fatal("left active probe", len(ended))
			}
			want := ""
			if fail == "" {
				want = fmt.Sprintf("%x:%x", sha256.Sum256([]byte(head+"\x00"+refs)), sha256.Sum256([]byte(config)))
			}
			if got != want {
				t.Fatal("changed source stamp", got, want)
			}
		})
	}
}

// Supply arbitrarily large synthetic output without materializing the test
// corpus. Inspect exact terminators with a separate one-byte reader.
type emptyReferenceBytes struct{}

func (emptyReferenceBytes) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func TestReferenceHashRejectsIncompleteStreams(t *testing.T) {
	repo := &Repo{Common: t.TempDir(), Path: "fixture"}
	b := NewBinding(Executor{})
	ctx := WithBinding(t.Context(), b)
	var out io.Reader
	b.runner = fakeGitRunner{
		run: func(context.Context, gitQuery) gitResult {
			return gitResult{Err: errors.New("unexpected next command")}
		},
		stream: func(got context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
			if BindingFromContext(got) != b || q.Operation != "for-each-ref" || q.Dir != repo.Path {
				t.Fatal("wrong reference source")
			}
			return gitResult{Err: parse(out)}
		},
	}
	stream := "refs/heads/主线\x00abc\x00\nrefs/tags/v1\x00def\x00\n"
	out = iotest.OneByteReader(strings.NewReader(stream))
	h := sha256.New()
	want := sha256.Sum256([]byte("prefix\x00" + stream))
	if err := repo.hashReferences(ctx, h, func() { h.Write([]byte("prefix\x00")) }); err != nil || !bytes.Equal(h.Sum(nil), want[:]) {
		t.Fatal("changed reference bytes", err)
	}
	out = io.LimitReader(emptyReferenceBytes{}, MaxOutput)
	if err := repo.hashReferences(ctx, io.Discard, nil); err != nil {
		t.Fatal("rejected exact limit", err)
	}
	out = io.LimitReader(emptyReferenceBytes{}, MaxOutput+1)
	if data, err := repo.Observe(ctx, false, ""); !errors.Is(err, ErrLimit) || data != (RepositoryObservation{}) {
		t.Fatal("published oversize list", data, err)
	}
	out = io.MultiReader(strings.NewReader(stream), iotest.ErrReader(io.ErrUnexpectedEOF))
	if data, err := repo.Observe(ctx, false, ""); !errors.Is(err, io.ErrUnexpectedEOF) || data != (RepositoryObservation{}) {
		t.Fatal("published interrupted list", data, err)
	}
}

// A message query can be keyed by arbitrary configuration. Full-text
// filtering is only equivalent to Git with ordinary encoding and notes.
func TestHistorySourceFullTextEligibility(t *testing.T) {
	dir, git := fixture(t)
	git("commit", "--allow-empty", "-qm", "base")
	ctx := t.Context()
	repo, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	initial := repo.MessageHistoryStamp(ctx)
	refs := repo.BranchHistoryStamp(ctx)
	if refs == "" || initial == "" || initial != repo.LoadedHistoryStamp(ctx) || !strings.HasPrefix(initial, refs+":") {
		t.Fatal("bad base stamp")
	}
	for _, key := range []string{"i18n.logOutputEncoding", "notes.displayRef", "log.showNotes"} {
		git("config", key, "true")
		msg := repo.MessageHistoryStamp(ctx)
		if msg == "" || msg == initial || repo.LoadedHistoryStamp(ctx) != "" || repo.BranchHistoryStamp(ctx) != refs {
			t.Fatal("ignored config", key)
		}
		git("config", "--unset", key)
	}
	if repo.LoadedHistoryStamp(ctx) != initial {
		t.Fatal("did not restore original eligibility")
	}
	for _, key := range []string{"GIT_NOTES_REF", "GIT_NOTES_DISPLAY_REF", "GIT_REPLACE_REF_BASE"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, "refs/non-default/")
			if repo.LoadedHistoryStamp(ctx) != "" {
				t.Fatal("accepted environment override")
			}
		})
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if repo.MessageHistoryStamp(canceled) != "" || repo.LoadedHistoryStamp(canceled) != "" {
		t.Fatal("accepted cancellation")
	}
}
