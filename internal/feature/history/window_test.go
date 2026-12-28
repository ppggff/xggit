package history

import (
	"testing"
)

func TestCanceledDetailClearsSelectionAndRowTogether(t *testing.T) {
	s := (State{}).WithRow(2).AddingAll([]string{"a", "b"})
	if cleared := s.AfterDetailCancellation(); cleared.Row() != -1 || cleared.Selected().Len() != 0 || s.Row() != 2 || s.Selected().Len() != 2 {
		t.Fatal("old or new history selection changed unexpectedly")
	}
}
