//go:build !linux

package autostart

import "github.com/egoist/mygo"

func Enabled() bool { return mygo.App.OpenAtLogin() }

func Set(enabled bool) error { return mygo.App.SetOpenAtLogin(enabled) }
