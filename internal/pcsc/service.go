//go:build windows || (darwin && cgo)

package pcsc

import (
	"errors"
	"time"

	"github.com/matocare/eid/internal/card"
)

// Some cards and readers fail when a command comes too soon. The government's own programs wait at
// the same places.
const (
	afterConnect  = 200 * time.Millisecond
	beforeCommand = 20 * time.Millisecond
	afterLength   = 50 * time.Millisecond // after an answer 6Cxx
	afterBusy     = 500 * time.Millisecond
	longestBegin  = 2 * time.Second
	afterClose    = 500 * time.Millisecond // before the context goes away
)

// macOS can say in the middle of a read that another program holds the card. The same command goes
// through a moment later.
const busyTries = 4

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
	plain         bool
	left          bool // Begin still waits; the connection closes when it ends
}

// Connect opens the card in a reader. Other programs can use the card too.
func (s Service) Connect(reader string, start card.Start) (card.Card, error) {
	service, err := establish()
	if err != nil {
		return nil, err
	}
	var opened handle
	var protocol uint32
	if s.Plain {
		opened, protocol, err = connect(service, reader, shareShared, protocolAny)
	} else {
		opened, protocol, err = open(service, reader, start)
	}
	if err != nil {
		release(service)
		return nil, err
	}
	time.Sleep(afterConnect)
	return &connection{service: service, card: opened, protocol: protocol, plain: s.Plain}, nil
}

// shared asks for T=0 alone first, the protocol of every Belgian eID. To ask for both protocols at once
// fails with an eID that stays in the reader: macOS on an Apple chip then said each time that the card
// is silent (80100066), and read the same card with T=0 alone. Another card can need the other
// protocol; its answers then tell what it is.
func shared(service handle, reader string) (handle, uint32, error) {
	opened, protocol, err := connect(service, reader, shareShared, protocolT0)
	if errors.Is(err, protocolMismatch) {
		return connect(service, reader, shareShared, protocolAny)
	}
	return opened, protocol, err
}

func open(service handle, reader string, start card.Start) (handle, uint32, error) {
	opened, protocol, err := shared(service, reader)
	if start == card.AsItIs {
		return opened, protocol, err
	}
	switch {
	case err == nil:
		how := uint32(resetCard)
		if start == card.PowerOff {
			how = unpowerCard
		}
		if protocol, err = reconnect(opened, protocol, how); err != nil {
			disconnect(opened, leaveCard)
		}
		return opened, protocol, err
	case errors.Is(err, sharingViolation), errors.Is(err, noSmartCard), errors.Is(err, removedCard):
		return 0, 0, err // a reset does not change these
	}
	// The card is so silent that it gives no connection. The reader can still take its power away.
	direct, _, directErr := connect(service, reader, shareDirect, protocolNone)
	if directErr != nil {
		return 0, 0, err
	}
	disconnect(direct, unpowerCard)
	time.Sleep(afterConnect)
	return shared(service, reader)
}

// Protocol is 0 for T=0 and 1 for T=1.
func (c *connection) Protocol() int { return int(c.protocol) - 1 }

// Begin keeps other programs away from the card until End. When another program has the card, the
// service can wait for it without an end, so Begin stops waiting after a moment.
func (c *connection) Begin() error {
	if c.plain {
		return begin(c.card)
	}
	begun := make(chan error)
	late := make(chan struct{})
	go func() {
		err := begin(c.card)
		select {
		case begun <- err:
		case <-late:
			if err == nil {
				end(c.card)
			}
			disconnect(c.card, leaveCard)
			release(c.service)
		}
	}()
	select {
	case err := <-begun:
		return err
	case <-time.After(longestBegin):
		c.left = true
		close(late)
		return sharingViolation
	}
}

func (c *connection) End() { end(c.card) }

// Close leaves the card as it is, because another program can be at work with it, for example with
// a PIN that a reset would end. A read that needs a fresh card starts it again itself.
func (c *connection) Close() {
	if c.left {
		return
	}
	disconnect(c.card, leaveCard)
	if !c.plain {
		time.Sleep(afterClose)
	}
	release(c.service)
}

func (c *connection) Transmit(command []byte) ([]byte, error) {
	time.Sleep(beforeCommand)
	answer := make([]byte, largestAnswer)
	n, err := transmit(c.card, c.protocol, command, answer)
	for try := 1; !c.plain && try < busyTries && errors.Is(err, sharingViolation); try++ {
		time.Sleep(afterBusy)
		n, err = transmit(c.card, c.protocol, command, answer)
	}
	if err != nil || int(n) > len(answer) {
		clear(answer)
		return nil, err
	}
	if n == 2 && answer[0] == 0x6C {
		time.Sleep(afterLength)
	}
	return answer[:n], nil
}
