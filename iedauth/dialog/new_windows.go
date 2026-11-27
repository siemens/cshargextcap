// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package dialog

import (
	"context"
	"os"
	"sync"
	"time"
	"unsafe"

	"github.com/thediveo/nonstd/sets"
	"golang.org/x/sys/windows"

	"github.com/siemens/cshargextcap/iedauth"
)

// New returns a prompter using native Win32 dialogs.
func New() iedauth.Prompter {
	return prompter{asker: visibleAsker{asker: zenityAsker{}}}
}

// visibleAsker makes sure that the dialogs of its asker actually show and
// come to the front, see showDialogs.
type visibleAsker struct{ asker }

func (a visibleAsker) ask(ctx context.Context, q question) (string, error) {
	stop := showDialogs()
	defer stop()
	return a.asker.ask(ctx, q)
}

// showDialogInterval is how often showDialogs looks for new login dialogs.
const showDialogInterval = 100 * time.Millisecond

// swShowNormal is the ShowWindow command for showing and activating a window,
// see winuser.h.
const swShowNormal = 1

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procGetWindowTextW      = user32.NewProc("GetWindowTextW")
	procShowWindowAsync     = user32.NewProc("ShowWindowAsync")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
)

// showDialogs shows the login dialogs of this process and brings them to the
// front, until the returned stop function gets called.
//
// Wireshark starts extcap plugins with STARTF_USESHOWWINDOW and SW_HIDE in
// their STARTUPINFO, in order to hide their console windows. However, Windows
// also applies SW_HIDE to the first ShowWindow call of the plugin process,
// that is, when showing the first login dialog, which then stays invisible
// while Wireshark waits for the plugin. Showing the dialog once more works, as
// Windows applies the STARTUPINFO only once.
func showDialogs() (stop func()) {
	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		handled := sets.New[windows.HWND]()
		ticker := time.NewTicker(showDialogInterval)
		defer ticker.Stop()
		for {
			for _, wnd := range loginDialogs() {
				if handled.Contains(wnd) {
					continue
				}
				handled.Add(wnd)
				// Asynchronously, as the dialog belongs to another thread.
				if !windows.IsWindowVisible(wnd) {
					_, _, _ = procShowWindowAsync.Call(uintptr(wnd), swShowNormal)
				}
				_, _, _ = procSetForegroundWindow.Call(uintptr(wnd))
			}
			select {
			case <-done:
				return
			case <-ticker.C:
			}
		}
	}()
	return func() {
		close(done)
		<-stopped
	}
}

// loginDialogs returns the top-level windows of this process titled like the
// login dialogs.
func loginDialogs() []windows.HWND {
	var dialogs []windows.HWND
	_ = windows.EnumWindows(enumLoginDialogs(), unsafe.Pointer(&dialogs))
	return dialogs
}

// enumLoginDialogs returns the EnumWindows callback for loginDialogs, created
// only once, as Windows limits the number of callbacks.
var enumLoginDialogs = sync.OnceValue(func() uintptr {
	pid := uint32(os.Getpid())
	return windows.NewCallback(func(wnd windows.HWND, dialogs *[]windows.HWND) uintptr {
		var wpid uint32
		if _, err := windows.GetWindowThreadProcessId(wnd, &wpid); err == nil &&
			wpid == pid && windowText(wnd) == title {
			*dialogs = append(*dialogs, wnd)
		}
		return 1 // continue enumerating
	})
})

// windowText returns the title of the specified window.
func windowText(wnd windows.HWND) string {
	buf := make([]uint16, len(title)+2)
	n, _, _ := procGetWindowTextW.Call(uintptr(wnd), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf[:n])
}
