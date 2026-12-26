// Package win loads the libraries of Windows that the program calls.
package win

import "syscall"

const searchSystem32 = 0x800 // LOAD_LIBRARY_SEARCH_SYSTEM32

// Before any other library is loaded: take libraries only from the system directory of Windows. A
// file with the same name next to the program, for example in the downloads, is then never loaded.
var systemOnly = func() bool {
	r, _, err := syscall.NewLazyDLL("kernel32.dll").NewProc("SetDefaultDllDirectories").Call(searchSystem32)
	if r == 0 {
		panic("cannot limit where libraries come from: " + err.Error())
	}
	return true
}()

// DLL gives a library of Windows.
func DLL(name string) *syscall.LazyDLL {
	_ = systemOnly
	return syscall.NewLazyDLL(name)
}

// Text makes a text for Windows. A text with a zero byte becomes empty.
func Text(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		return new(uint16)
	}
	return p
}
