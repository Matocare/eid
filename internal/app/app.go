// Package app does one read: from the link that starts the program to the files at the server.
package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/matocare/eid/internal/card"
	"github.com/matocare/eid/internal/link"
	"github.com/matocare/eid/internal/local"
	"github.com/matocare/eid/internal/server"
	"github.com/matocare/eid/internal/ui"
)

// Windows are the windows that the person sees.
type Windows interface {
	Ask(ctx context.Context, locale, practice string) bool
	Tell(ctx context.Context, locale string, message ui.Message)
}

// Timing holds the times of a read. The tests use shorter ones.
type Timing struct {
	KeyLife time.Duration // the key of a link works this long
	Wait    time.Duration // for a card; shorter than KeyLife, so that the server still hears noCard
	Look    time.Duration // between two looks at the readers
	Repeat  time.Duration // of a state that does not change, to hear that the read is cancelled
	Retry   time.Duration // after a request without an answer
	Recover time.Duration // no new try with a card that has given trouble for this long
}

// Normal are the times for a person at a desk.
var Normal = Timing{
	KeyLife: 3 * time.Minute,
	Wait:    150 * time.Second,
	Look:    400 * time.Millisecond,
	Repeat:  5 * time.Second,
	Retry:   time.Second,
	Recover: 6 * time.Second,
}

// Program is what one read needs from the computer.
type Program struct {
	Cards     card.Service
	Windows   Windows
	Transport http.RoundTripper
	Dir       string // for the small files of package local
	Timing    Timing
	Plain     bool // no recovery of a card that gives trouble, for package check
}

const tries = 3

var (
	errNotAllowed = errors.New("the practice may not read cards on this computer")
	errNoCard     = errors.New("no card came in time")
	errCard       = errors.New("the card was not read")
	errBusy       = fmt.Errorf("%w: another program holds it", errCard)
)

type read struct {
	*Program
	host   string
	server *server.Client
	until  time.Time

	locale string
	last   server.State // the last state that the server has
	at     time.Time    // when it got that state
}

// Run does the read that a link asks for. It returns when the read has ended for any reason.
func (p *Program) Run(ctx context.Context, raw string) error {
	l, err := link.Parse(raw)
	if err != nil {
		return err
	}
	defer clear(l.Key)
	ctx, stop := context.WithTimeout(ctx, p.Timing.KeyLife)
	defer stop()
	ctx, end := local.Newest(ctx, p.Dir, p.Timing.Look)
	defer end()

	r := &read{
		Program: p,
		host:    l.Host,
		server:  server.New(l.URL, l.Key, p.Transport),
		until:   time.Now().Add(p.Timing.Wait),
	}
	err = r.run(ctx)
	switch {
	case errors.Is(err, server.ErrOutdated):
		p.Windows.Tell(ctx, r.locale, ui.Outdated)
	case r.last == "" && (errors.Is(err, server.ErrUnreachable) || errors.Is(err, server.ErrRefused)):
		// The page cannot know that the program got no answer, so the person hears it here.
		p.Windows.Tell(ctx, r.locale, ui.NoAnswer)
	}
	return err
}

func (r *read) run(ctx context.Context) error {
	practice, name, err := r.start(ctx)
	if err != nil {
		return err
	}
	if !local.Allowed(r.Dir, r.host, practice) {
		yes, err := r.ask(ctx, name)
		if err != nil {
			return err
		}
		if !yes {
			return r.finish(ctx, server.ReadFailed, errNotAllowed)
		}
		// When the yes cannot be kept, the next read asks again.
		_ = local.Allow(r.Dir, r.host, practice)
	}
	return r.waitForCard(ctx)
}

// start asks the server first: is this read still wanted, and for which practice?
func (r *read) start(ctx context.Context) (practice, name string, err error) {
	state := stateOf(r.readers())
	var answer server.Answer
	err = r.retry(ctx, func() error {
		answer, err = r.server.Report(ctx, state)
		return err
	})
	r.locale = answer.Locale
	if err != nil {
		return "", "", err
	}
	if !local.ValidID(answer.Practice.ID) {
		return "", "", server.ErrRefused
	}
	r.last, r.at = state, time.Now()
	return answer.Practice.ID, answer.Practice.Name, nil
}

// ask shows the question and keeps the server informed. When the read ends at the server, the
// window closes.
func (r *read) ask(ctx context.Context, practice string) (bool, error) {
	open, closeWindow := context.WithCancel(ctx)
	defer closeWindow()
	ended := make(chan error, 1)
	go func() {
		defer closeWindow()
		for {
			err := sleep(open, r.Timing.Look)
			if err == nil {
				err = r.show(open, stateOf(r.readers()))
			}
			if err != nil {
				ended <- err
				return
			}
		}
	}()
	yes := r.Windows.Ask(open, r.locale, practice)
	closeWindow()
	if err := <-ended; !errors.Is(err, context.Canceled) {
		return false, err
	}
	return yes, ctx.Err()
}

