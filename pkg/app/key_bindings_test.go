package app

import (
	"image"
	"testing"

	"github.com/lkarlslund/jetkvm-desktop/pkg/hotkeys"
	"github.com/lkarlslund/jetkvm-desktop/pkg/input"
)

func TestBindingEditorSavesAndApplies(t *testing.T) {
	root := t.TempDir()
	t.Setenv("APPDATA", root)
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("HOME", root)
	a := App{prefs: defaultPreferences()}
	a.editBinding(0)
	a.bindingEditor.draft.Trigger = "F8"
	if err := a.applyBindingEdit(false); err != nil {
		t.Fatal(err)
	}
	if !a.bindings[0].Matches([]input.Key{input.KeyF8}) || loadPreferences().KeyBindings[0].Trigger != "F8" {
		t.Fatal("edited binding did not take effect and persist")
	}
	a.editBinding(-1)
	a.bindingEditor.draft = hotkeys.Binding{Trigger: "f8", Send: "Win+E"}
	if err := a.applyBindingEdit(false); err == nil {
		t.Fatal("accepted duplicate")
	}
	a.bindingEditor.draft.Trigger = "ctrl+alt+enter"
	if err := a.applyBindingEdit(false); err == nil {
		t.Fatal("accepted fullscreen shortcut")
	}
	a.bindingEditor.draft.Trigger = "F9"
	if err := a.applyBindingEdit(false); err != nil {
		t.Fatal(err)
	}
	for i := 1; i >= 0; i-- {
		a.editBinding(i)
		if err := a.applyBindingEdit(true); err != nil {
			t.Fatal(err)
		}
	}
	if len(a.bindings) != 0 || len(loadPreferences().KeyBindings) != 0 {
		t.Fatal("removed binding still active")
	}
}

func TestVideoBoundsAtDisplayScale(t *testing.T) {
	frame := image.Rect(0, 0, 1920, 1080)
	for _, tc := range []struct {
		width, height int
		native        bool
		want          rect
	}{
		{1600, 900, false, rect{0, 0, 1600, 900}},
		{1600, 900, true, rect{160, 90, 1280, 720}},
		{960, 720, true, rect{0, 90, 960, 540}},
	} {
		if got := videoBounds(image.Rect(0, 0, tc.width, tc.height), frame, 1.5, tc.native); got != tc.want {
			t.Errorf("got %+v, want %+v", got, tc.want)
		}
	}
}
