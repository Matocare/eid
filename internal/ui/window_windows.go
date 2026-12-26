package ui

import (
	"context"
	"encoding/binary"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/matocare/eid/internal/win"
)

var (
	// Version 6 of this library has the window; the manifest in the .exe asks for that version.
	procTaskDialog = win.DLL("comctl32.dll").NewProc("TaskDialogIndirect")

	user32           = win.DLL("user32.dll")
	procSendMessage  = user32.NewProc("SendMessageW")
	procSetWindowPos = user32.NewProc("SetWindowPos")

	procLoadImage = user32.NewProc("LoadImageW")

	kernel32         = win.DLL("kernel32.dll")
	procModuleHandle = kernel32.NewProc("GetModuleHandleW")
	procUILanguage   = kernel32.NewProc("GetUserDefaultUILanguage")
)

const (
	allowCancel   = 0x0008     // TDF_ALLOW_DIALOG_CANCELLATION
	callbackTimer = 0x0800     // TDF_CALLBACK_TIMER
	sizeToContent = 0x01000000 // TDF_SIZE_TO_CONTENT

	created     = 0           // TDN_CREATED
	timer       = 4           // TDN_TIMER
	clickButton = 0x400 + 102 // TDM_CLICK_BUTTON

	setIcon     = 0x80   // WM_SETICON
	smallIcon   = 0      // ICON_SMALL, in the title
	bigIcon     = 1      // ICON_BIG, in the taskbar
	imageIcon   = 1      // IMAGE_ICON
	sharedImage = 0x8040 // LR_SHARED and LR_DEFAULTSIZE

	topmost    = ^uintptr(0) // HWND_TOPMOST
	keepPlace  = 0x0002      // SWP_NOMOVE
	keepSize   = 0x0001      // SWP_NOSIZE
	configSize = 160         // of TASKDIALOGCONFIG in a 64-bit program

	// Not the numbers of the standard buttons, because Windows uses 2 for a closed window.
	yesButton = 100
	noButton  = 101
)

// show opens a window with one or two buttons and says whether the person clicked the first. With
// two buttons the second is the default. The window closes when ctx ends.
func show(ctx context.Context, text, first, second string) bool {
	if ctx.Err() != nil || procTaskDialog.Find() != nil {
		return false
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	last := uintptr(yesButton)
	callback := syscall.NewCallback(func(window, notification, _, _, _ uintptr) uintptr {
		switch notification {
		case created: // the browser has the focus: put the window in front of it
			procSetWindowPos.Call(window, topmost, 0, 0, 0, 0, keepPlace|keepSize)
			// Without this, Windows shows a general icon and not the one in the .exe.
			module, _, _ := procModuleHandle.Call(0)
			icon, _, _ := procLoadImage.Call(module, uintptr(unsafe.Pointer(win.Text("APP"))), imageIcon, 0, 0, sharedImage)
			if icon != 0 {
				procSendMessage.Call(window, setIcon, smallIcon, icon)
				procSendMessage.Call(window, setIcon, bigIcon, icon)
			}
		case timer:
			if ctx.Err() != nil {
				procSendMessage.Call(window, clickButton, last, 0)
			}
		}
		return 0
	})

	// Windows reads these structures without padding, so they are written byte by byte. Pin keeps
	// each value in its place in memory, because the structures hold only its address.
	var pinned runtime.Pinner
	defer pinned.Unpin()
	address := func(s string) uint64 {
		p := win.Text(s)
		pinned.Pin(p)
		return uint64(uintptr(unsafe.Pointer(p)))
	}
	order := binary.LittleEndian

	buttons := order.AppendUint64(order.AppendUint32(nil, yesButton), address(first))
	count := 1
	if second != "" {
		buttons = order.AppendUint64(order.AppendUint32(buttons, noButton), address(second))
		count = 2
		last = noButton
	}
	pinned.Pin(&buttons[0])

	config := make([]byte, configSize)
	order.PutUint32(config[0:], configSize)
	order.PutUint32(config[20:], allowCancel|callbackTimer|sizeToContent)
	order.PutUint64(config[28:], address(title))
	order.PutUint64(config[44:], address(text)) // the main text
	order.PutUint32(config[60:], uint32(count))
	order.PutUint64(config[64:], uint64(uintptr(unsafe.Pointer(&buttons[0]))))
	order.PutUint32(config[72:], uint32(last)) // the default button
	order.PutUint64(config[140:], uint64(callback))

	var pressed int32
	r, _, _ := procTaskDialog.Call(uintptr(unsafe.Pointer(&config[0])), uintptr(unsafe.Pointer(&pressed)), 0, 0)
	return r == 0 && pressed == yesButton && ctx.Err() == nil
}

// SystemLocale is the language of the operating system.
func SystemLocale() string {
	language, _, _ := procUILanguage.Call()
	switch language & 0x3FF {
	case 0x09:
		return "en"
	case 0x0C:
		return "fr"
	}
	return "nl"
}
