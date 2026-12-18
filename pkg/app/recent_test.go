package app

import (
	"os"
	"runtime"
	"slices"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "jetkvm-preferences-test")
	if err != nil {
		panic(err)
	}
	for _, key := range []string{"APPDATA", "XDG_CONFIG_HOME"} {
		if err := os.Setenv(key, dir); err != nil {
			panic(err)
		}
	}
	if runtime.GOOS == "darwin" {
		if err := os.Setenv("HOME", dir); err != nil {
			panic(err)
		}
	}
	keyring.MockInit()
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func TestRememberAndForgetConnection(t *testing.T) {
	a := &App{}
	a.cfg.BaseURL = "https://jetkvm.local"
	a.cfg.Password = "example-password"
	a.rememberConnection()
	if _, err := savedPassword(a.cfg.BaseURL); err == nil {
		t.Fatal("saved without consent")
	}
	a.saveLoginAfterConnect = true
	a.rememberConnection()
	if pw, err := savedPassword(a.cfg.BaseURL); err != nil || pw != a.cfg.Password {
		t.Fatal("credential missing")
	}
	if _, err := savedPassword("http://jetkvm.local"); err == nil {
		t.Fatal("credential crossed origins")
	}
	a.cfg.BaseURL = "http://second.local"
	a.rememberConnection()
	a.launcherInput = "jetkvm"
	if !slices.Equal(a.recentMatches(), []string{"https://jetkvm.local"}) {
		t.Fatal("unexpected matches")
	}
	a.forgetConnection("https://jetkvm.local")
	if len(a.recentMatches()) != 0 {
		t.Fatal("address retained")
	}
	if _, err := savedPassword("https://jetkvm.local"); err == nil {
		t.Fatal("credential retained")
	}
}
