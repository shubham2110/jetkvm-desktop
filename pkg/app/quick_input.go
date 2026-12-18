package app

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/lkarlslund/jetkvm-desktop/pkg/input"
	"github.com/lkarlslund/jetkvm-desktop/pkg/session"
	"github.com/lkarlslund/jetkvm-desktop/pkg/ui"
)

type quickInput struct {
	kind      iconKind // zero when closed
	runtime   ui.Runtime
	bounds    rect
	held      map[byte]time.Time // zero deadline for toggled modifiers
	keepAlive time.Time
	page      int
	message   string
}

func (a *App) openQuickInput(kind iconKind) {
	if a.ctrl == nil || a.ctrl.Snapshot().Phase != session.PhaseConnected || a.mediaOpen || a.settingsOpen || a.pasteOpen || a.serialConsoleOpen {
		return
	}
	a.releaseAllKeys(true)
	a.releasePointerState()
	a.quick = quickInput{kind: kind, held: make(map[byte]time.Time)}
	a.applyCursorMode()
	if kind == iconMacros {
		a.refreshSettingsSection(sectionMacros)
	}
}

func (a *App) closeQuickInput() {
	if a.ctrl != nil {
		for code := range a.quick.held {
			_ = a.ctrl.SendKeypress(code, false)
		}
	}
	a.quick = quickInput{}
	a.armOverlayDismissSuppression()
	a.applyCursorMode()
}

func (a *App) pressVirtualKey(code byte) {
	_, held := a.quick.held[code]
	if held {
		if err := a.ctrl.SendKeypress(code, false); err != nil {
			a.quick.message = err.Error()
			return
		}
		delete(a.quick.held, code)
		if code >= 224 && code <= 231 {
			return
		}
	}
	if err := a.ctrl.SendKeypress(code, true); err != nil {
		a.quick.message = err.Error()
		return
	}
	a.quick.message = ""
	deadline := time.Time{}
	if code < 224 || code > 231 {
		deadline = time.Now().Add(50 * time.Millisecond)
	}
	a.quick.held[code] = deadline
}

func (a *App) syncVirtualKeys(now time.Time) {
	for code, deadline := range a.quick.held {
		if !deadline.IsZero() && !now.Before(deadline) {
			if err := a.ctrl.SendKeypress(code, false); err != nil {
				a.quick.message = err.Error()
				continue
			}
			delete(a.quick.held, code)
		}
	}
	if len(a.quick.held) > 0 && !now.Before(a.quick.keepAlive) {
		if err := a.ctrl.SendKeypressKeepAlive(); err != nil {
			a.quick.message = err.Error()
		}
		a.quick.keepAlive = now.Add(50 * time.Millisecond)
	}
}

var keyboardRows = [][]string{
	strings.Fields("Escape F1 F2 F3 F4 F5 F6 F7 F8 F9 F10 F11 F12"),
	strings.Fields("Backquote Digit1 Digit2 Digit3 Digit4 Digit5 Digit6 Digit7 Digit8 Digit9 Digit0 Minus Equal Backspace"),
	strings.Fields("Tab KeyQ KeyW KeyE KeyR KeyT KeyY KeyU KeyI KeyO KeyP BracketLeft BracketRight Backslash"),
	strings.Fields("CapsLock KeyA KeyS KeyD KeyF KeyG KeyH KeyJ KeyK KeyL Semicolon Quote Enter"),
	strings.Fields("ShiftLeft KeyZ KeyX KeyC KeyV KeyB KeyN KeyM Comma Period Slash ShiftRight"),
	strings.Fields("ControlLeft MetaLeft AltLeft Space AltRight MetaRight ControlRight"),
	strings.Fields("PrintScreen Insert Delete Home End PageUp PageDown ArrowLeft ArrowUp ArrowDown ArrowRight"),
}

var keyLabels = map[string]string{
	"Escape": "Esc", "Backquote": "`", "Minus": "-", "Equal": "=", "Backspace": "Bksp", "BracketLeft": "[", "BracketRight": "]", "Backslash": "\\",
	"CapsLock": "Caps", "Semicolon": ";", "Quote": "'", "Comma": ",", "Period": ".", "Slash": "/", "ShiftLeft": "Shift", "ShiftRight": "Shift",
	"ControlLeft": "Ctrl", "ControlRight": "Ctrl", "MetaLeft": "Win", "MetaRight": "Win", "AltLeft": "Alt", "AltRight": "AltGr", "Delete": "Del",
	"PrintScreen": "PrtSc", "Insert": "Ins", "PageUp": "PgUp", "PageDown": "PgDn", "ArrowLeft": "←", "ArrowUp": "↑", "ArrowDown": "↓", "ArrowRight": "→",
}

