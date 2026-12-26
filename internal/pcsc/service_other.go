//go:build !windows && !(darwin && cgo)

package pcsc

import (
	"errors"

	"github.com/matocare/eid/internal/card"
)

var errNone = errors.New("no smart-card service on this system")

// Readers finds nothing on this system.
func (Service) Readers() ([]card.Reader, error) { return nil, errNone }

// Connect finds nothing on this system.
func (Service) Connect(string, card.Start) (card.Card, error) { return nil, errNone }
