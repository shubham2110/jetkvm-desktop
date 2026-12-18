package hotkeys

import (
	"fmt"
	"strings"

	"github.com/lkarlslund/jetkvm-desktop/pkg/input"
	"github.com/lkarlslund/jetkvm-desktop/pkg/protocol/hidrpc"
)

// Binding specifies a local chord and the chord to tap on the remote PC.
type Binding struct {
	Trigger string `json:"trigger"`
	Send    string `json:"send,omitempty"`
	Script  string `json:"script,omitempty"`
}

type CompiledBinding struct {
	trigger []input.Key
	Steps   []hidrpc.KeyboardMacroStep
	Script  string
}

func (b Binding) Compile() (CompiledBinding, error) {
	trigger, err := parseChord(b.Trigger)
	if err != nil {
		return CompiledBinding{}, err
	}
	if b.Script != "" {
		if b.Send != "" {
			return CompiledBinding{}, fmt.Errorf("choose one binding action")
		}
		return CompiledBinding{trigger: trigger, Script: b.Script}, nil
	}
	step, err := ChordStep(b.Send)
	if err != nil {
		return CompiledBinding{}, err
	}
	return CompiledBinding{trigger: trigger, Steps: []hidrpc.KeyboardMacroStep{step, {}}}, nil
}

func ChordStep(chord string) (hidrpc.KeyboardMacroStep, error) {
	target, err := parseChord(chord)
	if err != nil {
		return hidrpc.KeyboardMacroStep{}, err
	}
	return macroStep(target, 30)
}

// SameTrigger compares chords independently of spelling and modifier order.
func (b CompiledBinding) SameTrigger(other CompiledBinding) bool { return b.Matches(other.trigger) }

func parseChord(chord string) ([]input.Key, error) {
	var keys []input.Key
	for _, part := range strings.Split(chord, "+") {
		name := strings.ToLower(strings.TrimSpace(part))
		var key input.Key
		switch name {
		case "ctrl", "control":
			key = input.KeyControlLeft
		case "shift":
			key = input.KeyShiftLeft
		case "alt":
			key = input.KeyAltLeft
		case "win", "meta", "super":
			key = input.KeyMetaLeft
		default:
			for k := input.KeyA; k < input.KeyControlLeft; k++ {
				if strings.EqualFold(k.String(), name) {
					key = k
					break
				}
			}
		}
		if key == input.KeyUnknown || hasKey(keys, key) {
			return nil, fmt.Errorf("invalid or repeated key %q in %q", part, chord)
		}
		keys = append(keys, key)
	}
	return keys, nil
}

// Matches accepts either side of a modifier and requires an exact chord.
func (b CompiledBinding) Matches(keys []input.Key) bool {
	if len(keys) != len(b.trigger) {
		return false
	}
	for _, want := range b.trigger {
		if want >= input.KeyControlLeft {
			if !hasEither(keys, want, want+input.KeyControlRight-input.KeyControlLeft) {
				return false
			}
		} else if !hasKey(keys, want) {
			return false
		}
	}
	return true
}
