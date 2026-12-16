package session

import (
	"strings"
	"testing"
	"time"
)

func TestQuickMacroFromDevice(t *testing.T) {
	srv, ctx, cancel := startEmulator(t)
	defer cancel()
	c := New(Config{BaseURL: srv.BaseURL(), Password: "secret", RPCTimeout: 2 * time.Second})
	c.Start(ctx)
	defer c.Stop()
	waitForPhase(t, c, PhaseConnected, 5*time.Second)
	macro := KeyboardMacro{ID: "test", Name: "Security screen", Steps: []KeyboardMacroStep{
		{Keys: []string{"Delete"}, Modifiers: []string{"ControlLeft", "AltLeft"}, Delay: 350},
		{Keys: []string{"KeyR"}, Modifiers: []string{"MetaRight"}},
	}}
	if err := c.SetKeyboardMacros([]KeyboardMacro{macro}); err != nil {
		t.Fatal(err)
	}
	library, err := c.GetKeyboardMacros(ctx)
	if err != nil || len(library) != 1 {
		t.Fatalf("library = %v, error = %v", library, err)
	}
	steps, err := library[0].MacroSteps()
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 4 || steps[0].Modifier != 5 || steps[0].Keys[0] != 76 || steps[0].Delay != 20 || steps[1].Delay != 350 || steps[1].Modifier != 0 || steps[1].Keys[0] != 0 || steps[2].Modifier != 128 || steps[2].Keys[0] != 21 || steps[3].Delay != 100 {
		t.Fatalf("steps = %+v", steps)
	}
	if err := c.ExecuteShortcut(steps); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, event := range srv.Inputs() {
			if strings.Contains(event.Type, "KeyboardMacroReport") {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("emulator did not receive macro")
}

func TestQuickMacroRejectsInvalidStep(t *testing.T) {
	for _, step := range []KeyboardMacroStep{{Keys: []string{"NoSuchKey"}}, {Modifiers: []string{"KeyA"}}, {Keys: []string{"Enter"}, Delay: 65536}} {
		if _, err := (KeyboardMacro{Steps: []KeyboardMacroStep{step}}).MacroSteps(); err == nil {
			t.Errorf("accepted %+v", step)
		}
	}
}
