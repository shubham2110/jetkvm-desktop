// Package automation runs synchronous JavaScript programs against one HID connection.
package automation

import (
	"context"
	_ "embed"
	"fmt"
	"time"

	"github.com/dop251/goja"
	"github.com/dop251/goja/parser"
	"github.com/lkarlslund/jetkvm-desktop/pkg/hotkeys"
	"github.com/lkarlslund/jetkvm-desktop/pkg/input"
	"github.com/lkarlslund/jetkvm-desktop/pkg/protocol/hidrpc"
)

//go:embed examples/walk.js
var WalkExample string

//go:embed examples/type.js
var TypeExample string

type Target interface {
	SendKeypress(byte, bool) error
	SendScriptWheel(context.Context, int8, int8) error
	SendScriptPointer(int32, int32, byte) error
	Done() <-chan struct{}
}

func delay(ctx context.Context, ms int) error {
	if ms < 0 || ms > 86400000 {
		return fmt.Errorf("duration must be 0 to 86400000 milliseconds")
	}
	timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ctx.Err()
	}
}

// Run blocks until the program finishes, the operator stops it, or its connection closes.
func Run(parent context.Context, target Target, name, source, layout string, width, height int, log func(string)) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	vm := goja.New()
	vm.SetParserOptions(parser.WithDisableSourceMaps)
	vm.SetMaxCallStackSize(1024)
	end := make(chan struct{})
	defer close(end)
	go func() {
		select {
		case <-end:
			return
		case <-ctx.Done():
		case <-target.Done():
			cancel()
		}
		vm.Interrupt("automation stopped")
	}()
	point := func(x, y int) (int32, int32, error) {
		if width < 1 || height < 1 {
			return 0, 0, fmt.Errorf("target display size unavailable")
		}
		if x < 0 || x >= width || y < 0 || y >= height {
			return 0, 0, fmt.Errorf("pixel (%d, %d) outside %d x %d display", x, y, width, height)
		}
		return int32(int64(x) * 32767 / int64(max(1, width-1))), int32(int64(y) * 32767 / int64(max(1, height-1))), nil
	}
	pointer := func(x, y, ex, ey int, mask byte) (err error) {
		sx, sy, err := point(x, y)
		if err != nil {
			return err
		}
		dx, dy, err := point(ex, ey)
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = target.SendScriptPointer(sx, sy, mask); err != nil {
			return err
		}
		if mask == 0 {
			return delay(ctx, 8)
		}
		defer func() {
			releaseErr := target.SendScriptPointer(sx, sy, 0)
			if err == nil {
				err = releaseErr
			}
		}()
		if err = delay(ctx, 35); err != nil {
			return err
		}
		if sx != dx || sy != dy {
			if err = target.SendScriptPointer(dx, dy, mask); err != nil {
				return err
			}
			sx, sy = dx, dy
			return delay(ctx, 35)
		}
		return nil
	}
	// Each tap owns its presses and releases them before the next script instruction.
	tap := func(step hidrpc.KeyboardMacroStep) (err error) {
		var held []byte
		defer func() {
			for i := len(held) - 1; i >= 0; i-- {
				if releaseErr := target.SendKeypress(held[i], false); err == nil {
					err = releaseErr
				}
			}
		}()
		var keys []byte
		for i := byte(0); i < 8; i++ {
			if step.Modifier&(1<<i) != 0 {
				keys = append(keys, 224+i)
			}
		}
		for _, key := range step.Keys {
			if key != 0 {
				keys = append(keys, key)
			}
		}
		for _, key := range keys {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := target.SendKeypress(key, true); err != nil {
				return err
			}
			held = append(held, key)
		}
		return delay(ctx, 25)
	}
	keyboard := map[string]any{
		"press": func(chord string) error {
			step, err := hotkeys.ChordStep(chord)
			if err != nil {
				return err
			}
			return tap(step)
		},
		"type": func(text string) error {
			for _, ch := range text {
				steps, invalid := input.BuildPasteMacro(layout, string(ch), 0)
				if len(invalid) > 0 {
					return fmt.Errorf("cannot type character %q", ch)
				}
				if err := tap(steps[0]); err != nil {
					return err
				}
				if err := delay(ctx, 10); err != nil {
					return err
				}
			}
			return nil
		},
	}
	mouse := map[string]any{
		"move": func(x, y int) error {
			return pointer(x, y, x, y, 0)
		},
		"drag": func(x, y, endX, endY int) error { return pointer(x, y, endX, endY, 1) },
		"scroll": func(vertical, horizontal int) error {
			if vertical < -127 || vertical > 127 || horizontal < -127 || horizontal > 127 {
				return fmt.Errorf("scroll amount must be between -127 and 127")
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := target.SendScriptWheel(ctx, int8(vertical), int8(horizontal)); err != nil {
				return err
			}
			return delay(ctx, 8)
		},
		"click": func(x, y int, button string) (err error) {
			var mask byte
			switch button {
			case "", "left", "undefined":
				mask = 1
			case "right":
				mask = 2
			case "middle":
				mask = 4
			default:
				return fmt.Errorf("unknown mouse button %q", button)
			}
			return pointer(x, y, x, y, mask)
		},
	}
	for key, value := range map[string]any{"mouse": mouse, "keyboard": keyboard, "screen": map[string]int{"width": width, "height": height}, "sleep": func(ms int) error { return delay(ctx, ms) }, "log": log} {
		if err := vm.Set(key, value); err != nil {
			return err
		}
	}
	_, err := vm.RunScript(name, source)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
