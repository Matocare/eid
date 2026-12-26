//go:build cgo

package ui

// #cgo CFLAGS: -fobjc-arc
// #cgo LDFLAGS: -framework Cocoa
// #include <stdlib.h>
// #include "window_darwin.h"
import "C"

import (
	"context"
	"unsafe"
)

// Application is what macOS tells the program. The functions run on the main thread.
type Application struct {
	OpenLink     func(link string)
	OpenedByHand func(inApplications bool) // it started, and no link came
	Busy         func() bool
}

var application Application

//export matocareOpenLink
func matocareOpenLink(link *C.char) { application.OpenLink(C.GoString(link)) }

//export matocareOpenedByHand
func matocareOpenedByHand(inApplications C.int) { application.OpenedByHand(inApplications != 0) }

//export matocareBusy
func matocareBusy() C.int {
	if application.Busy() {
		return 1
	}
	return 0
}

// RunLoop is the main loop of a macOS program. Call it on the main thread; it does not return.
func RunLoop(a Application) {
	application = a
	C.matocareRunLoop()
}

// QuitWhenIdle ends the program unless a new link came.
func QuitWhenIdle() { C.matocareQuitWhenIdle() }

// show opens a window with one or two buttons and says whether the person clicked the first. With
// two buttons the second is the default. The window closes when ctx ends.
func show(ctx context.Context, text, first, second string) bool {
	C.matocareAlertReset()
	stop := context.AfterFunc(ctx, func() { C.matocareAlertCancel() })
	defer stop()
	if ctx.Err() != nil {
		return false
	}
	cText, cFirst, cSecond := C.CString(text), C.CString(first), C.CString(second)
	defer C.free(unsafe.Pointer(cText))
	defer C.free(unsafe.Pointer(cFirst))
	defer C.free(unsafe.Pointer(cSecond))
	return C.matocareAlert(cText, cFirst, cSecond) == 1 && ctx.Err() == nil
}

// SystemLocale is the language of the operating system.
func SystemLocale() string {
	locale := C.matocareLocale()
	defer C.free(unsafe.Pointer(locale))
	return C.GoString(locale)
}
