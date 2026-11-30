// (c) Siemens AG 2026
//
// SPDX-License-Identifier: MIT

package dialog

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/siemens/cshargextcap/iedauth"
)

// AppKit must run on the main thread, which the main goroutine keeps only when
// locking it already during initialization.
func init() { runtime.LockOSThread() }

// AppKit constants.
const (
	nsApplicationActivationPolicyAccessory = 1    // no Dock icon and menu bar
	nsAlertFirstButtonReturn               = 1000 // the “OK” button
	nsEventTypeApplicationDefined          = 15
)

// errNotMainThread reports a login dialog to show off the main thread.
var errNotMainThread = errors.New("login dialogs must be shown on the main goroutine")

type nsPoint struct{ X, Y float64 }

type nsSize struct{ Width, Height float64 }

type nsRect struct {
	Origin nsPoint
	Size   nsSize
}

// loadAppKit loads the AppKit framework, once.
var loadAppKit = sync.OnceValue(func() error {
	_, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit",
		purego.RTLD_GLOBAL|purego.RTLD_NOW)
	return err
})

// New returns a prompter using NSAlert dialogs. Its methods must be called on
// the main goroutine, as otherwise they fail.
func New() iedauth.Prompter {
	return prompter{asker: nsalertAsker{}}
}

// nsalertAsker asks using NSAlert dialogs with a text field.
type nsalertAsker struct{}

func (nsalertAsker) ask(ctx context.Context, q question) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := loadAppKit(); err != nil {
		return "", fmt.Errorf("cannot load AppKit: %w", err)
	}
	sel := objc.RegisterName
	if !objc.Send[bool](objc.ID(objc.GetClass("NSThread")), sel("isMainThread")) {
		return "", errNotMainThread
	}
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))

	// Without Dock icon, but in front of Wireshark.
	app := objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
	app.Send(sel("setActivationPolicy:"), nsApplicationActivationPolicyAccessory)
	app.Send(sel("activateIgnoringOtherApps:"), true)

	alert := objc.ID(objc.GetClass("NSAlert")).Send(sel("new"))
	defer alert.Send(sel("release"))
	alert.Send(sel("setMessageText:"), nsString(title))
	alert.Send(sel("setInformativeText:"), nsString(q.Text))
	alert.Send(sel("addButtonWithTitle:"), nsString("OK"))
	alert.Send(sel("addButtonWithTitle:"), nsString("Cancel"))
	fieldClass := "NSTextField"
	if q.Hidden {
		fieldClass = "NSSecureTextField"
	}
	field := objc.ID(objc.GetClass(fieldClass)).Send(sel("alloc")).
		Send(sel("initWithFrame:"), nsRect{Size: nsSize{Width: 300, Height: 24}})
	defer field.Send(sel("release"))
	field.Send(sel("setStringValue:"), nsString(q.Initial))
	alert.Send(sel("setAccessoryView:"), field)
	alert.Send(sel("layout"))
	alert.Send(sel("window")).Send(sel("setInitialFirstResponder:"), field)

	// runModal blocks the main thread, so close the dialog from another one
	// when ctx gets done: abortModal is safe to call from other threads, and
	// the posted event wakes up the modal event loop to notice.
	stop := context.AfterFunc(ctx, func() {
		app.Send(sel("abortModal"))
		wakeup := objc.ID(objc.GetClass("NSEvent")).Send(
			sel("otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:"),
			uint(nsEventTypeApplicationDefined), nsPoint{}, uint(0), float64(0), 0, objc.ID(0), int16(0), 0, 0)
		app.Send(sel("postEvent:atStart:"), wakeup, true)
	})
	response := objc.Send[int](alert, sel("runModal"))
	stop()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if response != nsAlertFirstButtonReturn {
		return "", iedauth.ErrCancelled
	}
	return objc.Send[string](field.Send(sel("stringValue")), sel("UTF8String")), nil
}

// nsString returns a new autoreleased NSString with the contents of s.
func nsString(s string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), s)
}