func (a *App) drawQuickInput(screen *ebiten.Image) {
	if a.quick.kind == 0 {
		return
	}
	ctx := a.newUIContext(screen, &a.quick.runtime, func(chromeButton) {})
	w, h := float64(screen.Bounds().Dx()), float64(screen.Bounds().Dy())
	pw := min(w-12, 850.0)
	ph := min(h-12, 360.0)
	if a.quick.kind == iconMacros {
		pw = min(pw, 420)
	}
	panel := ui.Rect{X: (w - pw) / 2, Y: (h - ph) / 2, W: pw, H: ph}
	a.quick.bounds = rect{x: panel.X, y: panel.Y, w: pw, h: ph}
	ctx.FillRect(panel, ctx.Theme.PanelFill)
	ctx.StrokeRect(panel, 1, ctx.Theme.PanelStroke)
	x, y := panel.X+8, panel.Y+8
	title := "Virtual keyboard"
	if a.quick.kind == iconMacros {
		title = "Quick macros"
	}
	ui.Label{Text: title, Size: 17, Color: ctx.Theme.Title}.Draw(ctx, ui.Rect{X: x, Y: y, W: pw - 95, H: 30})
	ui.Button{Label: "Close", Enabled: true, OnClick: a.closeQuickInput}.Draw(ctx, ui.Rect{X: panel.X + pw - 78, Y: y, W: 70, H: 28})
	body := ui.Rect{X: x, Y: y + 36, W: pw - 16, H: ph - 80}
	if a.quick.kind == iconKeyboard {
		a.drawKeyboardRows(ctx, body)
	} else {
		a.drawMacroList(ctx, body)
	}
	message := a.quick.message
	if message == "" && a.quick.kind == iconKeyboard {
		message = "Click a modifier to hold it. Click again to release."
	}
	if message != "" {
		ui.Label{Text: message, Size: 12, Color: ctx.Theme.Body}.Draw(ctx, ui.Rect{X: x, Y: panel.Y + ph - 30, W: pw - 16, H: 24})
	}
}

func (a *App) drawKeyboardRows(ctx *ui.Context, body ui.Rect) {
	rowH := body.H / float64(len(keyboardRows))
	for row, keys := range keyboardRows {
		units := float64(len(keys))
		if tokenIndex := slices.Index(keys, "Space"); tokenIndex >= 0 {
			units += 4
		}
		keyW := body.W / units
		x := body.X
		for _, token := range keys {
			width := keyW
			if token == "Space" {
				width *= 5
			}
			code, _ := input.MacroKeyCode(token)
			label := keyLabels[token]
			if label == "" {
				label = strings.TrimPrefix(strings.TrimPrefix(token, "Digit"), "Key")
			}
			_, held := a.quick.held[code]
			ui.Button{Label: label, Active: held, Enabled: true, OnClick: func() { a.pressVirtualKey(code) }}.Draw(ctx, ui.Rect{X: x, Y: body.Y + float64(row)*rowH, W: width - 2, H: rowH - 3})
			x += width
		}
	}
}

func (a *App) drawMacroList(ctx *ui.Context, body ui.Rect) {
	a.mu.RLock()
	state := a.sectionData.Macros
	a.mu.RUnlock()
	actions := a.quickMacroActions(state)
	if len(actions) == 0 {
		message := "No quick macros. Add one in Settings > Macros."
		if state.Loading {
			message = "Loading macros..."
		} else if state.Error != "" {
			message = state.Error
		}
		ui.Paragraph{Text: message, Size: 13, Color: ctx.Theme.Body}.Draw(ctx, body)
		return
	}
	count := maxInt(1, int((body.H-34)/34))
	pages := (len(actions) + count - 1) / count
	a.quick.page = clampInt(a.quick.page, 0, pages-1)
	start := a.quick.page * count
	for i, entry := range actions[start:minInt(start+count, len(actions))] {
		ui.Button{Label: entry.label, Enabled: a.scripts.cancel == nil, OnClick: func() {
			if err := entry.run(); err != nil {
				a.quick.message = err.Error()
				return
			}
			a.closeQuickInput()
		}}.Draw(ctx, ui.Rect{X: body.X, Y: body.Y + float64(i)*34, W: body.W, H: 30})
	}
	if pages > 1 {
		y := body.Y + body.H - 30
		ui.Button{Label: "Previous", Enabled: a.quick.page > 0, OnClick: func() { a.quick.page-- }}.Draw(ctx, ui.Rect{X: body.X, Y: y, W: 80, H: 28})
		ui.Label{Text: fmt.Sprintf("%d / %d", a.quick.page+1, pages), Size: 13, Color: ctx.Theme.Body}.Draw(ctx, ui.Rect{X: body.X + 90, Y: y, W: 80, H: 28})
		ui.Button{Label: "Next", Enabled: a.quick.page+1 < pages, OnClick: func() { a.quick.page++ }}.Draw(ctx, ui.Rect{X: body.X + body.W - 80, Y: y, W: 80, H: 28})
	}
}

type quickMacroAction struct {
	label string
	run   func() error
}

func (a *App) quickMacroActions(state macrosState) []quickMacroAction {
	var actions []quickMacroAction
	for _, path := range a.prefs.QuickScripts {
		actions = append(actions, quickMacroAction{"Script: " + filepath.Base(path), func() error { return a.runSavedScript(path) }})
	}
	macros := slices.Clone(state.Macros)
	slices.SortStableFunc(macros, func(a, b session.KeyboardMacro) int { return cmp.Compare(a.SortOrder, b.SortOrder) })
	if !state.Loading && state.Error == "" {
		for _, macro := range macros {
			actions = append(actions, quickMacroAction{macro.Name, func() error {
				steps, err := macro.MacroSteps()
				if err != nil {
					return err
				}
				return a.ctrl.ExecuteShortcut(steps)
			}})
		}
	}
	return actions
}
