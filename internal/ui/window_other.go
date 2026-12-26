//go:build !windows && !(darwin && cgo)

package ui

import "context"

// This system has no window here: nobody can say yes, so the program reads no card.
func show(context.Context, string, string, string) bool { return false }

// SystemLocale is the language of the operating system.
func SystemLocale() string { return "" }
