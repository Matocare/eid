package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/matocare/eid/internal/card"
	"github.com/matocare/eid/internal/link"
	"github.com/matocare/eid/internal/server"
	"github.com/matocare/eid/internal/ui"
)

const (
	id   = "00000000-0000-4000-8000-000000000001"
	key  = id + "." + id + ".AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	good = "matocare-eid:read?h=dev&k=" + key
)

// fakeServer remembers what the program sends.
type fakeServer struct {
	mu       sync.Mutex
	hosts    []string
	states   []server.State // without repeats
	card     map[string][]byte
	bad      []string
	statuses map[server.State]int // another answer than 200 for a state
	onState  func(server.State)
}

func (s *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer "+key || r.Header.Get("x-matocare-eid") == "" {
		s.bad = append(s.bad, r.Method+" "+r.URL.Path)
	}
	body, _ := io.ReadAll(r.Body)
	switch r.URL.Path {
	case "/api/eid/program/state":
		var sent struct{ State server.State }
		if json.Unmarshal(body, &sent) != nil {
			s.bad = append(s.bad, "state is not JSON")
		}
		if len(s.states) == 0 || s.states[len(s.states)-1] != sent.State {
			s.states = append(s.states, sent.State)
		}
		if s.onState != nil {
			s.onState(sent.State)
		}
		if status := s.statuses[sent.State]; status != 0 {
			w.WriteHeader(status)
			return
		}
		io.WriteString(w, `{"practice":{"id":"`+id+`","name":"Praktijk Test"},"locale":"nl"}`)
	case "/api/eid/program/card":
		if json.Unmarshal(body, &s.card) != nil {
			s.bad = append(s.bad, "card is not JSON")
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		s.bad = append(s.bad, r.URL.Path)
	}
}

// toFake sends the requests for the real addresses to the fake server.
type toFake struct {
	fake   *fakeServer
	target *url.URL
}

func (t toFake) RoundTrip(r *http.Request) (*http.Response, error) {
	t.fake.mu.Lock()
	t.fake.hosts = append(t.fake.hosts, r.URL.Scheme+"://"+r.URL.Host)
	t.fake.mu.Unlock()
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = t.target.Scheme, t.target.Host
	return http.DefaultTransport.RoundTrip(r)
}

// fakeCards is a made-up reader with a made-up card that answers the commands of a Belgian eID.
type fakeCards struct {
	mu        sync.Mutex
	reader    bool
	inserted  bool
	files     map[uint16][]byte
	tellsRest bool // answers 6Cxx for the last block, as some cards do
	pullAfter int  // blocks until the card is pulled out; 0: never
	silent    bool // answers nothing until a start of at least this strength
	helps     card.Start
	other     bool // not a Belgian eID
	busy      int  // connections that another program prevents
	starts    []card.Start
	connects  int
	blocks    int
	selected  uint16
}

func (f *fakeCards) set(reader, inserted bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reader, f.inserted = reader, inserted
}

func (f *fakeCards) Readers() ([]card.Reader, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.reader {
		return nil, errors.New("no readers")
	}
	return []card.Reader{{Name: "Made-up reader", HasCard: f.inserted}}, nil
}

func (f *fakeCards) Connect(_ string, start card.Start) (card.Card, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.connects++
	f.starts = append(f.starts, start)
	if f.connects <= f.busy {
		return nil, card.ErrBusy
	}
	if start >= f.helps {
		f.silent = false
	}
	return f, nil
}

func (f *fakeCards) Begin() error { return nil }
func (f *fakeCards) End()         {}
func (f *fakeCards) Close()       {}

func (f *fakeCards) Transmit(c []byte) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.inserted || f.silent {
		return nil, errors.New("no answer")
	}
	switch {
	case f.other:
		return []byte{0x6A, 0x82}, nil
	case c[1] == 0xA4 && c[2] == 0x04:
		return []byte{0x90, 0x00}, nil
	case c[1] == 0xA4:
		f.selected = uint16(c[5])<<8 | uint16(c[6])
		return []byte{0x90, 0x00}, nil
	case c[1] == 0xB0:
		return f.block(int(c[2])<<8|int(c[3]), int(c[4])), nil
	}
	return []byte{0x6D, 0x00}, nil
}

