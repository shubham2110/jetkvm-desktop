package session

import (
	"fmt"

	"github.com/lkarlslund/jetkvm-desktop/pkg/input"
	"github.com/lkarlslund/jetkvm-desktop/pkg/protocol/hidrpc"
)

// MacroSteps uses the device macro library's keyboard tokens and inter-step
// delays. A release between successive presses makes repeated keys distinct.
func (m KeyboardMacro) MacroSteps() ([]hidrpc.KeyboardMacroStep, error) {
	steps := make([]hidrpc.KeyboardMacroStep, 0, 2*len(m.Steps))
	for i, src := range m.Steps {
		var press hidrpc.KeyboardMacroStep
		press.Delay = 20
		if len(src.Keys) > len(press.Keys) || src.Delay < 0 || src.Delay > 65535 {
			return nil, fmt.Errorf("step %d exceeds the keyboard report limits", i+1)
		}
		n := 0
		for _, token := range src.Keys {
			code, ok := input.MacroKeyCode(token)
			if !ok {
				return nil, fmt.Errorf("step %d: unknown key %q", i+1, token)
			}
			if code >= 224 && code <= 231 {
				press.Modifier |= 1 << (code - 224)
			} else {
				press.Keys[n] = code
				n++
			}
		}
		for _, token := range src.Modifiers {
			code, ok := input.MacroKeyCode(token)
			if !ok || code < 224 || code > 231 {
				return nil, fmt.Errorf("step %d: unknown modifier %q", i+1, token)
			}
			press.Modifier |= 1 << (code - 224)
		}
		if n == 0 && press.Modifier == 0 {
			continue
		}
		delay := src.Delay
		if delay == 0 {
			delay = 100
		}
		steps = append(steps, press, hidrpc.KeyboardMacroStep{Delay: uint16(delay)})
	}
	if len(steps) == 0 {
		return nil, fmt.Errorf("macro contains no keys")
	}
	return steps, nil
}
