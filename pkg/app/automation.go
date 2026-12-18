package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/lkarlslund/jetkvm-desktop/pkg/automation"
	"github.com/lkarlslund/jetkvm-desktop/pkg/session"
	"github.com/lkarlslund/jetkvm-desktop/pkg/ui"
	"github.com/sqweek/dialog"
)

const maxScriptBytes = 256 * 1024

type scriptWorkspace struct {
	pinIndex                      int
	pinMessage                    string
	source, path, status, lastLog string
	runningPath                   string
	dirty, focused                bool
	editor                        ui.TextInputState
	cancel                        context.CancelFunc
	result                        chan error
	logs                          chan string
	top                           int
}

func (s *scriptWorkspace) stop() {
	if s.cancel != nil {
		s.cancel()
	}
}

// StopAutomation lets an active tap release its inputs before the app exits.
func (a *App) StopAutomation() {
	s := &a.scripts
	if s.cancel == nil {
		return
	}
	s.stop()
	select {
	case <-s.result:
	case <-time.After(time.Second):
	}
}
func (s *scriptWorkspace) poll() {
	select {
	case line := <-s.logs:
		s.lastLog = line
	default:
	}
	select {
	case err := <-s.result:
		s.cancel()
		s.cancel = nil
		s.runningPath = ""
		s.result = nil
		switch {
		case errors.Is(err, context.Canceled):
			s.status = "Stopped"
		case err != nil:
			s.status = err.Error()
		default:
			s.status = "Finished"
		}
	default:
	}
}

func (s *scriptWorkspace) edit() {
	if !s.focused || s.cancel != nil {
		return
	}
	result := s.editor.HandleInput(ui.TextInputBinding{ID: "script", Value: s.source, Multiline: true})
	if result.Changed {
		if len(result.Value) > maxScriptBytes {
			s.status = "Maximum script size is 256 KiB"
			return
		}
		s.source = result.Value
		s.dirty = true
	}
}

func (s *scriptWorkspace) replace(path, source string) {
	if s.dirty && !dialog.Message("Discard the unsaved script edits?").Title("Automation").YesNo() {
		return
	}
	s.path = path
	s.source = strings.TrimPrefix(strings.ReplaceAll(source, "\r\n", "\n"), "\uFEFF")
	s.dirty = false
	s.status = ""
	s.lastLog = ""
	s.focused = true
	s.top = 0
	s.editor = ui.TextInputState{FieldID: "script"}
}
func (s *scriptWorkspace) open() {
	path, err := pickScript()
	if err == dialog.ErrCancelled {
		return
	}
	if err == nil {
		var source string
		source, err = readScript(path)
		if err == nil {
			s.replace(path, source)
			return
		}
	}
	s.status = err.Error()
}
func pickScript() (string, error) {
	return dialog.File().Title("Choose automation script").Filter("JavaScript", "js").Load()
}
func readScript(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxScriptBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxScriptBytes || !utf8.Valid(data) {
		return "", errors.New("choose a UTF-8 script of up to 256 KiB")
	}
	return strings.TrimPrefix(string(data), "\uFEFF"), nil
}
func (s *scriptWorkspace) save() {
	name := filepath.Base(s.path)
	if s.path == "" {
		name = "automation.js"
	}
	path, err := dialog.File().Title("Save JavaScript program").Filter("JavaScript", "js").SetStartFile(name).Save()
	if err == dialog.ErrCancelled {
		return
	}
	if err == nil {
		err = os.WriteFile(path, []byte(s.source), 0600)
	}
	if err != nil {
		s.status = err.Error()
		return
	}
	s.path = path
	s.dirty = false
	s.status = "Saved"
}

func (a *App) runAutomation() {
	if err := a.startScript(a.scripts.path, a.scripts.source); err != nil {
		a.scripts.status = err.Error()
	}
}
func (a *App) runSavedScript(path string) error {
	source, err := readScript(path)
	if err != nil {
		return err
	}
	return a.startScript(path, source)
}
func (a *App) startScript(path, source string) error {
	s := &a.scripts
	if s.cancel != nil {
		return errors.New("a script is already running")
	}
	if a.ctrl == nil {
		return errors.New("connect to a device first")
	}
	target := a.ctrl.AutomationClient()
	if target == nil || !a.ctrl.Snapshot().HIDReady {
		return errors.New("connect to a device with HID ready")
	}
	a.releaseAllKeys(true)
	w, h := 0, 0
	if a.lastImg != nil {
		bounds := a.lastImg.Bounds()
		w, h = bounds.Dx(), bounds.Dy()
	}
	name := filepath.Base(path)
	if path == "" {
		name = "automation.js"
	}
	ctx, cancel := context.WithCancel(a.ctx)
	result := make(chan error, 1)
	logs := make(chan string, 1)
	s.runningPath = path
	s.cancel = cancel
	s.result = result
	s.logs = logs
	s.lastLog = ""
	s.status = "Running (Esc or Ctrl+Shift+F12 to stop)"
	s.focused = false
	layout := a.ctrl.Snapshot().KeyboardLayout
	go func() {
		result <- automation.Run(ctx, target, name, source, layout, w, h, func(line string) {
			if chars := []rune(line); len(chars) > 240 {
				line = string(chars[:240])
			}
			select {
			case <-logs:
			default:
			}
			select {
			case logs <- line:
			default:
			}
		})
	}()
	return nil
}