func (f *fakeCards) block(at, ask int) []byte {
	if f.blocks++; f.blocks == f.pullAfter {
		f.inserted = false
	}
	rest := f.files[f.selected][at:]
	if len(rest) == 0 {
		return []byte{0x6B, 0x00}
	}
	if len(rest) < ask && f.tellsRest {
		return []byte{0x6C, byte(len(rest))}
	}
	return append(slices.Clone(rest[:min(ask, len(rest))]), 0x90, 0x00)
}

// madeUpCard holds random bytes. One file ends exactly at the end of a block.
func madeUpCard() map[uint16][]byte {
	files := map[uint16][]byte{}
	for name, size := range map[uint16]int{0x4031: 190, 0x4032: 128, 0x4033: 248, 0x4034: 256, 0x4035: 3100, 0x503C: 1200} {
		files[name] = make([]byte, size)
		for i := range files[name] {
			files[name][i] = byte(rand.IntN(256))
		}
	}
	return files
}

type fakeWindows struct {
	yes   bool
	stays bool // the person does not answer
	asked []string
	told  []ui.Message
}

func (w *fakeWindows) Ask(ctx context.Context, locale, practice string) bool {
	w.asked = append(w.asked, ui.Question(locale, practice))
	if w.stays {
		<-ctx.Done()
	}
	return w.yes
}

func (w *fakeWindows) Tell(_ context.Context, _ string, message ui.Message) {
	w.told = append(w.told, message)
}

type bench struct {
	*Program
	server  *fakeServer
	cards   *fakeCards
	windows *fakeWindows
}

// setUp makes a program with a reader, a card in it and a person who says yes.
func setUp(t *testing.T) bench {
	t.Helper()
	b := bench{
		server:  &fakeServer{statuses: map[server.State]int{}},
		cards:   &fakeCards{reader: true, inserted: true, files: madeUpCard()},
		windows: &fakeWindows{yes: true},
	}
	listening := httptest.NewServer(b.server)
	t.Cleanup(listening.Close)
	target, err := url.Parse(listening.URL)
	if err != nil {
		t.Fatal(err)
	}
	b.Program = &Program{
		Cards: b.cards, Windows: b.windows, Transport: toFake{b.server, target}, Dir: t.TempDir(),
		Timing: Timing{
			KeyLife: 10 * time.Second, Wait: 5 * time.Second,
			Look: 5 * time.Millisecond, Repeat: 20 * time.Millisecond, Retry: time.Millisecond,
			Recover: 50 * time.Millisecond,
		},
	}
	return b
}

func (b bench) expect(t *testing.T, cardSent bool, states ...server.State) {
	t.Helper()
	b.server.mu.Lock()
	defer b.server.mu.Unlock()
	if !slices.Equal(b.server.states, states) {
		t.Errorf("states: got %v, want %v", b.server.states, states)
	}
	if (b.server.card != nil) != cardSent {
		t.Errorf("card sent: %v, want %v", b.server.card != nil, cardSent)
	}
	if len(b.server.bad) > 0 {
		t.Errorf("wrong requests: %v", b.server.bad)
	}
}

func TestTheSixFilesArriveByteForByte(t *testing.T) {
	for name, tellsRest := range map[string]bool{"short last block": false, "card tells the rest": true} {
		t.Run(name, func(t *testing.T) {
			b := setUp(t)
			b.cards.tellsRest = tellsRest
			if err := b.Run(t.Context(), good); err != nil {
				t.Fatal(err)
			}
			b.expect(t, true, server.Waiting, server.Reading)
			want := map[string][]byte{
				"identity": b.cards.files[0x4031], "identitySignature": b.cards.files[0x4032],
				"address": b.cards.files[0x4033], "addressSignature": b.cards.files[0x4034],
				"photo": b.cards.files[0x4035], "nationalRegisterCertificate": b.cards.files[0x503C],
			}
			if !maps.EqualFunc(b.server.card, want, slices.Equal[[]byte]) {
				t.Error("the files at the server are not the files on the card")
			}
			for _, host := range b.server.hosts {
				if host != "https://dev.matocare.be" {
					t.Errorf("sent to %s", host)
				}
			}
		})
	}
}

