//go:build windows || (darwin && cgo)

package pcsc

import (
	"time"

	"github.com/matocare/eid/internal/card"
)

// Some cards and readers fail when a command comes too soon. The government's own programs wait at
// the same places.
const (
	afterConnect  = 200 * time.Millisecond
	beforeCommand = 20 * time.Millisecond
	afterLength   = 50 * time.Millisecond // after an answer 6Cxx
)

// Readers lists the readers that are connected now. It opens the service each time, because
// Windows stops the service when the last reader goes away.
func (Service) Readers() ([]card.Reader, error) {
	service, err := establish()
	if err != nil {
		return nil, err
	}
	defer release(service)
	names, err := listReaders(service)
	if err != nil {
		return nil, err
	}
	var readers []card.Reader
	for _, name := range names {
		if ignored(name) {
			continue
		}
		state, err := readerState(service, name)
		if err != nil {
			continue // it was pulled out just now
		}
		readers = append(readers, card.Reader{Name: name, HasCard: state&statePresent != 0})
	}
	return readers, nil
}

type connection struct {
	service, card handle
	protocol      uint32
}

// Connect opens the card in a reader. Other programs can use the card too.
func (Service) Connect(reader string) (card.Card, error) {
	service, err := establish()
	if err != nil {
		return nil, err
	}
	opened, protocol, err := connect(service, reader)
	if err != nil {
		release(service)
		return nil, err
	}
	time.Sleep(afterConnect)
	return &connection{service, opened, protocol}, nil
}

func (c *connection) Begin() error { return begin(c.card) }
func (c *connection) End()         { end(c.card) }

func (c *connection) Close() {
	disconnect(c.card)
	release(c.service)
}

func (c *connection) Transmit(command []byte) ([]byte, error) {
	time.Sleep(beforeCommand)
	answer := make([]byte, largestAnswer)
	n, err := transmit(c.card, c.protocol, command, answer)
	if err != nil || int(n) > len(answer) {
		clear(answer)
		return nil, err
	}
	if n == 2 && answer[0] == 0x6C {
		time.Sleep(afterLength)
	}
	return answer[:n], nil
}
