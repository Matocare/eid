//go:build windows || darwin

// A helper for the build machine, not a part of the program: it shows the question about a
// practice for 15 seconds, so that a picture of the window can be taken.
package main

import (
	"context"
	"time"

	"github.com/matocare/eid/internal/ui"
)

func ask() bool {
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
	defer stop()
	return ui.Native{}.Ask(ctx, "nl", "Praktijk Voorbeeld")
}
