// Package pcsc is a small binding to the smart-card service (PC/SC) of Windows and macOS.
//
// It is made from github.com/ebfe/scard at commit 7af069cabc25c2ba8051ea6216c0eb0d376f95fb
// (Copyright (c) 2016, Michael Gehring; BSD-2-Clause, see LICENSE-scard). Changed here: only the
// calls that this program needs are left, the libraries of Windows come from the system directory
// only, a missing library is an error and not a crash, and texts stay in memory during a call.
package pcsc

import (
	"fmt"
	"strings"

	"github.com/matocare/eid/internal/card"
)

// Error is a code of the smart-card service.
type Error uint32

func (e Error) Error() string { return fmt.Sprintf("smart-card service: %08x", uint32(e)) }

const (
	success = 0

	scopeSystem = 2
	shareShared = 2
	leaveCard   = 0

	protocolT0  = 1
	protocolT1  = 2
	protocolAny = protocolT0 | protocolT1

	statePresent = 0x20

	largestAnswer = 256 + 2
)

func check(code uint32) error {
	if code == success {
		return nil
	}
	return Error(code)
}

// ignored says whether a reader is not a real one. Windows Hello for Business shows itself as a
// reader that always holds a card.
func ignored(reader string) bool {
	return strings.Contains(strings.ToLower(reader), "windows hello")
}

// Service is the smart-card service of the operating system.
type Service struct{}

var _ card.Service = Service{}
