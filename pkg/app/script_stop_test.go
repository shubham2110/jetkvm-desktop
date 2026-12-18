package app

import (
	"github.com/lkarlslund/jetkvm-desktop/pkg/hotkeys"
	"github.com/lkarlslund/jetkvm-desktop/pkg/input"
	"testing"
)

func TestScriptStopShortcuts(t *testing.T) {
	a := &App{}
	for _, b := range []hotkeys.Binding{{Trigger: "Ctrl+F9", Script: "first.js"}, {Trigger: "F10", Script: "second.js"}} {
		compiled, err := b.Compile()
		if err != nil {
			t.Fatal(err)
		}
		a.bindings = append(a.bindings, compiled)
	}
	a.scripts.runningPath = "first.js"
	for _, tc := range []struct {
		keys []input.Key
		stop bool
	}{
		{[]input.Key{input.KeyControlRight, input.KeyF9}, true},
		{[]input.Key{input.KeyF10}, false},
		{[]input.Key{input.KeyShiftRight, input.KeyControlRight, input.KeyF12}, true},
		{[]input.Key{input.KeyF12}, false},
		{[]input.Key{input.KeyShiftRight, input.KeyControlRight, input.KeyAltLeft, input.KeyF12}, false},
	} {
		if a.matchesScriptStop(tc.keys) != tc.stop {
			t.Fatalf("incorrect stop decision for %v", tc.keys)
		}
	}
	a.scripts.runningPath = ""
	if a.matchesScriptStop([]input.Key{input.KeyControlLeft, input.KeyF9}) {
		t.Fatal("unsaved program matched a saved program")
	}
}
func TestLightDefaultAndExplicitTheme(t *testing.T) {
	if defaultPreferences().Theme != themeLight {
		t.Fatal("new profiles must default to light")
	}
	for _, choice := range []Theme{themeUnknown, themeSystem, themeDark, themeLight} {
		p := Preferences{Theme: choice}
		p.normalize()
		want := choice
		if choice == themeUnknown {
			want = themeLight
		}
		if p.Theme != want {
			t.Fatalf("%s normalized to %s", choice, p.Theme)
		}
	}
}
