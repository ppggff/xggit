package stdreader

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/editor"
)

// Model a complete file with evenly spaced changes and compact Git headers.
func patchFixture(rows, stride int) (editor.FilePatch, []editor.PatchHunk) {
	full := editor.PatchHunk{OldStart: 1, OldLines: rows, NewStart: 1, NewLines: rows}
	var headers []editor.PatchHunk
	for i := range rows {
		if i%stride != stride/2 {
			full.Lines = append(full.Lines, " context line")
			continue
		}
		full.Lines = append(full.Lines, "-old line", "+new line")
		h := editor.PatchHunk{OldStart: i - 2, OldLines: 7, NewStart: i - 2, NewLines: 7, Section: fmt.Sprintf("function %d", i)}
		h.Lines = []string{" context line", " context line", " context line", "-old line", "+new line", " context line", " context line", " context line"}
		headers = append(headers, h)
	}
	return editor.FilePatch{Hunks: []editor.PatchHunk{full}}, headers
}

func TestFullPatchFastPathMatchesApply(t *testing.T) {
	random := rand.New(rand.NewSource(1647))
	count := 0
	text := []string{"", "normal", "作者", "with CR\r", "\x00", "\xff", " ", "-- comment"}
	for sample := range 1500 {
		var h editor.PatchHunk
		for range random.Intn(30) {
			prefix := " +-"[random.Intn(3)]
			h.Lines = append(h.Lines, string(prefix)+text[random.Intn(len(text))])
			if prefix != '+' {
				h.OldLines++
			}
			if prefix != '-' {
				h.NewLines++
			}
		}
		h.OldStart, h.NewStart = min(1, h.OldLines), min(1, h.NewLines)
		if sample%3 == 0 {
			h.Lines = append(h.Lines, "\\ No newline at end of file")
		}
		if sample%7 == 0 {
			h.OldStart++
		}
		if sample%11 == 0 {
			h.NewLines++
		}
		p := editor.FilePatch{Hunks: []editor.PatchHunk{h}, Binary: sample%13 == 0}
		want := h.OldStart <= 1 && h.NewStart <= 1 && matchesReconstructedPatch(p)
		if completeTextHunk(h) && !p.Binary {
			count++
			if !want {
				t.Fatalf("fast path accepted invalid sample %d", sample)
			}
		}
		var d DiffState
		if d.SetFullPatch(p) != want {
			t.Fatalf("sample %d disagrees with Apply, want %t", sample, want)
		}
	}
	if count < 600 {
		t.Fatalf("too few well-formed records took the fast path: %d", count)
	}
	for _, line := range []string{"", "?unexpected", " one\ntwo", "\\ No newline at end of file"} {
		h := editor.PatchHunk{OldStart: 1, OldLines: 1, NewStart: 1, NewLines: 1, Lines: []string{line}}
		if completeTextHunk(h) {
			t.Fatalf("unexpected fast path for %q", line)
		}
	}
}

func TestFullPatchProjectsEOFAndHeaderChanges(t *testing.T) {
	h := editor.PatchHunk{OldStart: 1, NewStart: 1, OldLines: 6, NewLines: 6, Lines: []string{
		" first", " second", " third", " fourth", " fifth",
		"-before", "\\ No newline at end of file", "+after", "\\ No newline at end of file",
	}}
	original := slices.Clone(h.Lines)
	var d DiffState
	if !d.SetFullPatch(editor.FilePatch{Hunks: []editor.PatchHunk{h}}) {
		t.Fatal("valid patch rejected")
	}
	d.DynamicHunks, d.ContextLines = true, 1
	for _, section := range []string{"first @@ section", "changed", ""} {
		matching := editor.PatchHunk{OldStart: 5, OldLines: 2, NewStart: 5, NewLines: 2, Section: section}
		duplicate := matching
		duplicate.Section = "must not replace the first match"
		headers := append([]editor.PatchHunk{matching, duplicate}, make([]editor.PatchHunk, 16)...)
		d.SetFullPatchHeaders(headers)
		d.project()
		meta, ok := d.ranges[header(matching)]
		if !ok || meta.section != section || d.visible.Old.String() != "fifth\nbefore" || d.visible.New.String() != "fifth\nafter" {
			t.Fatalf("wrong section or projected content for %q", section)
		}
		if !slices.Equal(d.lines[0], []int{4, 5}) || !slices.Equal(d.lines[1], []int{4, 5}) || !slices.Equal(original, h.Lines) {
			t.Fatal("projection changed source or visible line numbers")
		}
	}
}

func TestSectionIndexRequiresAllFourCoordinates(t *testing.T) {
	original := editor.PatchHunk{OldStart: 8, OldLines: 0, NewStart: 9, NewLines: 1, Section: "func name"}
	for _, n := range []int{1, 32} {
		headers := make([]editor.PatchHunk, n)
		headers[n-1] = original
		find := indexSections(headers, n)
		if find(original) != original.Section {
			t.Fatal("lost exact Git section")
		}
		for i := range 4 {
			other := original
			ptr := []*int{&other.OldStart, &other.OldLines, &other.NewStart, &other.NewLines}[i]
			(*ptr)++
			if find(other) != "" {
				t.Fatalf("section survived coordinate %d changing", i)
			}
		}
	}
}

func BenchmarkFullDiffPreparation(b *testing.B) {
	patch, headers := patchFixture(10_000, 40)
	b.ReportAllocs()
	for b.Loop() {
		d, err := PreparePatch(patch, true, headers, "old.go", "new.go")
		if err != nil || len(d.initial.Hunks()) != len(headers) {
			b.Fatal(err)
		}
	}
}

func BenchmarkManyDiffSections(b *testing.B) {
	patch, headers := patchFixture(40_000, 20)
	template, err := PreparePatch(patch, true, headers, "old.go", "new.go")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		d := template.Mount()
		d.ContextLines = 3
		d.DynamicHunks = true
		d.project()
		if len(d.ranges) != len(headers) {
			b.Fatal(len(d.ranges))
		}
	}
}

func TestProjectedDiffSectionsMatchExactRangeOnly(t *testing.T) {
	patch, headers := patchFixture(120, 40)
	d, err := PreparePatch(patch, true, headers, "before", "after")
	if err != nil {
		t.Fatal(err)
	}
	reader := d.Mount()
	reader.DynamicHunks = true
	for _, lines := range []int{3, 1, 10, 3} {
		reader.ContextLines = lines
		reader.project()
		if len(reader.ranges) != len(headers) {
			t.Fatalf("lost projected ranges at %d", lines)
		}
		for title := range reader.ranges {
			if strings.Contains(title, "function") != (lines == 3) {
				t.Fatalf("unexpected section at context %d: %q", lines, title)
			}
		}
	}
}
