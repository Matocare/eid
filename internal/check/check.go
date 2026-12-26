// Package check reads the card in the reader a few times and says what each step gave. A person
// starts it in a terminal to find out why a reader or a card gives trouble.
//
// It does the same read as the program, but its requests go nowhere. It says the name of a step,
// its time and a code. It never says a byte of a file, or how long a file is.
package check

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/matocare/eid/internal/app"
	"github.com/matocare/eid/internal/card"
	"github.com/matocare/eid/internal/local"
	"github.com/matocare/eid/internal/ui"
	"github.com/matocare/eid/internal/version"
)

const (
	rounds   = 5
	practice = "check"
	// A link in the right form with a key of zeros.
	link = "matocare-eid:read?h=dev&k=00000000-0000-0000-0000-000000000000." +
		"00000000-0000-0000-0000-000000000000.0000000000000000000000000000000000000000000"
)

// Check is one check.
type Check struct {
	Cards  card.Service
	Plain  bool // without the recovery of a card that gives trouble
	Out    io.Writer
	Timing app.Timing
	Pause  time.Duration // between two reads
}

// Run says whether every read was good.
func (c Check) Run(ctx context.Context) bool {
	dir, err := os.MkdirTemp("", "matocare-eid-check-")
	if err != nil {
		fmt.Fprintln(c.Out, "There is no place for temporary files.")
		return false
	}
	defer os.RemoveAll(dir)
	// The practice is a made-up one in a directory that is gone after this check.
	if local.Allow(dir, "dev", practice) != nil {
		fmt.Fprintln(c.Out, "There is no place for temporary files.")
		return false
	}

	mode := "with recovery"
	if c.Plain {
		mode = "without recovery"
	}
	fmt.Fprintf(c.Out, "MatoCare eID %s, %s %s, %s\n", version.String(), runtime.GOOS, runtime.GOARCH, mode)
	fmt.Fprintf(c.Out, "This reads the card %d times, with %d seconds between two reads. Leave the card in the reader.\n",
		rounds, int(c.Pause.Seconds()))
	fmt.Fprintln(c.Out, "Nothing of the card is sent, shown or kept.")
	good := 0
	for round := 1; round <= rounds; round++ {
		if round > 1 {
			time.Sleep(c.Pause)
		}
		fmt.Fprintf(c.Out, "\nRead %d\n", round)
		t := &trace{Service: c.Cards, out: c.Out}
		program := app.Program{
			Cards: t, Windows: nobody{}, Transport: t, Dir: dir, Timing: c.Timing, Plain: c.Plain,
		}
		began := time.Now()
		err := program.Run(ctx, link)
		if err == nil {
			good++
			t.coarse("Good", began, "")
			continue
		}
		t.coarse("Failed", began, err.Error())
		if !t.connected {
			fmt.Fprintln(c.Out, "\nConnect a reader, put an eID in it and start the check again.")
			return false
		}
	}
	fmt.Fprintf(c.Out, "\nGood reads: %d of %d\n", good, rounds)
	return good == rounds
}

// nobody sees the windows of a check.
type nobody struct{}

func (nobody) Ask(context.Context, string, string) bool { return false }
func (nobody) Tell(context.Context, string, ui.Message) {}

// trace stands between a read and the smart-card service, and in the place of the server.
type trace struct {
	card.Service
	out       io.Writer
	readers   string
	connected bool
}

func (t *trace) line(step string, began time.Time, result string) {
	t.write(step, time.Since(began).Round(10*time.Millisecond), result)
}

// coarse is for a step that takes longer when the files are longer: an exact time would tell
// something about the card.
func (t *trace) coarse(step string, began time.Time, result string) {
	t.write(step, time.Since(began).Round(500*time.Millisecond), result)
}

func (t *trace) write(step string, took time.Duration, result string) {
	fmt.Fprintln(t.out, strings.TrimRight(fmt.Sprintf("  %-24s %6d ms  %s", step, took.Milliseconds(), result), " "))
}

func resultOf(err error) string {
	if err != nil {
		return err.Error()
	}
	return "ok"
}