func (a *App) automationSettings(snap session.Snapshot) ui.Element {
	s := &a.scripts
	idle := s.cancel == nil
	button := func(label string, enabled bool, fn func()) ui.Element {
		return settingsActionButton(label, settingsActionVisual{Enabled: enabled}, 0, fn)
	}
	name := filepath.Base(s.path)
	if s.path == "" {
		name = "Untitled.js"
	}
	if s.dirty {
		name += " *"
	}
	saved := idle && s.path != "" && !s.dirty
	pinned := scriptPinIndex(a.prefs.QuickScripts, s.path) >= 0
	pinLabel := "Pin to Quick Macros"
	if pinned {
		pinLabel = "Unpin from Quick Macros"
	}
	items := []ui.Child{
		ui.Fixed(ui.Wrap{Spacing: 6, LineSpacing: 4, Children: []ui.Element{
			button("New", idle, func() { s.replace("", "") }), button("Open", idle, s.open), button("Save as", idle, s.save),
			button("Mouse example", idle, func() { s.replace("", automation.WalkExample) }), button("Typing example", idle, func() { s.replace("", automation.TypeExample) }),
		}}),
		ui.Fixed(ui.Label{Text: name, Size: 13, Color: a.currentTheme().Body}),
		ui.Fixed(scriptEditor{s}),
		ui.Fixed(ui.Wrap{Spacing: 8, Children: []ui.Element{
			button("Run", idle && snap.HIDReady && strings.TrimSpace(s.source) != "", a.runAutomation), button("Stop", !idle, s.stop),
			button(pinLabel, saved, func() {
				if err := a.setScriptPin(s.path, !pinned); err != nil {
					s.status = err.Error()
				}
			}),
			button("Bind shortcut", saved, func() { a.bindScript(s.path) }),
		}}),
	}
	for _, line := range []string{s.status, s.lastLog, "Use target pixels with mouse.move(x, y) and mouse.click(x, y, 'left'). mouse.drag(x, y, endX, endY) drags. mouse.scroll(vertical, horizontal) scrolls. screen.width and screen.height give the video size at Run.", "keyboard.type(text) types US-layout characters. keyboard.press('Ctrl+T') taps a chord. sleep(ms) waits. log(text) shows a message here."} {
		if line != "" {
			items = append(items, ui.Fixed(ui.Paragraph{Text: line, Size: 12, Color: a.currentTheme().Body}))
		}
	}
	return ui.Column{Spacing: 7, Children: items}
}

type scriptEditor struct{ s *scriptWorkspace }

func (scriptEditor) Measure(_ *ui.Context, c ui.Constraints) ui.Size {
	return c.Clamp(ui.Size{W: c.MaxW, H: 144})
}
func (e scriptEditor) Draw(ctx *ui.Context, b ui.Rect) {
	s := e.s
	const row = 24
	rows := maxInt(1, int(b.H)/row)
	lines := strings.Split(s.source, "\n")
	starts := make([]int, len(lines))
	for i := 1; i < len(lines); i++ {
		starts[i] = starts[i-1] + utf8.RuneCountInString(lines[i-1]) + 1
	}
	caretLine := 0
	for i, offset := range starts {
		if offset > s.editor.Caret {
			break
		}
		caretLine = i
	}
	s.top = maxInt(0, minInt(s.top, caretLine))
	if caretLine >= s.top+rows {
		s.top = caretLine - rows + 1
	}
	ctx.FillRect(b, ctx.Theme.InputFill)
	for i := s.top; i < minInt(len(lines), s.top+rows); i++ {
		start := starts[i]
		line := lines[i]
		n := utf8.RuneCountInString(line)
		caret := maxInt(0, minInt(n, s.editor.Caret-start))
		r := ui.Rect{X: b.X, Y: b.Y + float64(i-s.top)*row, W: b.W, H: row}
		field := ui.TextField{ID: fmt.Sprintf("script-line-%d", i), Value: line, TextSize: 13, Enabled: s.cancel == nil, Focused: s.focused && i == caretLine, CaretIndex: caret, SelectionStart: maxInt(0, minInt(n, s.editor.SelectionStart()-start)), SelectionEnd: maxInt(0, minInt(n, s.editor.SelectionEnd()-start))}
		field.OnPointerDown = func(bounds ui.Rect) {
			s.focused = true
			s.editor.FieldID = "script"
			x, _ := ebiten.CursorPosition()
			widths := ui.PrefixAdvances(line, 13)
			scroll := max(0.0, min(widths[caret]-bounds.W+32, widths[n]-bounds.W+24))
			pos := 0
			for pos < n && float64(x)-bounds.X-12+scroll > (widths[pos]+widths[pos+1])/2 {
				pos++
			}
			s.editor.Caret = start + pos
			if !shiftPressed() {
				s.editor.Anchor = s.editor.Caret
			}
		}
		field.Draw(ctx, r)
	}
}
