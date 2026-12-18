package app

import (
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/lkarlslund/jetkvm-desktop/pkg/input"
)

func (a *App) scriptStopPressed() bool {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		return true
	}
	pressed := inpututil.AppendJustPressedKeys(nil)
	if len(pressed) == 0 {
		return false
	}
	var keys []input.Key
	fresh := false
	for _, k := range inpututil.AppendPressedKeys(nil) {
		if mapped, ok := toInputKey(k); ok {
			keys = append(keys, mapped)
			fresh = fresh || slices.Contains(pressed, k)
		}
	}
	return fresh && a.matchesScriptStop(keys)
}

func (a *App) matchesScriptStop(keys []input.Key) bool {
	if len(keys) == 3 && slices.Contains(keys, input.KeyF12) &&
		(slices.Contains(keys, input.KeyControlLeft) || slices.Contains(keys, input.KeyControlRight)) &&
		(slices.Contains(keys, input.KeyShiftLeft) || slices.Contains(keys, input.KeyShiftRight)) {
		return true
	}
	for _, binding := range a.bindings {
		if sameScriptPath(a.scripts.runningPath, binding.Script) && binding.Matches(keys) {
			return true
		}
	}
	return false
}
