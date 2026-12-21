package app

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/lkarlslund/jetkvm-desktop/pkg/connectproxy"
	"github.com/lkarlslund/jetkvm-desktop/pkg/ui"
	"github.com/sqweek/dialog"
	"github.com/zalando/go-keyring"
)

const proxyService = "jetkvm-desktop-proxy"
const proxyAccount = "desktop"

type proxyForm struct {
	open, fromSession bool
	focus             string
	profile           connectproxy.Profile
	message           string
}

func loadProxy() (connectproxy.Profile, error) {
	var p connectproxy.Profile
	raw, err := keyring.Get(proxyService, proxyAccount)
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal([]byte(raw), &p); err != nil {
		return p, errors.New("could not read the saved proxy profile")
	}
	return p, nil
}
func storeProxy(p connectproxy.Profile) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return keyring.Set(proxyService, proxyAccount, string(data))
}
func (a *App) connectionProxy() (connectproxy.Profile, error) {
	if !a.prefs.ProxyEnabled {
		return connectproxy.Profile{}, nil
	}
	p, err := loadProxy()
	if err != nil {
		return p, fmt.Errorf("open Proxy to restore saved credentials: %w", err)
	}
	p.Enabled = true
	return p, p.Validate()
}
func (a *App) openProxy() {
	p, err := loadProxy()
	f := proxyForm{open: true, fromSession: !a.launcherOpen, focus: "endpoint", profile: p}
	if errors.Is(err, keyring.ErrNotFound) {
		f.profile.Auto = true
	} else if err != nil {
		f.message = err.Error()
	}
	f.profile.Enabled = a.prefs.ProxyEnabled
	a.proxyForm = f
	a.launcherOpen = true
}
func (a *App) closeProxy() {
	if a.proxyForm.fromSession {
		a.launcherOpen = false
	}
	a.proxyForm = proxyForm{}
	a.textInput.ClearFocus()
}
func (a *App) saveProxy() {
	f := &a.proxyForm
	if f.profile.Enabled {
		if err := f.profile.Validate(); err != nil {
			f.message = err.Error()
			return
		}
		if err := storeProxy(f.profile); err != nil {
			f.message = fmt.Sprintf("Save proxy credentials: %v", err)
			return
		}
	}
	if err := a.enableProxy(f.profile.Enabled); err != nil {
		f.message = err.Error()
		return
	}
	if a.ctrl != nil {
		a.ctrl.SetProxy(f.profile)
	}
	a.closeProxy()
}
func (a *App) enableProxy(enabled bool) error {
	prefs := a.prefs
	prefs.ProxyEnabled = enabled
	if err := savePreferences(prefs); err != nil {
		return err
	}
	a.prefs.ProxyEnabled = enabled
	return nil
}
func (a *App) forgetProxy() {
	if err := a.enableProxy(false); err != nil {
		a.proxyForm.message = err.Error()
		return
	}
	if a.ctrl != nil {
		a.ctrl.SetProxy(connectproxy.Profile{})
	}
	err := keyring.Delete(proxyService, proxyAccount)
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		a.proxyForm.message = err.Error()
		return
	}
	a.closeProxy()
}
func (a *App) recommendProxy(route string) {
	if !a.prefs.ProxyEnabled {
		return
	}
	p, err := loadProxy()
	if err != nil || !p.Auto {
		return
	}
	if !dialog.Message("The %s route connected and the JetKVM keyboard channel is ready. Use this mode for future connections? Choose No to keep Auto.", route).Title("Recommended proxy mode").YesNo() {
		return
	}
	p.Auto = false
	p.DirectRTC = route == "Direct WebRTC"
	if err = storeProxy(p); err != nil {
		a.credentialNotice = "Could not save the proxy mode"
		return
	}
	if a.ctrl != nil {
		a.ctrl.SetProxy(p)
	}
}
func (a *App) proxyBinding(id string) *textBinding {
	p := &a.proxyForm.profile
	var value *string
	masked := false
	switch id {
	case "endpoint":
		value = &p.Endpoint
	case "username":
		value = &p.Username
	case "password":
		value = &p.Password
		masked = true
	case "seed":
		value = &p.Seed
		masked = true
	case "turn":
		value = &p.TURN
	case "turnuser":
		value = &p.TURNUser
	case "turnpass":
		value = &p.TURNPassword
		masked = true
	default:
		return nil
	}
	b := &textBinding{ID: "proxy_" + id, Value: value, TextSize: 13}
	if masked {
		b.DisplayValue = obscuredText(*value)
	}
	return b
}
func (a *App) syncProxyInput() {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		a.closeProxy()
		return
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyTab) {
		fields := []string{"endpoint", "username", "password", "seed"}
		if !a.proxyForm.profile.DirectRTC {
			fields = append(fields, "turn", "turnuser", "turnpass")
		}
		for i, id := range fields {
			if id == a.proxyForm.focus {
				a.proxyForm.focus = fields[(i+1)%len(fields)]
				break
			}
		}
	}
	a.syncFocusedTextInput()
}
func (a *App) proxyControls() ui.Element {
	f := &a.proxyForm
	p := &f.profile
	field := func(id, label, placeholder string) ui.Element {
		b := a.proxyBinding(id)
		text := a.textInput.Bind(ui.TextField{ID: b.ID, Value: *b.Value, DisplayValue: b.DisplayValue, Placeholder: placeholder, Enabled: true, TextSize: 13}, a.uiTextBinding())
		text.OnPointerDown = func(bounds ui.Rect) { f.focus = id; a.beginTextFieldPointer(b.ID, bounds, shiftPressed()) }
		return ui.Column{Children: []ui.Child{ui.Fixed(ui.Label{Text: label, Size: 12, Color: a.currentTheme().Body}), ui.Fixed(text)}}
	}
	row := func(fields ...ui.Element) ui.Element {
		var children []ui.Child
		for _, elt := range fields {
			children = append(children, ui.Flex(elt, 1))
		}
		return ui.Row{Spacing: 8, Children: children}
	}
	mode := func(label string, auto, direct bool) ui.Element {
		return settingsActionButton(label, settingsActionVisual{Enabled: true, Active: p.Auto == auto && p.DirectRTC == direct}, 0, func() { p.Auto = auto; p.DirectRTC = direct; f.focus = "endpoint" })
	}
	children := []ui.Child{
		ui.Fixed(ui.Label{Text: "Connection proxy", Size: 21, Color: a.currentTheme().Title}),
		ui.Fixed(settingsToggleRowControl("Use proxy on next connection", settingsActionVisual{Enabled: true, Active: p.Enabled}, func() { p.Enabled = !p.Enabled })),
		ui.Fixed(row(field("endpoint", "Proxy URL", "https://proxy.lan:8443"), field("username", "Username", "Optional"))),
		ui.Fixed(row(field("password", "Password", "Optional"), field("seed", "TOTP key (Base32)", "Optional"))),
		ui.Fixed(ui.Wrap{Spacing: 6, Children: []ui.Element{mode("Auto", true, false), mode("Whole session", false, false), mode("Direct WebRTC", false, true)}}),
	}
	help := "Login and signaling use the proxy. WebRTC connects directly."
	if !p.DirectRTC {
		help = "Whole session requires a reachable TURN relay. Auto tries the relay first when provided, then permits direct WebRTC."
		children = append(children, ui.Fixed(field("turn", "TURN URL", "turn:relay.lan:3478?transport=tcp")), ui.Fixed(row(field("turnuser", "TURN username", ""), field("turnpass", "TURN password", ""))))
	}
	children = append(children, ui.Fixed(ui.Paragraph{Text: help, Size: 12, Color: a.currentTheme().Muted}))
	if f.message != "" {
		children = append(children, ui.Fixed(settingsStatusElement(f.message, a.currentTheme().Error)))
	}
	children = append(children, ui.Fixed(ui.Wrap{Spacing: 8, Children: []ui.Element{
		ui.Button{Label: "Save", Enabled: true, OnClick: a.saveProxy}, ui.Button{Label: "Cancel", Enabled: true, OnClick: a.closeProxy}, ui.Button{Label: "Forget proxy", Enabled: true, OnClick: a.forgetProxy},
	}}))
	return ui.Inset{Insets: ui.UniformInsets(20), Child: ui.Constrained{MaxW: 760, Child: ui.Column{Spacing: 6, Children: children}}}
}
