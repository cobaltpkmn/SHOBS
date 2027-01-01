package main

import (
	"syscall"
	"time"
	"unsafe"
)

var (
	pEnum   = user32.NewProc("EnumWindows")
	pTitle  = user32.NewProc("GetWindowTextW")
	pPid    = user32.NewProc("GetWindowThreadProcessId")
	enumOut map[string]uint32
	enumCb  = syscall.NewCallback(func(h, _ uintptr) uintptr {
		var b [300]uint16
		if n, _, _ := pTitle.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b))); n > 0 {
			if t := syscall.UTF16ToString(b[:]); serialRe.MatchString(t) {
				var pid uint32
				pPid.Call(h, uintptr(unsafe.Pointer(&pid)))
				enumOut[t] = pid
			}
		}
		return 1
	})
)

// windowStarts : heure de lancement du programme de chaque fenêtre numérotée (appelée sous consoleMu).
func windowStarts() map[string]time.Time {
	enumOut = map[string]uint32{}
	pEnum.Call(enumCb, 0)
	out := map[string]time.Time{}
	for t, pid := range enumOut {
		h, err := syscall.OpenProcess(0x1000, false, pid) // droit de lire les informations de base
		if err != nil {
			continue
		}
		var c, e, k, u syscall.Filetime
		if syscall.GetProcessTimes(h, &c, &e, &k, &u) == nil {
			out[t] = time.Unix(0, c.Nanoseconds())
		}
		syscall.CloseHandle(h)
	}
	return out
}
