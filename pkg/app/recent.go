package app

import (
	"errors"
	"slices"
	"strings"

	"github.com/lkarlslund/jetkvm-desktop/pkg/logging"
	"github.com/zalando/go-keyring"
)

const credentialService = "jetkvm-desktop"

func savedPassword(address string) (string, error) { return keyring.Get(credentialService, address) }

func (a *App) rememberConnection() {
	address := a.cfg.BaseURL
	if address == "" {
		return
	}
	if a.saveLoginAfterConnect {
		if err := keyring.Set(credentialService, address, a.cfg.Password); err != nil {
			a.credentialNotice = "Password could not be saved on this computer"
			log := logging.Subsystem("app")
			log.Warn().Err(err).Msg("could not save credential")
		}
	}
	a.saveLoginAfterConnect = false
	a.rememberPassword = false
	recent := []string{address}
	for _, other := range a.prefs.RecentAddresses {
		if other != address && len(recent) < 10 {
			recent = append(recent, other)
		}
	}
	if !slices.Equal(recent, a.prefs.RecentAddresses) {
		a.prefs.RecentAddresses = recent
		a.savePreferences()
	}
}
func (a *App) recentMatches() []string {
	query := strings.ToLower(strings.TrimSpace(a.launcherInput))
	var matches []string
	for _, address := range a.prefs.RecentAddresses {
		if strings.Contains(strings.ToLower(address), query) {
			matches = append(matches, address)
		}
		if len(matches) == 3 {
			break
		}
	}
	return matches
}
func (a *App) forgetConnection(address string) {
	if err := keyring.Delete(credentialService, address); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		a.launcherError = err.Error()
		return
	}
	a.prefs.RecentAddresses = slices.DeleteFunc(a.prefs.RecentAddresses, func(s string) bool { return s == address })
	if a.cfg.BaseURL == address {
		a.cfg.Password = ""
		a.launcherPassword = ""
	}
	a.savePreferences()
}
