package gitread

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
)

type countedHistoryInput struct {
	io.Reader
	calls, maxRead int
}

func (p *countedHistoryInput) Read(b []byte) (int, error) {
	p.calls++
	if p.maxRead > 0 {
		b = b[:min(len(b), p.maxRead)]
	}
	return p.Reader.Read(b)
}

func BenchmarkHistoryIDStream(b *testing.B) {
	for _, tc := range []struct{ count, maxRead int }{{4, 0}, {200, 0}, {78_228, 0}, {78_228, 41}} {
		n := tc.count
		var raw strings.Builder
		for i := range n {
			fmt.Fprintf(&raw, "%040x\x00", i+1)
		}
		data := raw.String()
		name := fmt.Sprintf("n=%d", n)
		if tc.maxRead != 0 {
			name += "/one-record-per-read"
		}
		b.Run(name, func(b *testing.B) {
			var reads int
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))
			for b.Loop() {
				r := &countedHistoryInput{Reader: strings.NewReader(data), maxRead: tc.maxRead}
				ids, e := parseHistoryIDs(r)
				if e != nil || len(ids) != n || ids[0] != data[:40] || ids[n-1] != data[len(data)-41:len(data)-1] {
					b.Fatal(n, e)
				}
				reads += r.calls
			}
			b.ReportMetric(float64(reads)/float64(b.N), "reads/op")
		})
	}
}

func TestHistoryIDStreamBoundaries(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("f", 64)
	var plain strings.Builder
	var want []string
	for i := range 1_531 {
		id := fmt.Sprintf("%040x", i)
		if i%7 == 0 {
			id = fmt.Sprintf("%064x", i)
		}
		want = append(want, id)
		fmt.Fprintf(&plain, "\n %s\t\x00", id)
	}
	data := []byte(plain.String())
	for _, r := range []io.Reader{bytes.NewReader(data), iotest.OneByteReader(bytes.NewReader(data)), iotest.HalfReader(bytes.NewReader(data)), iotest.DataErrReader(bytes.NewReader(data))} {
		ids, e := parseHistoryIDs(r)
		if e != nil || !reflect.DeepEqual(want, ids) {
			t.Fatal(len(ids), e)
		}
	}
	ids, e := parseHistoryIDs(bytes.NewReader(data))
	clear(data)
	if e != nil || !reflect.DeepEqual(want, ids) {
		t.Fatal("source changed retained IDs")
	}
	for _, n := range []int{0, 1, 255 - len(a), 256 - len(a), 300, 32768} {
		raw := b + "\x00" + strings.Repeat(" ", n) + a + "\x00"
		ids, e := parseHistoryIDs(strings.NewReader(raw))
		if n+len(a) >= 256 {
			if !errors.Is(e, bufio.ErrTooLong) || !reflect.DeepEqual(ids, []string{b}) {
				t.Fatal("overlong record", n, e)
			}
		} else if e != nil || !reflect.DeepEqual(ids, []string{b, a}) {
			t.Fatal("valid field rejected", n, e)
		}
	}
	if got, e := parseHistoryIDs(strings.NewReader(a + "\x00" + b)); !errors.Is(e, io.ErrUnexpectedEOF) || !reflect.DeepEqual(got, []string{a}) {
		t.Fatal("truncated record", got, e)
	}
	for _, id := range []string{"", strings.Repeat("A", 40), a + "f", strings.Repeat("z", 64)} {
		if got, e := parseHistoryIDs(strings.NewReader(a + "\x00" + id + "\x00")); e == nil || got != nil {
			t.Fatal("invalid ID accepted", id)
		}
	}
	if got, e := parseHistoryIDs(strings.NewReader("")); got != nil || e != nil {
		t.Fatal("empty stream", got, e)
	}
}

func TestValidOIDOnlyAcceptsLowercaseHexBytes(t *testing.T) {
	for _, size := range []int{40, 64} {
		raw := bytes.Repeat([]byte("0"), size)
		for _, i := range []int{0, size / 2, size - 1} {
			for x := range 256 {
				raw[i] = byte(x)
				want := strings.IndexByte("0123456789abcdef", byte(x)) >= 0
				if validOID(string(raw)) != want || validOID(raw) != want {
					t.Fatalf("width %d byte %d at %d", size, x, i)
				}
			}
			raw[i] = '0'
		}
	}
}

func TestHistoryIDStreamPreservesPartialReadErrors(t *testing.T) {
	id := strings.Repeat("b", 40)
	failure := errors.New("pipe read error")
	for _, suffix := range []string{"", id[:15]} {
		r := io.MultiReader(strings.NewReader(strings.Repeat(id+"\x00", 201)+suffix), iotest.ErrReader(failure))
		got, err := parseHistoryIDs(r)
		if !errors.Is(err, failure) || len(got) != 201 || got[len(got)-1] != id {
			t.Fatal("truncated input masked read error", len(got), err)
		}
	}
}
