package check

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/matocare/eid/internal/app"
	"github.com/matocare/eid/internal/card"
)

// madeUpCard is a reader with a card in which every file has the same length. After a read it is
// silent until a reset, when stays is true.
type madeUpCard struct {
	length int
	stays  bool
	silent bool
}

func (m *madeUpCard) Readers() ([]card.Reader, error) {
	return []card.Reader{{Name: "Made-up reader", HasCard: true}}, nil
}

func (m *madeUpCard) Connect(_ string, start card.Start) (card.Card, error) {
	if start != card.AsItIs {
		m.silent = false
	}
	return m, nil
}

func (m *madeUpCard) Begin() error { return nil }
func (m *madeUpCard) End()         {}
func (m *madeUpCard) Close()       {}

func (m *madeUpCard) Transmit(c []byte) ([]byte, error) {
	if m.silent {
		return nil, errors.New("code 1234")
	}
	if c[1] != 0xB0 {
		// The last file is the certificate; after it the card is silent.
		return []byte{0x90, 0x00}, nil
	}
	rest := m.length - (int(c[2])<<8 | int(c[3]))
	if rest <= 0 {
		return []byte{0x6B, 0x00}, nil
	}
	return append(bytes.Repeat([]byte{'Z'}, min(rest, int(c[4]))), 0x90, 0x00), nil
}

// silentAfterRead makes the made-up card silent when a read closes it.
type silentAfterRead struct{ *madeUpCard }

func (s silentAfterRead) Connect(reader string, start card.Start) (card.Card, error) {
	if _, err := s.madeUpCard.Connect(reader, start); err != nil {
		return nil, err
	}
	return s, nil
}

func (s silentAfterRead) Close() { s.silent = true }

func run(cards card.Service, plain bool) (bool, string) {
	var out bytes.Buffer
	good := Check{
		Cards: cards, Plain: plain, Out: &out, Timing: app.Timing{
			KeyLife: 5 * time.Second, Wait: time.Second, Look: time.Millisecond,
			Repeat: time.Second, Retry: time.Millisecond, Recover: time.Second,
		},
	}.Run(context.Background())
	return good, out.String()
}

var times = regexp.MustCompile(` +\d+ ms`)

func TestTheOutputSaysNothingOfTheCard(t *testing.T) {
	good, short := run(&madeUpCard{length: 100}, false)
	if !good || !strings.Contains(short, "Good reads: 5 of 5") {
		t.Fatalf("got\n%s", short)
	}
	// Other lengths, also one at the end of a block, give the same text.
	for _, length := range []int{248, 3000} {
		_, other := run(&madeUpCard{length: length}, false)
		if times.ReplaceAllString(other, "") != times.ReplaceAllString(short, "") {
			t.Errorf("length %d gives another text:\n%s", length, other)
		}
	}
	if strings.Contains(short, "ZZ") {
		t.Error("the text holds bytes of a file")
	}
}

func TestItShowsWhatTheRecoveryChanges(t *testing.T) {
	good, text := run(silentAfterRead{&madeUpCard{length: 100}}, false)
	if !good || !strings.Contains(text, "connect with a reset") || !strings.Contains(text, "code 1234") {
		t.Errorf("with recovery:\n%s", text)
	}
	good, text = run(silentAfterRead{&madeUpCard{length: 100}}, true)
	if good || !strings.Contains(text, "Good reads: 1 of 5") || strings.Contains(text, "reset") {
		t.Errorf("without recovery:\n%s", text)
	}
}
