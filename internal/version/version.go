// Package version holds the version of the program in one place: the file VERSION. The build
// scripts read the same file for the Windows resources and the macOS Info.plist.
package version

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var file string

// String is the version, such as 0.1.0.
func String() string { return strings.TrimSpace(file) }
