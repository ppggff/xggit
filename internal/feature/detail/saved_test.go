package detail

import (
	"testing"
)

func TestUnpublishedFileClearsOnlyTheSavedInformationPosition(t *testing.T) {
	v := SavedPosition{InfoX: 11, InfoY: 22}
	if v.WithoutFile() != (SavedPosition{}) || v.InfoX != 11 || v.InfoY != 22 {
		t.Fatal(v)
	}
}
