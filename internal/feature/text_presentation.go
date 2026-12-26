package feature

import (
	"crypto/sha256"
	"fmt"
)

// TextPresentation describes the text without disclosing it to a receipt.
func TextPresentation(kind, field, value string) PresentationSummary {
	return PresentationSummary{Kind: kind, Field: field, Bytes: len(value), TextKey: fmt.Sprintf("%x", sha256.Sum256([]byte(value)))}
}
