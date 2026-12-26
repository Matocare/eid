//go:build cgo

package main

import (
	"context"
	"os"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/matocare/eid/internal/app"
	"github.com/matocare/eid/internal/check"
	"github.com/matocare/eid/internal/pcsc"
	"github.com/matocare/eid/internal/ui"
)

// macOS lets only the main thread show windows.
func init() { runtime.LockOSThread() }

// work does one thing at a time. macOS keeps one instance of an app and gives it every link, so a
// new link ends the old read, or the window of a start by hand, here.
type work struct {
	mu     sync.Mutex
	stop   context.CancelFunc
	ended  chan struct{}
	active int
}

func (w *work) start(do func(ctx context.Context)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stop != nil {
		w.stop()
	}
	before := w.ended
	ctx, stop := context.WithCancel(context.Background())
	ended := make(chan struct{})
	w.stop, w.ended = stop, ended
	w.active++
	go func() {
		defer stop()
		if before != nil {
			<-before
		}
		do(ctx)
		close(ended)
		w.mu.Lock()
		w.active--
		w.mu.Unlock()
		ui.QuitWhenIdle()
	}()
}

func (w *work) busy() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.active > 0
}

// checkCard is "-check": it reads the card a few times and writes to the terminal how that went.
func checkCard(plain bool) bool {
	timing := app.Normal
	timing.Wait = 15 * time.Second
	return check.Check{
		Cards:  pcsc.Service{Plain: plain},
		Plain:  plain,
		Out:    os.Stdout,
		Timing: timing,
		Pause:  15 * time.Second, // long enough for macOS to take the power from a card at rest
	}.Run(context.Background())
}

func main() {
	// macOS gives a link in another way, so arguments come from a person in a terminal only.
	if len(os.Args) > 1 && os.Args[1] == "-check" {
		if !checkCard(slices.Contains(os.Args[2:], "-no-reset")) {
			os.Exit(1)
		}
		return
	}
	w := &work{}
	ui.RunLoop(ui.Application{
		Busy: w.busy,
		OpenLink: func(link string) {
			w.start(func(ctx context.Context) { readCard(ctx, link) })
		},
		// macOS registers the link itself when the app stands in Applications and was opened once.
		OpenedByHand: func(inApplications bool) {
			message := ui.Installed
			if !inApplications {
				message = ui.Move
			}
			w.start(func(ctx context.Context) { ui.Native{}.Tell(ctx, ui.SystemLocale(), message) })
		},
	})
}