// RoundTrip answers as the server does. It does not look at the files.
func (t *trace) RoundTrip(request *http.Request) (*http.Response, error) {
	defer request.Body.Close()
	answer := &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{}, Request: request, Body: http.NoBody}
	if strings.HasSuffix(request.URL.Path, "/state") {
		var sent struct{ State string }
		if err := json.NewDecoder(request.Body).Decode(&sent); err != nil {
			return nil, err
		}
		fmt.Fprintf(t.out, "  state: %s\n", sent.State)
		answer.StatusCode = http.StatusOK
		answer.Body = io.NopCloser(strings.NewReader(`{"practice":{"id":"` + practice + `"}}`))
	}
	return answer, nil
}

func (t *trace) Readers() ([]card.Reader, error) {
	began := time.Now()
	readers, err := t.Service.Readers()
	cards := 0
	for _, reader := range readers {
		if reader.HasCard {
			cards++
		}
	}
	now := fmt.Sprintf("%s, readers: %d, cards: %d", resultOf(err), len(readers), cards)
	if now != t.readers { // the program looks many times
		t.readers = now
		t.line("look at the readers", began, now)
	}
	return readers, err
}

func (t *trace) Connect(reader string, start card.Start) (card.Card, error) {
	t.connected = true
	step := map[card.Start]string{
		card.AsItIs: "connect", card.Reset: "connect with a reset", card.PowerOff: "connect with power off",
	}[start]
	began := time.Now()
	c, err := t.Service.Connect(reader, start)
	if err != nil {
		t.line(step, began, err.Error())
		return nil, err
	}
	result := "ok"
	if speaks, ok := c.(interface{ Protocol() int }); ok {
		result = fmt.Sprintf("ok, protocol T=%d", speaks.Protocol())
	}
	t.line(step, began, result)
	return &tracedCard{Card: c, trace: t}, nil
}

// In the order in which package card reads them.
var files = []string{
	"identity", "identity signature", "address", "address signature", "photo", "certificate",
}

type tracedCard struct {
	card.Card
	trace  *trace
	began  time.Time // of the step that is going on; zero: none
	file   int       // 0: the application; 1 to 6: a file
	result string
}

func (c *tracedCard) Begin() error {
	began := time.Now()
	err := c.Card.Begin()
	c.trace.line("begin", began, resultOf(err))
	return err
}

func (c *tracedCard) End() {
	c.finish()
	began := time.Now()
	c.Card.End()
	c.trace.line("end", began, "")
}

func (c *tracedCard) Close() {
	began := time.Now()
	c.Card.Close()
	c.trace.line("close", began, "")
}

func (c *tracedCard) Transmit(command []byte) ([]byte, error) {
	const selectFile, byName, mainFile = 0xA4, 0x04, 0x3F
	switch {
	case command[1] == selectFile && command[2] == byName:
		c.finish()
		c.file, c.began = 0, time.Now()
	case command[1] == selectFile && command[5] == mainFile:
		if c.file == 0 {
			c.finish()
			c.began = time.Now()
		}
		c.file++
	}
	answer, err := c.Card.Transmit(command)
	c.result = statusOf(answer)
	if err != nil {
		c.result = err.Error()
	}
	return answer, err
}

// finish says how the application or the files went. The six files are one step, because the time
// of one file would tell how long it is. Only a failure says which file it was.
func (c *tracedCard) finish() {
	if c.began.IsZero() {
		return
	}
	step, say := "select the application", c.trace.line
	if c.file > 0 {
		say = c.trace.coarse
		step = "read the six files"
		if c.file < len(files) || c.result != fine {
			step = "read: " + files[min(c.file, len(files))-1]
		}
	}
	say(step, c.began, c.result)
	c.began = time.Time{}
}

const fine = "ok"

// statusOf gives the status word of an answer. The second half of 61xx and 6Cxx is a length, and
// the three ways in which a file ends depend on its length, so they are not told apart.
func statusOf(answer []byte) string {
	n := len(answer)
	if n < 2 {
		return "no status"
	}
	switch status := int(answer[n-2])<<8 | int(answer[n-1]); {
	case status == 0x9000, status == 0x6B00, status == 0x6282:
		return fine
	case status>>8 == 0x61, status>>8 == 0x6C:
		return fmt.Sprintf("status %02Xxx", status>>8)
	default:
		return fmt.Sprintf("status %04X", status)
	}
}
