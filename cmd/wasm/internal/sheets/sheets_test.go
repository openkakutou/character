package sheets

import (
	"bytes"
	"testing"
)

func TestStore_AHandleGivesItsSheetUntilItIsClosed(t *testing.T) {
	var store Store
	first, second := store.Open([]byte("one")), store.Open([]byte("two"))
	if first == second || first < 1 {
		t.Fatalf("handles %d and %d, want two different ones from 1", first, second)
	}
	data, err := store.Get(first)
	if err != nil || !bytes.Equal(data, []byte("one")) {
		t.Errorf("Get(%d) = %q, %v", first, data, err)
	}
	if !store.Close(first) || store.Close(first) {
		t.Error("Close must say true for an open sheet and false for a closed one")
	}
	if _, err := store.Get(first); err == nil {
		t.Error("a closed sheet was given")
	}
	if data, err := store.Get(second); err != nil || string(data) != "two" {
		t.Errorf("the other sheet: %q, %v", data, err)
	}
	if third := store.Open(nil); third == first {
		t.Error("the handle of a closed sheet was given again")
	}
}
