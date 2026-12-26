//go:build cgo

package main

import (
	"context"
	"runtime"
	"sync"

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

func main() {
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
