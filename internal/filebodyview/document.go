// Package filebodyview carries detached document and rendering values. Parsed
// Git changes are retained as data; native editor states never cross this API.
package filebodyview

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"github.com/egoist/mygo/ui/editor"
	"slices"
)

// Document is immutable after construction. Every getter that contains a
// container returns its own copy. Source text and language paths are strings.
type Document struct {
	sourceDigest, diffDigest                             string
	source, sourcePath, oldLanguagePath, newLanguagePath string
	patch                                                editor.FilePatch
	headers                                              []editor.PatchHunk
	eof                                                  []EOFMarker
	hasPatch, fullPatch                                  bool
}
type DocumentValues struct {
	Source, SourcePath, OldLanguagePath, NewLanguagePath string
	HasPatch, FullPatch                                  bool
}

func cloneHunks(hunks []editor.PatchHunk) []editor.PatchHunk {
	hunks = slices.Clone(hunks)
	for i := range hunks {
		hunks[i].Lines = slices.Clone(hunks[i].Lines)
	}
	return hunks
}
func clonePatch(patch editor.FilePatch) editor.FilePatch {
	patch.Hunks = cloneHunks(patch.Hunks)
	return patch
}
func NewDocument(values DocumentValues, patch editor.FilePatch, headers []editor.PatchHunk) Document {
	return Document{source: values.Source, sourcePath: values.SourcePath, oldLanguagePath: values.OldLanguagePath, newLanguagePath: values.NewLanguagePath, patch: clonePatch(patch), headers: cloneHunks(headers), eof: Markers(patch), hasPatch: values.HasPatch, fullPatch: values.FullPatch}
}
func (d Document) Values() DocumentValues {
	return DocumentValues{Source: d.source, SourcePath: d.sourcePath, OldLanguagePath: d.oldLanguagePath, NewLanguagePath: d.newLanguagePath, HasPatch: d.hasPatch, FullPatch: d.fullPatch}
}
func (d Document) Patch() (editor.FilePatch, bool) { return clonePatch(d.patch), d.hasPatch }
func (d Document) Headers() []editor.PatchHunk     { return cloneHunks(d.headers) }

// EOFMarkers returns only the display coordinates derived at publication.
// A state query or a remount need not copy and scan all patch lines.
func (d Document) EOFMarkers() []EOFMarker { return slices.Clone(d.eof) }

// WithMutableReading records the content already fetched for a mutable source
// or patch. The immutable document retains only the digests, shared by all frames.
func (d Document) WithMutableReading(source bool, patch, headers []byte) Document {
	if source {
		sum := sha256.Sum256([]byte(d.source))
		d.sourceDigest = hex.EncodeToString(sum[:])
	}
	if d.hasPatch && len(patch) > 0 {
		hash := sha256.New()
		var length [8]byte
		binary.BigEndian.PutUint64(length[:], uint64(len(patch)))
		hash.Write(length[:])
		hash.Write(patch)
		hash.Write(headers)
		d.diffDigest = hex.EncodeToString(hash.Sum(nil))
	}
	return d
}
func (d Document) ReadingDigests() (source, diff string) { return d.sourceDigest, d.diffDigest }