func (r *read) waitForCard(ctx context.Context) error {
	other := map[string]bool{} // readers with a card that is not a Belgian eID
	var trouble troubles
	for time.Now().Before(r.until) {
		readers := r.readers()
		reader, found := nextCard(readers, other)
		if found {
			start := card.AsItIs
			if !r.Plain {
				start = trouble.start()
			}
			err := r.readCard(ctx, reader, start)
			switch {
			case errors.Is(err, card.ErrNotEID):
				other[reader] = true
				continue
			case !errors.Is(err, errCard):
				return err
			}
			if !trouble.another(err, r.Program) {
				return r.finish(ctx, server.ReadFailed, errCard)
			}
		} else {
			trouble = troubles{}
			if r.last == server.Reading { // pulled out in the middle
				return r.finish(ctx, server.ReadFailed, errCard)
			}
			if err := r.show(ctx, stateOf(readers)); err != nil {
				return err
			}
		}
		if err := sleep(ctx, r.Timing.Look); err != nil {
			return err
		}
	}
	switch r.last {
	case server.Reading:
		return r.finish(ctx, server.ReadFailed, errCard)
	case server.NoReader:
		return errNoCard
	}
	return r.finish(ctx, server.NoCard, errNoCard)
}

// troubles are the failed tries with the card that is in the reader now. A card that stays in
// the reader can be silent: another program left it in a strange state, or it lost its power.
type troubles struct {
	since    time.Time
	failures int
}

// start is stronger after each failure: as it is, then a reset, then without power for a moment.
func (t *troubles) start() card.Start { return card.Start(t.failures) }

// another counts a failed try and says whether another one has use. A card that another program
// holds needs no reset, only a moment.
func (t *troubles) another(err error, p *Program) bool {
	if t.since.IsZero() {
		t.since = time.Now()
	}
	if p.Plain || !errors.Is(err, errBusy) {
		t.failures++
	}
	return t.failures < tries && (p.Plain || time.Since(t.since) < p.Timing.Recover)
}

// failed makes one of three errors of what the card or the service said.
func failed(err error) error {
	switch {
	case errors.Is(err, card.ErrNotEID):
		return card.ErrNotEID
	case errors.Is(err, card.ErrBusy):
		return errBusy
	}
	return errCard
}

// readCard reads the card in a reader and sends its files. errCard means: try again.
func (r *read) readCard(ctx context.Context, reader string, start card.Start) error {
	c, err := r.Cards.Connect(reader, start)
	if err != nil {
		return failed(err)
	}
	defer c.Close()
	if err := card.Recognise(c); err != nil {
		return failed(err)
	}
	if err := r.show(ctx, server.Reading); err != nil {
		return err
	}
	files, err := card.Read(ctx, c)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err = failed(err); errors.Is(err, card.ErrNotEID) {
			return errCard // it was one a moment ago
		}
		return err
	}
	defer files.Wipe()
	err = r.retry(ctx, func() error { return r.server.Send(ctx, files) })
	if errors.Is(err, server.ErrUnreachable) {
		return r.finish(ctx, server.ReadFailed, err)
	}
	return err
}

// show reports a state when it changed, and again after a while when it did not. A request
// without an answer is not the end: the next look tries again.
func (r *read) show(ctx context.Context, state server.State) error {
	if state == r.last && time.Since(r.at) < r.Timing.Repeat {
		return nil
	}
	_, err := r.server.Report(ctx, state)
	if errors.Is(err, server.ErrUnreachable) {
		return nil
	}
	if err == nil {
		r.last, r.at = state, time.Now()
	}
	return err
}

// finish reports the last state of this read and returns the reason of the end.
func (r *read) finish(ctx context.Context, state server.State, reason error) error {
	err := r.retry(ctx, func() error {
		_, err := r.server.Report(ctx, state)
		return err
	})
	if errors.Is(err, server.ErrOutdated) {
		return err
	}
	return reason
}

func (r *read) retry(ctx context.Context, request func() error) error {
	for try := 1; ; try++ {
		err := request()
		if !errors.Is(err, server.ErrUnreachable) || try == tries {
			return err
		}
		if err := sleep(ctx, r.Timing.Retry); err != nil {
			return err
		}
	}
}

// readers lists the readers. A system without a smart-card service has none.
func (r *read) readers() []card.Reader {
	readers, err := r.Cards.Readers()
	if err != nil {
		return nil
	}
	return readers
}

func stateOf(readers []card.Reader) server.State {
	if len(readers) == 0 {
		return server.NoReader
	}
	return server.Waiting
}

func nextCard(readers []card.Reader, other map[string]bool) (string, bool) {
	for _, reader := range readers {
		if !reader.HasCard {
			delete(other, reader.Name)
		} else if !other[reader.Name] {
			return reader.Name, true
		}
	}
	return "", false
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
