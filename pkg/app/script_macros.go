package app

import (
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/lkarlslund/jetkvm-desktop/pkg/ui"
	"github.com/sqweek/dialog"
)

func scriptPinIndex(paths []string, path string) int {
	return slices.IndexFunc(paths, func(other string) bool { return sameScriptPath(path, other) })
}
func sameScriptPath(path, other string) bool {
	if path == "" || other == "" {
		return false
	}
	path, other = filepath.Clean(path), filepath.Clean(other)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(path, other)
	}
	return path == other
}
func (a *App) setScriptPin(path string, pin bool) error {
	prefs := a.prefs
	idx := scriptPinIndex(prefs.QuickScripts, path)
	if pin == (idx >= 0) {
		return nil
	}
	paths := slices.Clone(prefs.QuickScripts)
	if pin {
		if _, err := readScript(path); err != nil {
			return err
		}
		paths = append(paths, path)
	} else {
		paths = slices.Delete(paths, idx, idx+1)
	}
	prefs.QuickScripts = paths
	if err := savePreferences(prefs); err != nil {
		return err
	}
	a.prefs.QuickScripts = paths
	return nil
}

func (a *App) bindScript(path string) {
	a.settingsSection = sectionKeyboard
	a.editBinding(-1)
	a.bindingEditor.draft.Script = path
}

func (a *App) scriptMacroControls() ui.Element {
	s := &a.scripts
	buttons := []ui.Element{settingsActionButton("Add script", settingsActionVisual{Enabled: true}, 0, func() {
		path, err := pickScript()
		if err == dialog.ErrCancelled {
			return
		}
		if err == nil {
			err = a.setScriptPin(path, true)
		}
		if err != nil {
			s.pinMessage = err.Error()
			return
		}
		s.pinMessage = ""
		s.pinIndex = scriptPinIndex(a.prefs.QuickScripts, path)
	})}
	paths := a.prefs.QuickScripts
	var children []ui.Child
	if len(paths) > 0 {
		s.pinIndex = clampInt(s.pinIndex, 0, len(paths)-1)
		path := paths[s.pinIndex]
		children = append(children, ui.Fixed(ui.Paragraph{Text: fmt.Sprintf("%d/%d  %s", s.pinIndex+1, len(paths), path), Size: 12, Color: a.currentTheme().Body}))
		buttons = append(buttons,
			settingsActionButton("Previous", settingsActionVisual{Enabled: s.pinIndex > 0}, 0, func() { s.pinIndex-- }),
			settingsActionButton("Next", settingsActionVisual{Enabled: s.pinIndex+1 < len(paths)}, 0, func() { s.pinIndex++ }),
			settingsActionButton("Run", settingsActionVisual{Enabled: s.cancel == nil}, 0, func() {
				if err := a.runSavedScript(path); err != nil {
					s.pinMessage = err.Error()
				} else {
					s.pinMessage = ""
				}
			}),
			settingsActionButton("Bind shortcut", settingsActionVisual{Enabled: true}, 0, func() { a.bindScript(path) }),
			settingsActionButton("Unpin", settingsActionVisual{Enabled: true}, 0, func() {
				if err := a.setScriptPin(path, false); err != nil {
					s.pinMessage = err.Error()
				} else {
					s.pinMessage = ""
				}
			}))
	}
	children = append(children, ui.Fixed(ui.Wrap{Spacing: 5, LineSpacing: 4, Children: buttons}))
	if s.pinMessage != "" {
		children = append(children, ui.Fixed(settingsStatusElement(s.pinMessage, a.currentTheme().Error)))
	}
	return settingsCardElement("Quick Macro scripts", ui.Column{Spacing: 5, Children: children})
}
