//go:build !windows

package server

import "os/exec"

func configureCommand(*exec.Cmd) {}
