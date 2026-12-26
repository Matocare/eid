// Package card reads the six files of a Belgian eID that need no PIN. It reads no field in them:
// it copies the bytes as they are on the card.
//
// It talks to the smart-card service of the operating system through the interfaces below, so the
// tests use a made-up reader and card.
package card

import (
	"context"
	"errors"
	"slices"
)

// Reader is a card reader that is connected now.
type Reader struct {
	Name    string
	HasCard bool
}

// Service is the smart-card service of the operating system.
type Service interface {
	// Readers lists the readers that are connected now.
	Readers() ([]Reader, error)
	Connect(reader string, start Start) (Card, error)
}

// Start says how a connection finds the card.
type Start int

// Each start is stronger than the one before it.
const (
	AsItIs   Start = iota
	Reset          // the card starts again; other programs that use it notice that
	PowerOff       // the card has no power for a moment, as when a person takes it out
)

// Card is an open connection to a card.
type Card interface {
	// Begin keeps other programs away from the card until End.
	Begin() error
	End()
	// Transmit sends one command and returns the card's answer, with its status in the last two bytes.
	Transmit(command []byte) ([]byte, error)
	Close()
}

var (
	// ErrNotEID: the card answers, but it is not a Belgian eID.
	ErrNotEID = errors.New("not a Belgian eID")
	// ErrBusy: another program holds the card. It gives the card back after a moment.
	ErrBusy = errors.New("another program holds the card")
	// ErrRead: the card gave an answer that is not a file.
	ErrRead = errors.New("the card was not read")
)

// Files are the six files, as they are on the card.
type Files struct {
	Identity, IdentitySignature []byte
	Address, AddressSignature   []byte
	Photo                       []byte
	Certificate                 []byte // of the National Register
}

// Wipe overwrites the files in memory.
func (f *Files) Wipe() {
	for _, file := range [][]byte{
		f.Identity, f.IdentitySignature, f.Address, f.AddressSignature, f.Photo, f.Certificate,
	} {
		clear(file)
	}
}

const (
	statusOK        = 0x9000
	statusPastEnd   = 0x6B00 // the file ends before this place
	statusEndOfFile = 0x6282 // the file ended inside this block

	blockSize = 248    // some readers on macOS refuse more in one answer
	maxFile   = 0x8000 // a READ BINARY command cannot reach further
)

// The number of the eID application on the card, on every version of the card.
var application = []byte{0xA0, 0, 0, 0, 0x30, 0x29, 0x05, 0x70, 0, 0xAD, 0x13, 0x10, 0x01, 0x01, 0xFF}

// Recognise selects the eID application. Only a Belgian eID has it.
func Recognise(c Card) error {
	if err := c.Begin(); err != nil {
		return err
	}
	defer c.End()
	return selectApplication(c)
}

func selectApplication(c Card) error {
	command := append([]byte{0x00, 0xA4, 0x04, 0x00, byte(len(application))}, application...)
	answer, err := c.Transmit(command)
	if err != nil {
		return err
	}
	_, status, err := split(answer)
	if err != nil {
		return err
	}
	// 61xx: selected, and the card has a description that we do not need.
	if status != statusOK && status>>8 != 0x61 {
		return ErrNotEID
	}
	return nil
}

// Read reads the six files. The caller wipes them after use.
func Read(ctx context.Context, c Card) (*Files, error) {
	if err := c.Begin(); err != nil {
		return nil, err
	}
	defer c.End()
	// Another program may have used the card since Recognise.
	if err := selectApplication(c); err != nil {
		return nil, err
	}
	files := &Files{}
	for _, file := range []struct {
		to   *[]byte
		path [3]uint16
	}{
		{&files.Identity, [3]uint16{0x3F00, 0xDF01, 0x4031}},
		{&files.IdentitySignature, [3]uint16{0x3F00, 0xDF01, 0x4032}},
		{&files.Address, [3]uint16{0x3F00, 0xDF01, 0x4033}},
		{&files.AddressSignature, [3]uint16{0x3F00, 0xDF01, 0x4034}},
		{&files.Photo, [3]uint16{0x3F00, 0xDF01, 0x4035}},
		{&files.Certificate, [3]uint16{0x3F00, 0xDF00, 0x503C}},
	} {
		content, err := readFile(ctx, c, file.path)
		if err != nil {
			files.Wipe()
			return nil, err
		}
		*file.to = content
	}
	return files, nil
}

// readFile selects a file step by step (the card has no selection by a whole path) and reads it.
func readFile(ctx context.Context, c Card, path [3]uint16) ([]byte, error) {
	for _, step := range path {
		answer, err := c.Transmit([]byte{0x00, 0xA4, 0x02, 0x0C, 0x02, byte(step >> 8), byte(step)})
		if err != nil {
			return nil, err
		}
		if _, status, err := split(answer); err != nil || status != statusOK {
			return nil, ErrRead
		}
	}
	// Room for the largest file from the start: a slice that grows leaves copies behind.
	content, err := readBlocks(ctx, c, make([]byte, 0, maxFile))
	defer clear(content)
	if err != nil {
		return nil, err
	}
	return slices.Clone(content), nil
}

// readBlocks appends the selected file to content, also when it fails halfway.
func readBlocks(ctx context.Context, c Card, content []byte) ([]byte, error) {
	ask := blockSize
	for len(content)+ask <= maxFile {
		if err := ctx.Err(); err != nil {
			return content, err
		}
		at := len(content)
		answer, err := c.Transmit([]byte{0x00, 0xB0, byte(at >> 8), byte(at), byte(ask)})
		if err != nil {
			return content, err
		}
		data, status, err := split(answer)
		if err != nil || len(data) > ask {
			clear(answer)
			return content, ErrRead
		}
		content = append(content, data...)
		clear(answer)
		switch {
		case status>>8 == 0x6C && ask == blockSize && status&0xFF > 0 && status&0xFF < blockSize:
			ask = status & 0xFF // the card says how much is left: ask exactly that
		case status == statusPastEnd && at > 0, status == statusEndOfFile:
			return content, nil
		case status != statusOK:
			return content, ErrRead
		case len(data) < blockSize:
			return content, nil // a short block is the last one
		}
	}
	return content, ErrRead
}

func split(answer []byte) (data []byte, status int, err error) {
	n := len(answer) - 2
	if n < 0 {
		return nil, 0, ErrRead
	}
	return answer[:n], int(answer[n])<<8 | int(answer[n+1]), nil
}
