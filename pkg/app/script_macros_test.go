package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lkarlslund/jetkvm-desktop/pkg/input"
	"github.com/lkarlslund/jetkvm-desktop/pkg/session"
)

func TestLaunchPinnedAndBoundScript(t *testing.T) {
	srv, ctx, cancel := startAppEmulator(t)
	defer cancel()
	a, err := New(Config{BaseURL: srv.BaseURL(), Password: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	a.Start(ctx)
	defer a.ctrl.Stop()
	waitForAppPhase(t, a, session.PhaseConnected, 5*time.Second)
	originalPrefs := a.prefs
	t.Cleanup(func() {
		if err := savePreferences(originalPrefs); err != nil {
			t.Error(err)
		}
	})
	path := filepath.Join(t.TempDir(), "demo.js")
	write := func(source string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	wait := func(want string) {
		t.Helper()
		deadline := time.Now().Add(time.Second)
		for a.scripts.cancel != nil && time.Now().Before(deadline) {
			a.scripts.poll()
			time.Sleep(time.Millisecond)
		}
		a.scripts.poll()
		if a.scripts.lastLog != want || a.scripts.status != "Finished" {
			t.Fatalf("run: %q (%s)", a.scripts.lastLog, a.scripts.status)
		}
	}
	a.scripts.source = "unsaved draft"
	a.scripts.dirty = true
	write(`log("pinned")`)
	for range 2 {
		if err := a.setScriptPin(path, true); err != nil {
			t.Fatal(err)
		}
	}
	a.bindScript(path)
	a.bindingEditor.draft.Trigger = "Ctrl+F9"
	if err := a.applyBindingEdit(false); err != nil {
		t.Fatal(err)
	}
	saved := loadPreferences()
	if len(saved.QuickScripts) != 1 || saved.QuickScripts[0] != path {
		t.Fatal(saved.QuickScripts)
	}
	actions := a.quickMacroActions(macrosState{Loading: true})
	if len(actions) != 1 {
		t.Fatal("local script missing during device macro load")
	}
	if err := actions[0].run(); err != nil {
		t.Fatal(err)
	}
	wait("pinned")
	if err := a.setScriptPin(path, false); err != nil {
		t.Fatal(err)
	}
	if len(a.quickMacroActions(macrosState{})) != 0 {
		t.Fatal("script remained pinned")
	}
	write(`log("updated")`)
	saved = loadPreferences()
	binding, err := saved.KeyBindings[len(saved.KeyBindings)-1].Compile()
	if err != nil || !binding.Matches([]input.Key{input.KeyControlLeft, input.KeyF9}) {
		t.Fatalf("shortcut: %v", err)
	}
	if err := a.executeBinding(binding); err != nil {
		t.Fatal(err)
	}
	wait("updated")
	if !a.scripts.dirty || a.scripts.source != "unsaved draft" {
		t.Fatal("launch replaced editor contents")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := a.executeBinding(binding); err == nil || a.scripts.cancel != nil {
		t.Fatal("missing file started a script")
	}
}