func TestStatesFollowTheReaderAndTheCard(t *testing.T) {
	b := setUp(t)
	b.cards.set(false, false)
	b.server.onState = func(state server.State) {
		switch state {
		case server.NoReader:
			b.cards.set(true, false)
		case server.Waiting:
			b.cards.set(true, true)
		}
	}
	if err := b.Run(t.Context(), good); err != nil {
		t.Fatal(err)
	}
	b.expect(t, true, server.NoReader, server.Waiting, server.Reading)
}

func TestABadLinkSendsAndReadsNothing(t *testing.T) {
	b := setUp(t)
	for _, raw := range []string{
		"matocare-eid:read?h=evil.example&k=" + key,
		"matocare-eid:read?h=dev&k=" + key[1:],
		good + "&h=app",
	} {
		if err := b.Run(t.Context(), raw); !errors.Is(err, link.ErrBad) {
			t.Errorf("got %v", err)
		}
	}
	b.expect(t, false)
	if len(b.server.hosts) > 0 || b.cards.connects > 0 || len(b.windows.asked) > 0 {
		t.Error("a bad link did something")
	}
}

func TestAPracticeIsAskedOnceAndANoReadsNothing(t *testing.T) {
	b := setUp(t)
	b.windows.yes = false
	if err := b.Run(t.Context(), good); !errors.Is(err, errNotAllowed) {
		t.Fatalf("got %v", err)
	}
	b.expect(t, false, server.Waiting, server.ReadFailed)
	if b.cards.connects != 0 {
		t.Error("the card was touched before the yes")
	}
	// The no is not kept, the yes is.
	b.windows.yes = true
	for range 2 {
		if err := b.Run(t.Context(), good); err != nil {
			t.Fatal(err)
		}
	}
	if want := "Mag Praktijk Test eID-kaarten lezen op deze computer?"; !slices.Equal(b.windows.asked, []string{want, want}) {
		t.Errorf("asked %q", b.windows.asked)
	}
}

func TestGoneEndsTheRead(t *testing.T) {
	for _, state := range []server.State{server.Waiting, server.Reading} {
		b := setUp(t)
		b.server.statuses[state] = http.StatusGone
		if err := b.Run(t.Context(), good); !errors.Is(err, server.ErrGone) {
			t.Errorf("%s: got %v", state, err)
		}
		if b.server.card != nil || b.cards.blocks != 0 || len(b.windows.told) != 0 {
			t.Errorf("%s: the program went on", state)
		}
	}
}

func TestGoneClosesTheQuestion(t *testing.T) {
	b := setUp(t)
	b.windows.stays = true
	reports := 0
	b.server.onState = func(server.State) {
		if reports++; reports == 2 {
			b.server.statuses[server.Waiting] = http.StatusGone
		}
	}
	if err := b.Run(t.Context(), good); !errors.Is(err, server.ErrGone) {
		t.Errorf("got %v", err)
	}
	b.expect(t, false, server.Waiting)
}

func TestAnOldVersionIsTold(t *testing.T) {
	b := setUp(t)
	b.server.statuses[server.Waiting] = http.StatusUpgradeRequired
	if err := b.Run(t.Context(), good); !errors.Is(err, server.ErrOutdated) {
		t.Errorf("got %v", err)
	}
	if !slices.Equal(b.windows.told, []ui.Message{ui.Outdated}) {
		t.Errorf("told %v", b.windows.told)
	}
	b.expect(t, false, server.Waiting)
}

