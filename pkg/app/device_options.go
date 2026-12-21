package app

import (
	"context"
	"fmt"
	"github.com/lkarlslund/jetkvm-desktop/pkg/ui"
	"strings"
	"time"
)

type deviceOptions struct {
	loading   bool
	message   string
	values    map[string]any
	providers []remoteProvider
}
type remoteProvider struct {
	Name, State string
	Toggle      string
	Enabled     bool
}

func (a *App) settingsSubpages(current, first settingsSection, firstLabel string, second settingsSection, secondLabel string, body ui.Element) ui.Element {
	return ui.Column{Spacing: 10, Children: []ui.Child{
		ui.Fixed(ui.Wrap{Spacing: 8, Children: []ui.Element{
			settingsActionElement("section:"+first.String(), firstLabel, settingsActionVisual{Enabled: true, Active: current == first}, 100),
			settingsActionElement("section:"+second.String(), secondLabel, settingsActionVisual{Enabled: true, Active: current == second}, 150),
		}}), ui.Fixed(body),
	}}
}

func (a *App) desktopSettings() ui.Element {
	return ui.Column{Spacing: 12, Children: []ui.Child{
		ui.Fixed(settingsActionButton("Connection proxy", settingsActionVisual{Enabled: true}, 150, a.openProxy)),
		ui.Fixed(a.audioCard()),
		ui.Fixed(settingsCardElement("Desktop controls", ui.Wrap{Spacing: 8, LineSpacing: 8, Children: []ui.Element{
			settingsActionElement("section:keyboard", "Key bindings", settingsActionVisual{Enabled: true}, 125),
			settingsActionElement("section:mouse", "Pointer", settingsActionVisual{Enabled: true}, 90),
			settingsActionElement("section:appearance", "Toolbar", settingsActionVisual{Enabled: true}, 90),
			settingsActionElement("section:video", "Video scaling", settingsActionVisual{Enabled: true}, 125),
		}})),
	}}
}

func (a *App) loadDeviceOptions(ctx context.Context, section settingsSection) deviceOptions {
	st := deviceOptions{}
	if section == sectionRemoteAccess {
		for _, provider := range []struct{ name, get, set string }{
			{"JetKVM Cloud", "getCloudState", ""}, {"Tailscale", "getTailscaleStatus", "setTailscaleEnabled"},
			{"NetBird", "getNetbirdStatus", "setNetbirdEnabled"}, {"WireGuard", "getWireguardStatus", ""},
		} {
			var result struct {
				Enabled, Connected, Up bool
				State, BackendState    string
			}
			if err := a.ctrl.DeviceSetting(ctx, provider.get, nil, &result); err != nil {
				continue
			}
			status := result.State
			if status == "" {
				status = result.BackendState
			}
			if status == "" {
				status = boolWord(result.Enabled || result.Connected || result.Up)
			}
			st.providers = append(st.providers, remoteProvider{provider.name, status, provider.set, result.Enabled})
		}
		if len(st.providers) == 0 {
			st.message = "Remote access providers are unavailable on this device."
		}
		return st
	}
	method := "getOsServicesSettings"
	if section == sectionAgents {
		method = "getApiAccess"
	}
	if err := a.ctrl.DeviceSetting(ctx, method, nil, &st.values); err != nil {
		st.message = err.Error()
	}
	return st
}

func (a *App) deviceOptionsBody(section settingsSection) ui.Element {
	a.mu.RLock()
	st := a.sectionData.Options[section]
	a.mu.RUnlock()
	if st.loading {
		return ui.Label{Text: "Loading…", Size: 13, Color: a.currentTheme().Muted}
	}
	if st.message != "" {
		return ui.Paragraph{Text: st.message, Size: 13, Color: a.currentTheme().Muted}
	}
	action := a.settingsAction(settingsGroupDeviceOptions)
	var children []ui.Child
	apply := func(method string, params any) {
		controller := a.ctrl
		a.withSettingsAction(settingsGroupDeviceOptions, method, func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := controller.DeviceSetting(ctx, method, params, nil); err != nil {
				return err
			}
			return a.refreshSettingsSectionSync(section)
		})
	}
	toggle := func(label string, value bool, method string, params any) {
		children = append(children, ui.Fixed(settingsToggleRowControl(label, settingsActionVisual{Active: value, Enabled: !action.Pending}, func() { apply(method, params) })))
	}
	switch section {
	case sectionRemoteAccess:
		for _, p := range st.providers {
			children = append(children, ui.Fixed(settingsKeyValueElement(p.Name, p.State, 125)))
			if p.Toggle != "" {
				toggle("Enable "+p.Name, p.Enabled, p.Toggle, map[string]bool{"enabled": !p.Enabled})
			}
		}
	case sectionAgents:
		if v, ok := st.values["enabled"].(bool); ok {
			toggle("Allow API access", v, "setApiAccessEnabled", map[string]bool{"enabled": !v})
		}
		if v, ok := st.values["personControl"].(bool); ok {
			toggle("Person has control", v, "setPersonControl", map[string]bool{"held": !v})
		}
		tokens, _ := st.values["tokens"].([]any)
		children = append(children, ui.Fixed(settingsSectionLabelElement(fmt.Sprintf("Authorized tokens (%d)", len(tokens)))))
		for _, item := range tokens {
			token, _ := item.(map[string]any)
			name, _ := token["name"].(string)
			role, _ := token["role"].(string)
			children = append(children, ui.Fixed(settingsKeyValueElement(name, role, 140)))
		}
	case sectionOSServices:
		for _, field := range []struct{ key, label string }{{"enabled", "OS Services USB interface"}, {"video_enabled", "Video"}, {"clipboard_enabled", "Clipboard"}, {"terminal_enabled", "Terminal"}, {"files_enabled", "Files"}, {"accessibility_enabled", "Accessibility"}} {
			if v, ok := st.values[field.key].(bool); ok {
				toggle(field.label, v, "setOsServicesSettings", map[string]any{"settings": map[string]bool{field.key: !v}})
			}
		}
		for _, f := range []struct{ key, label, choices string }{{"resolution", "Resolution", "1280x720 1920x1080 2560x1440 3840x2160"}, {"display_mode", "Display mode", "extend mirror"}} {
			var buttons []ui.Element
			for _, value := range strings.Fields(f.choices) {
				buttons = append(buttons, settingsActionButton(value, settingsActionVisual{Enabled: !action.Pending, Active: st.values[f.key] == value}, 96, func() { apply("setOsServicesSettings", map[string]any{"settings": map[string]string{f.key: value}}) }))
			}
			children = append(children, ui.Fixed(settingsSectionLabelElement(f.label)), ui.Fixed(ui.Wrap{Children: buttons, Spacing: 6, LineSpacing: 6}))
		}
	}
	if action.Error != "" {
		children = append(children, ui.Fixed(settingsStatusElement(action.Error, a.currentTheme().Error)))
	}
	return ui.Column{Children: children, Spacing: 10}
}
