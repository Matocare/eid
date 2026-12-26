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

// Is gives the code of a card that another program holds its name in package card.
func (e Error) Is(target error) bool {
	return e == sharingViolation && target == card.ErrBusy
}

const (
	success = 0

	scopeSystem = 2
	shareShared = 2
	shareDirect = 3 // the reader, also when the card in it is silent

	leaveCard   = 0
	resetCard   = 1
	unpowerCard = 2

	protocolNone = 0
	protocolT0   = 1
	protocolT1   = 2
	protocolAny  = protocolT0 | protocolT1

	sharingViolation Error = 0x8010000B
	noSmartCard      Error = 0x8010000C
	protocolMismatch Error = 0x8010000F
	removedCard      Error = 0x80100069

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
type Service struct {
	// Plain leaves out all recovery, for a check that shows what the recovery changes.
	Plain bool
}

var _ card.Service = Service{}
