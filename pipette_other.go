//go:build !windows

package main

import (
	"errors"
	"os/exec"
	"sync"
	"sync/atomic"
)

var (
	pipette   atomic.Value
	pipetteMu sync.Mutex
)

func pickColor() (string, error) {
	return "", errors.New("La pipette fonctionne seulement sous Windows.")
}
func openURL(u string) error { return exec.Command("xdg-open", u).Start() }

func openFolder(p string) error { return exec.Command("xdg-open", p).Start() }
