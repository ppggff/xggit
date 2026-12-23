package app

import "testing"

func TestContentSlotShowsOnlyFinishedReads(t *testing.T) {
	var slot contentSlot[string, int]
	slot.park("saved")
	if next, waiting := slot.waiting(); !waiting || next != "saved" || slot.shown || slot.phase != slotParked {
		t.Fatal("parked target lost", slot)
	}
	slot.begin("saved", 1)
	slot.drop(1)
	if next, waiting := slot.waiting(); !waiting || next != "saved" || slot.phase != slotStopped || slot.reading(1) {
		t.Fatal("an empty slot must keep its target without restarting", slot)
	}
	slot.begin("saved", 2)
	slot.show("saved", 7)
	if _, waiting := slot.waiting(); waiting || !slot.shown || slot.state != "saved" || slot.content != 7 {
		t.Fatal("finished read not shown", slot)
	}
	slot.begin("next", 3)
	if slot.state != "saved" || slot.content != 7 || !slot.shown {
		t.Fatal("a read changed what is shown", slot)
	}
	slot.begin("later", 4)
	slot.drop(3)
	if next, _ := slot.waiting(); next != "later" || !slot.reading(4) || slot.reading(3) {
		t.Fatal("a superseded read ended the current one", slot)
	}
	slot.drop(4)
	if _, waiting := slot.waiting(); waiting || slot.state != "saved" || slot.content != 7 || !slot.shown {
		t.Fatal("a failed read changed what is shown", slot)
	}
	slot.park("other")
	if slot.shown || slot.content != 0 || slot.state != "other" {
		t.Fatal("parking kept content of another state", slot)
	}
}
