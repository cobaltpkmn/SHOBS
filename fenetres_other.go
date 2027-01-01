//go:build !windows

package main

import "time"

func windowStarts() map[string]time.Time { return nil }
