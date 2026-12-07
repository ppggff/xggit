package collaboration

import (
	"encoding/base64"
	"encoding/json"
)

// AnchorEditor identifies a draft independently of the patch and the verified
// state of the scope at publication.
func AnchorEditor(a Anchor) string {
	a.Patch = ""
	a.ScopeOnly = false
	b, _ := json.Marshal(a)
	return "anchor:" + base64.RawURLEncoding.EncodeToString(b)
}
