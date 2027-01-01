package main

import (
	"errors"
	"fmt"
	"log"
	"os/exec"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	pipette   atomic.Value // couleur sous le curseur, pendant la sélection
	pipetteMu sync.Mutex
	user32    = syscall.NewLazyDLL("user32.dll")
	gdi32     = syscall.NewLazyDLL("gdi32.dll")
	kernel32  = syscall.NewLazyDLL("kernel32.dll")
	pSetHook  = user32.NewProc("SetWindowsHookExW")
	pUnhook   = user32.NewProc("UnhookWindowsHookEx")
	pNext     = user32.NewProc("CallNextHookEx")
	pGetMsg   = user32.NewProc("GetMessageW")
	pPost     = user32.NewProc("PostThreadMessageW")
	pKey      = user32.NewProc("GetAsyncKeyState")
	pCursor   = user32.NewProc("GetCursorPos")
	pGetDC    = user32.NewProc("GetDC")
	pRelease  = user32.NewProc("ReleaseDC")
	pPixel    = gdi32.NewProc("GetPixel")
	pThread   = kernel32.NewProc("GetCurrentThreadId")
	pModule   = kernel32.NewProc("GetModuleHandleW")
	hookProc  = syscall.NewCallback(onMouse) // créé une seule fois
	clicks    chan pt
	swallowUp atomic.Bool
)

type pt struct{ X, Y int32 }
type mouseInfo struct {
	P pt
}

func init() { user32.NewProc("SetProcessDPIAware").Call() } // coordonnées réelles même avec un zoom d'affichage

// Le clic de sélection est intercepté : il ne déclenche rien dans la fenêtre visée.
func onMouse(code int32, msg uintptr, info *mouseInfo) uintptr {
	if code == 0 {
		switch msg {
		case 0x201: // bouton gauche enfoncé
			select {
			case clicks <- info.P:
				swallowUp.Store(true)
				return 1
			default:
			}
		case 0x202:
			if swallowUp.Swap(false) {
				return 1
			}
		}
	}
	r, _, _ := pNext.Call(0, uintptr(code), msg, uintptr(unsafe.Pointer(info)))
	return r
}

func colorAt(p pt) string {
	dc, _, _ := pGetDC.Call(0)
	c, _, _ := pPixel.Call(dc, uintptr(p.X), uintptr(p.Y))
	pRelease.Call(0, dc)
	if uint32(c) == 0xffffffff {
		return ""
	}
	return fmt.Sprintf("#%02x%02x%02x", c&255, c>>8&255, c>>16&255)
}

func pickColor() (string, error) {
	clicks = make(chan pt, 1)
	swallowUp.Store(false)
	pipette.Store("")
	defer pipette.Store("")
	tid, stopped := make(chan uintptr, 1), make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(stopped)
		mod, _, _ := pModule.Call(0)                        // Windows l'exige pour une écoute sur tout le système
		hook, _, err := pSetHook.Call(14, hookProc, mod, 0) // WH_MOUSE_LL
		if hook == 0 {
			log.Println("pipette : écoute de la souris refusée,", err)
			tid <- 0
			return
		}
		defer pUnhook.Call(hook)
		id, _, _ := pThread.Call()
		tid <- id
		var msg [64]byte
		for {
			r, _, _ := pGetMsg.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
		}
	}()
	id := <-tid
	stop := func() {
		for i := 0; i < 20 && swallowUp.Load(); i++ { // attend le relâchement du bouton
			time.Sleep(25 * time.Millisecond)
		}
		if id != 0 {
			pPost.Call(id, 0x12, 0, 0) // WM_QUIT
		}
		<-stopped
	}
	defer stop()
	pKey.Call(0x1B) // oublie un ancien appui sur Échap
	wasDown := true // secours sans écoute : on lit directement l'état du bouton
	end := time.After(30 * time.Second)
	for {
		select {
		case p := <-clicks:
			if c := colorAt(p); c != "" {
				return c, nil
			}
			return "", errors.New("Couleur illisible à cet endroit.")
		case <-end:
			return "", errors.New("Aucune couleur choisie.")
		case <-time.After(30 * time.Millisecond):
			if k, _, _ := pKey.Call(0x1B); k&0x8001 != 0 {
				return "", errors.New("Pipette annulée.")
			}
			var p pt
			pCursor.Call(uintptr(unsafe.Pointer(&p)))
			pipette.Store(colorAt(p))
			if k, _, _ := pKey.Call(1); id == 0 {
				down := k&0x8000 != 0
				if down && !wasDown {
					if c := colorAt(p); c != "" {
						return c, nil
					}
				}
				wasDown = down
			}
		}
	}
}

func openURL(u string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
}

func openFolder(p string) error { return exec.Command("explorer", p).Start() }
