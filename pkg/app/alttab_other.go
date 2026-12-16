//go:build !windows

package app

type altTabCapture struct{}

func (*altTabCapture) setEnabled(bool) {}
