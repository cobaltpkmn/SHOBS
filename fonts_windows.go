package main

import (
	"regexp"
	"slices"
	"strings"
	"syscall"
	"unsafe"
)

var (
	enumValue = syscall.NewLazyDLL("advapi32.dll").NewProc("RegEnumValueW")
	styles    = regexp.MustCompile(`(?i)( (thin|extralight|light|semilight|demilight|regular|normal|medium|semibold|demibold|bold|extrabold|black|heavy|italic|oblique|condensed))+$`)
)

// fonts liste les polices installées pour Windows et pour l'utilisateur.
func fonts() []string {
	seen := map[string]bool{}
	for _, root := range []syscall.Handle{syscall.HKEY_LOCAL_MACHINE, syscall.HKEY_CURRENT_USER} {
		var k syscall.Handle
		p, _ := syscall.UTF16PtrFromString(`SOFTWARE\Microsoft\Windows NT\CurrentVersion\Fonts`)
		if syscall.RegOpenKeyEx(root, p, 0, syscall.KEY_READ, &k) != nil {
			continue
		}
		for i := 0; i < 5000; i++ {
			var buf [512]uint16
			n := uint32(len(buf))
			r, _, _ := enumValue.Call(uintptr(k), uintptr(i), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)), 0, 0, 0, 0)
			if r != 0 {
				break
			}
			name, _, _ := strings.Cut(syscall.UTF16ToString(buf[:n]), " (")
			for _, f := range strings.Split(name, " & ") {
				if f = styles.ReplaceAllString(strings.TrimSpace(f), ""); f != "" && f[0] != '@' {
					seen[f] = true
				}
			}
		}
		syscall.RegCloseKey(k)
	}
	out := []string{}
	for f := range seen {
		out = append(out, f)
	}
	slices.Sort(out)
	return out
}
