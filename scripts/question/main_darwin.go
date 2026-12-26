package main

import (
	"os"
	"runtime"

	"github.com/matocare/eid/internal/ui"
)

func init() { runtime.LockOSThread() }

func main() {
	ui.RunLoop(ui.Application{
		OpenLink: func(string) {},
		Busy:     func() bool { return true },
		OpenedByHand: func(bool) {
			go func() {
				if !ask() {
					os.Exit(1)
				}
				os.Exit(0)
			}()
		},
	})
}
