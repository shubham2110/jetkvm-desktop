package app

import (
	"fmt"
	"github.com/sqweek/dialog"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lkarlslund/jetkvm-desktop/pkg/hotkeys"
	"github.com/lkarlslund/jetkvm-desktop/pkg/input"
	"github.com/lkarlslund/jetkvm-desktop/pkg/ui"
)

type bindingEditor struct {
	open    bool
	index   int // -1 creates a new binding.
	draft   hotkeys.Binding
	message string
}

func (a *App) editBinding(index int) {
	a.bindingEditor = bindingEditor{open: true, index: index}
	if index >= 0 {
		a.bindingEditor.draft = a.prefs.KeyBindings[index]
	}
	a.settingsInputFocus = settingsInputBindingTrigger
}

func (a *App) closeBindingEditor() {
	a.bindingEditor = bindingEditor{}
	if a.settingsInputFocus == settingsInputBindingTrigger || a.settingsInputFocus == settingsInputBindingSend {
		a.settingsInputFocus = settingsInputNone
	}
}

// Publish the live bindings only after the complete edited list is valid and saved.
func (a *App) applyBindingEdit(remove bool) error {
	e := a.bindingEditor
	next := slices.Clone(a.prefs.KeyBindings)
	if remove {
		next = slices.Delete(next, e.index, e.index+1)
	} else {
		draft := hotkeys.Binding{Trigger: strings.TrimSpace(e.draft.Trigger), Send: strings.TrimSpace(e.draft.Send), Script: e.draft.Script}
		if e.index < 0 {
			next = append(next, draft)
		} else {
			next[e.index] = draft
		}
	}
	compiled := make([]hotkeys.CompiledBinding, 0, len(next))
	for _, b := range next {
		chord, err := b.Compile()
		if err != nil {
			return err
		}
		if chord.Matches([]input.Key{input.KeyControlLeft, input.KeyAltLeft, input.KeyEnter}) {
			return fmt.Errorf("%s is reserved for fullscreen", b.Trigger)
		}
		for _, existing := range compiled {
			if chord.SameTrigger(existing) {
				return fmt.Errorf("local shortcut %s is already assigned", b.Trigger)
			}
		}
		compiled = append(compiled, chord)
	}
	prefs := a.prefs
	prefs.KeyBindings = next
	if err := savePreferences(prefs); err != nil {
		return err
	}
	a.prefs.KeyBindings = next
	a.bindings = compiled
	a.closeBindingEditor()
	return nil
}

func (a *App) keyBindingControls() []ui.Child {
	active := settingsActionVisual{Enabled: true}
	children := []ui.Child{ui.Fixed(settingsSectionLabelElement("Key bindings"))}
	for i, b := range a.prefs.KeyBindings {
		label := b.Send
		if b.Script != "" {
			label = "Script: " + filepath.Base(b.Script)
		}
		children = append(children, ui.Fixed(ui.Row{Spacing: 8, Children: []ui.Child{
			ui.Flex(ui.Label{Text: b.Trigger + "  →  " + label, Size: 13, Color: a.currentTheme().Body}, 1),
			ui.Fixed(settingsActionButton("Edit", active, 60, func() { a.editBinding(i) })),
		}}))
	}
	if !a.bindingEditor.open {
		return append(children, ui.Fixed(settingsActionButton("Add binding", active, 112, func() { a.editBinding(-1) })), ui.Fixed(ui.Spacer{H: 18}))
	}
	e := &a.bindingEditor
	children = append(children,
		ui.Fixed(settingsSectionLabelElement("Local shortcut")),
		ui.Fixed(a.decorateTextField(ui.TextField{ID: "binding_trigger", Value: e.draft.Trigger, Placeholder: "Ctrl+T", Focused: a.settingsInputFocus == settingsInputBindingTrigger, Enabled: true})),
		ui.Fixed(ui.Wrap{Spacing: 6, Children: []ui.Element{
			settingsActionButton("Send keys", settingsActionVisual{Enabled: true, Active: e.draft.Script == ""}, 90, func() { e.draft.Script = ""; a.settingsInputFocus = settingsInputBindingSend }),
			settingsActionButton("Choose script", settingsActionVisual{Enabled: true, Active: e.draft.Script != ""}, 112, func() {
				path, err := pickScript()
				if err == dialog.ErrCancelled {
					return
				}
				if err != nil {
					e.message = err.Error()
					return
				}
				e.draft.Script = path
				e.draft.Send = ""
				e.message = ""
				a.settingsInputFocus = settingsInputBindingTrigger
			}),
		}}),
	)
	if e.draft.Script == "" {
		children = append(children, ui.Fixed(a.decorateTextField(ui.TextField{ID: "binding_send", Value: e.draft.Send, Placeholder: "Ctrl+Alt+Delete", Focused: a.settingsInputFocus == settingsInputBindingSend, Enabled: true})))
	} else {
		children = append(children, ui.Fixed(ui.Paragraph{Text: e.draft.Script, Size: 12, Color: a.currentTheme().Body}))
	}
	apply := func(remove bool) {
		if err := a.applyBindingEdit(remove); err != nil {
			a.bindingEditor.message = err.Error()
		}
	}
	actions := []ui.Element{settingsActionButton("Save", active, 70, func() { apply(false) }), settingsActionButton("Cancel", active, 76, a.closeBindingEditor)}
	if e.index >= 0 {
		actions = append(actions, settingsActionButton("Remove", active, 82, func() { apply(true) }))
	}
	children = append(children, ui.Fixed(ui.Wrap{Children: actions, Spacing: 8, LineSpacing: 6}))
	if e.message != "" {
		children = append(children, ui.Fixed(settingsStatusElement(e.message, a.currentTheme().Error)))
	}
	return append(children, ui.Fixed(ui.Spacer{H: 18}))
}

func (a *App) executeBinding(binding hotkeys.CompiledBinding) error {
	if binding.Script != "" {
		return a.runSavedScript(binding.Script)
	}
	return a.ctrl.ExecuteShortcut(binding.Steps)
}
