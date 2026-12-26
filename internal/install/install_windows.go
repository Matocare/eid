// Package install puts the program in the user's own program directory and registers its link. It
// changes only what belongs to the current user, so it needs no administrator.
package install

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"github.com/matocare/eid/internal/link"
	"github.com/matocare/eid/internal/local"
	"github.com/matocare/eid/internal/version"
	"github.com/matocare/eid/internal/win"
)

const (
	linkKey      = `Software\Classes\` + link.Scheme
	uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\MatoCare eID`
	name         = "MatoCare eID"
)

func target() (string, error) {
	base, err := os.UserCacheDir() // %LocalAppData%
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Programs", name, "matocare-eid.exe"), nil
}

// Install copies this program and registers the link for the current user.
func Install() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	to, err := target()
	if err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Clean(self), to) {
		if err := replace(self, to); err != nil {
			return err
		}
	}
	return errors.Join(
		set(linkKey, "", "URL:"+name),
		set(linkKey, "URL Protocol", ""),
		set(linkKey+`\DefaultIcon`, "", `"`+to+`",0`),
		set(linkKey+`\shell\open\command`, "", `"`+to+`" "%1"`),
		// The list of installed apps in the settings of Windows.
		set(uninstallKey, "DisplayName", name),
		set(uninstallKey, "DisplayVersion", version.String()),
		set(uninstallKey, "Publisher", "MatoCare"),
		set(uninstallKey, "DisplayIcon", to),
		set(uninstallKey, "UninstallString", `"`+to+`" -uninstall`),
	)
}

// replace puts a copy of the program at its place. An older version can be at work there: Windows
// does not let it be overwritten, but it can get another name.
func replace(self, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	content, err := os.ReadFile(self)
	if err != nil {
		return err
	}
	if err := os.WriteFile(to+".new", content, 0o700); err != nil {
		return err
	}
	old := to + ".old"
	_ = os.Remove(old)
	if err := os.Rename(to, old); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Rename(to+".new", to); err != nil {
		_ = os.Rename(old, to)
		return err
	}
	_ = os.Remove(old) // stays until the next installation when it is still at work
	return nil
}

// Uninstall removes the link, the list of allowed practices and the program.
func Uninstall() error {
	err := errors.Join(remove(linkKey), remove(uninstallKey))
	if dir, dirErr := local.Dir(); dirErr == nil {
		err = errors.Join(err, os.RemoveAll(dir))
	}
	to, targetErr := target()
	if targetErr != nil {
		return errors.Join(err, targetErr)
	}
	// Windows does not delete a program that is at work, and this can be that program. It can move
	// it: to the user's directory for temporary files, which Windows cleans.
	if os.Remove(to) != nil {
		if temporary, tempErr := os.MkdirTemp("", "matocare-eid-"); tempErr == nil {
			_ = os.Rename(to, filepath.Join(temporary, "matocare-eid.exe"))
		}
	}
	if removeErr := os.RemoveAll(filepath.Dir(to)); removeErr != nil {
		err = errors.Join(err, removeErr)
	}
	return err
}

var (
	advapi32       = win.DLL("advapi32.dll")
	procCreateKey  = advapi32.NewProc("RegCreateKeyExW")
	procSetValue   = advapi32.NewProc("RegSetValueExW")
	procDeleteTree = advapi32.NewProc("RegDeleteTreeW")
)

// set writes a text in the current user's part of the registry.
func set(path, value, content string) error {
	var key syscall.Handle
	r, _, _ := procCreateKey.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(win.Text(path))),
		0, 0, 0, syscall.KEY_SET_VALUE, 0, uintptr(unsafe.Pointer(&key)), 0)
	if r != 0 {
		return syscall.Errno(r)
	}
	defer syscall.RegCloseKey(key)
	text, err := syscall.UTF16FromString(content)
	if err != nil {
		return err
	}
	r, _, _ = procSetValue.Call(uintptr(key), uintptr(unsafe.Pointer(win.Text(value))), 0, syscall.REG_SZ,
		uintptr(unsafe.Pointer(&text[0])), uintptr(2*len(text)))
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

func remove(path string) error {
	r, _, _ := procDeleteTree.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(win.Text(path))))
	if r != 0 && syscall.Errno(r) != syscall.ERROR_FILE_NOT_FOUND {
		return syscall.Errno(r)
	}
	return nil
}
