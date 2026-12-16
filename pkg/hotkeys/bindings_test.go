package hotkeys

import (
	"github.com/lkarlslund/jetkvm-desktop/pkg/input"
	"github.com/lkarlslund/jetkvm-desktop/pkg/protocol/hidrpc"
	"testing"
)

func TestRemoteDeleteBinding(t *testing.T) {
	b, err := (Binding{" Ctrl+t ", "Ctrl+Alt+Delete"}).Compile()
	if err != nil {
		t.Fatal(err)
	}
	if !b.Matches([]input.Key{input.KeyT, input.KeyControlRight}) || b.Matches([]input.Key{input.KeyT}) || b.Matches([]input.Key{input.KeyControlRight, input.KeyShiftLeft, input.KeyT}) {
		t.Fatal("trigger should match exactly, with either Ctrl key")
	}
	if len(b.Steps) != 2 || b.Steps[0].Modifier != 5 || b.Steps[0].Keys[0] != 76 || b.Steps[1] != (hidrpc.KeyboardMacroStep{}) {
		t.Fatalf("incorrect HID sequence: %+v", b.Steps)
	}
}

func TestInvalidBinding(t *testing.T) {
	for _, b := range []Binding{{"Ctrl+", "A"}, {"Ctrl+Ctrl", "A"}, {"F1", "Unknown"}, {"", "T"}} {
		if _, err := b.Compile(); err == nil {
			t.Errorf("accepted %+v", b)
		}
	}
}
