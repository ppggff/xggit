package workspace

import (
	"xggit/internal/workspacecodec"
)

// Detached value operations always allocate their own destination. The
// live owner and installation hooks are deliberately never involved.
func (t Table[L, S, W]) Encoded(v S) (out W)  { t.Encode(&v, &out); return out }
func (t Table[L, S, W]) Decoded(v W) (out S)  { t.Decode(&v, &out); return out }
func (t Table[L, S, W]) Detached(v S) S       { return t.Decoded(t.Encoded(v)) }
func (t Table[L, S, W]) EncodeRows(v []S) []W { return workspacecodec.Records(v, t.Encode) }
func (t Table[L, S, W]) DecodeRows(v []W) []S { return workspacecodec.Records(v, t.Decode) }
func (t Table[L, S, W]) DecodeSources(v map[string]W) map[string]S {
	return workspacecodec.Map(v, t.Decoded)
}
func (t Table[L, S, W]) EncodeOptional(v *S) *W { return workspacecodec.Optional(v, t.Encode) }
func (t Table[L, S, W]) DecodeOptional(v *W) *S { return workspacecodec.Optional(v, t.Decode) }
