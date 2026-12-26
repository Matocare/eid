// The program that reads a Belgian eID for MatoCare. A link starts it; see the README.
package main

import (
	"context"

	"github.com/matocare/eid/internal/app"
	"github.com/matocare/eid/internal/local"
	"github.com/matocare/eid/internal/pcsc"
	"github.com/matocare/eid/internal/server"
	"github.com/matocare/eid/internal/ui"
)

// readCard does the read of one link and says whether it went well. The reason of a failure goes
// nowhere: the page shows the state, and a log could only do harm.
func readCard(ctx context.Context, raw string) bool {
	dir, err := local.Dir()
	if err != nil {
		return false
	}
	program := app.Program{
		Cards:     pcsc.Service{},
		Windows:   ui.Native{},
		Transport: server.Transport(),
		Dir:       dir,
		Timing:    app.Normal,
	}
	return program.Run(ctx, raw) == nil
}
