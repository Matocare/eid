//go:build !windows && !(darwin && cgo)

package main

import (
	"context"
	"os"
)

// This system has no smart-card service and no windows here. The program builds, so that its
// tests can run.
func main() {
	if len(os.Args) != 2 || !readCard(context.Background(), os.Args[1]) {
		os.Exit(1)
	}
}
