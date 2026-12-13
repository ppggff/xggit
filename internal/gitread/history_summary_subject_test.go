package gitread

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

func TestSummarySubjectsStayExactAcrossRepeatedAndCollidingLengths(t *testing.T) {
	long := strings.Repeat("a", 66000)
	top := strings.Repeat("m", 127)
	fields := []string{"", "one", "one", "two", "one", "One", "A\xff", "A\xfe", "A\xff", "中文", " x ", "Ab", "cd", "", "中文",
		top, top + "!", top + "!", top, top + "?", top + "!", long, long, long + "!", long, "", "one"}
	var data bytes.Buffer
	var ids []string
	for i, title := range fields {
		id := fmt.Sprintf("%040x", i+1)
		ids = append(ids, id)
		fmt.Fprintf(&data, "%s\x00\x00A\x001\x00%s\x00", id, title)
	}
	for _, indexed := range []bool{false, true} {
		raw := bytes.Clone(data.Bytes())
		var index []string
		if indexed {
			index = ids
		}
		var titles []string
		err := scanSummaries(iotest.OneByteReader(bytes.NewReader(raw)), index, summarySlots{count: len(index)}, func(i int, c Commit) error {
			if !c.SummaryOnly || c.OID != ids[i] {
				t.Fatal("invalid record", i)
			}
			titles = append(titles, c.Message)
			return nil
		})
		clear(raw)
		if err != nil || !slices.Equal(titles, fields) {
			t.Fatal("title bytes changed", indexed, err)
		}
	}
}

func BenchmarkSummarySubjectStream(b *testing.B) {
	const count = 40000
	ids := make([]string, count)
	for i := range ids {
		ids[i] = fmt.Sprintf("%040x", i+1)
	}
	for _, kind := range []string{"unique", "interleaved", "adjacent", "long"} {
		var data strings.Builder
		for i, id := range ids {
			v := i
			suffix := ""
			switch kind {
			case "interleaved":
				v = i / 12
				suffix = strings.Repeat("y", i%4)
			case "adjacent":
				v = i / 3
			case "long":
				suffix = strings.Repeat("m", 155)
			}
			fmt.Fprintf(&data, "%s\x00\x00A\x001\x00adjust revision %08d%s\x00", id, v, suffix)
		}
		raw := data.String()
		b.Run(kind, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				n := 0
				err := scanSummaries(strings.NewReader(raw), ids, summarySlots{count: count}, func(i int, c Commit) error {
					if i != n || !c.SummaryOnly || c.Message == "" {
						b.Fatal("invalid summary", i)
					}
					n++
					return nil
				})
				if err != nil || n != count {
					b.Fatal(err, n)
				}
			}
		})
	}
}