func TestACardPulledOutFails(t *testing.T) {
	b := setUp(t)
	b.cards.pullAfter = 9
	if err := b.Run(t.Context(), good); !errors.Is(err, errCard) || strings.Contains(err.Error(), key) {
		t.Errorf("got %v", err)
	}
	b.expect(t, false, server.Waiting, server.Reading, server.ReadFailed)
}

func TestASilentCardIsStartedAgain(t *testing.T) {
	const never = card.PowerOff + 1
	for name, c := range map[string]struct {
		helps  card.Start
		starts []card.Start
		sent   bool
		states []server.State
	}{
		"a reset helps": {card.Reset, []card.Start{card.AsItIs, card.Reset}, true,
			[]server.State{server.Waiting, server.Reading}},
		"no power for a moment helps": {card.PowerOff, []card.Start{card.AsItIs, card.Reset, card.PowerOff}, true,
			[]server.State{server.Waiting, server.Reading}},
		"nothing helps": {never, []card.Start{card.AsItIs, card.Reset, card.PowerOff}, false,
			[]server.State{server.Waiting, server.ReadFailed}},
	} {
		t.Run(name, func(t *testing.T) {
			b := setUp(t)
			b.cards.silent, b.cards.helps = true, c.helps
			if err := b.Run(t.Context(), good); (err == nil) != c.sent {
				t.Errorf("got %v", err)
			}
			b.expect(t, c.sent, c.states...)
			if !slices.Equal(b.cards.starts, c.starts) {
				t.Errorf("starts: got %v, want %v", b.cards.starts, c.starts)
			}
		})
	}
}

func TestAnotherCardIsNotStartedAgain(t *testing.T) {
	b := setUp(t)
	b.cards.other = true
	b.Timing.Wait = 60 * time.Millisecond
	if err := b.Run(t.Context(), good); !errors.Is(err, errNoCard) {
		t.Errorf("got %v", err)
	}
	b.expect(t, false, server.Waiting, server.NoCard)
	if !slices.Equal(b.cards.starts, []card.Start{card.AsItIs}) {
		t.Errorf("starts: %v", b.cards.starts)
	}
}

func TestABusyCardGetsAMomentAndNoReset(t *testing.T) {
	b := setUp(t)
	b.cards.busy = 4
	if err := b.Run(t.Context(), good); err != nil {
		t.Errorf("got %v", err)
	}
	if slices.Max(b.cards.starts) != card.AsItIs {
		t.Errorf("starts: %v", b.cards.starts)
	}
	// It ends in time when the other program keeps the card.
	b = setUp(t)
	b.cards.busy = 1 << 30
	if err := b.Run(t.Context(), good); !errors.Is(err, errCard) {
		t.Errorf("got %v", err)
	}
	b.expect(t, false, server.Waiting, server.ReadFailed)
}

func TestNoCardInTime(t *testing.T) {
	b := setUp(t)
	b.cards.set(true, false)
	b.Timing.Wait = 60 * time.Millisecond
	if err := b.Run(t.Context(), good); !errors.Is(err, errNoCard) {
		t.Errorf("got %v", err)
	}
	b.expect(t, false, server.Waiting, server.NoCard)
}

func TestANewLinkEndsTheOldRead(t *testing.T) {
	b := setUp(t)
	b.cards.set(true, false)
	old := make(chan error, 1)
	started := make(chan struct{})
	var once sync.Once
	b.server.onState = func(server.State) { once.Do(func() { close(started) }) }
	go func() { old <- b.Run(t.Context(), good) }()
	<-started

	next := *b.Program
	next.Cards = &fakeCards{reader: true, inserted: true, files: madeUpCard()}
	next.Windows = &fakeWindows{yes: true}
	if err := next.Run(t.Context(), good); err != nil {
		t.Errorf("new read: %v", err)
	}
	if err := <-old; !errors.Is(err, context.Canceled) {
		t.Errorf("old read: %v", err)
	}
}
