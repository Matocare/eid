package main

import (
	"context"
	"os"

	"github.com/matocare/eid/internal/install"
	"github.com/matocare/eid/internal/ui"
)

func main() {
	if !run(os.Args[1:]) {
		os.Exit(1)
	}
}

// run takes at most one argument. A link is untrusted and can try to add more arguments, so more
// than one is always wrong.
func run(arguments []string) bool {
	switch {
	case len(arguments) == 0: // started by hand
		message := ui.Installed
		if install.Install() != nil {
			message = ui.NotInstalled
		}
		ui.Native{}.Tell(context.Background(), ui.SystemLocale(), message)
		return message == ui.Installed
	case len(arguments) > 1:
		return false
	case arguments[0] == "-install":
		return install.Install() == nil
	case arguments[0] == "-uninstall":
		return install.Uninstall() == nil
	}
	return readCard(context.Background(), arguments[0])
}
