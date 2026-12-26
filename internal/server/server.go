// Package server talks to the MatoCare server: it reports the state of a read and sends the
// card's files. Its errors never hold the key or a part of a card.
package server

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/matocare/eid/internal/card"
	"github.com/matocare/eid/internal/version"
)

// State is what the page shows while the program works.
type State string

// The states that the server knows.
const (
	NoReader   State = "noReader"
	Waiting    State = "waiting"
	Reading    State = "reading"
	NoCard     State = "noCard"
	ReadFailed State = "readFailed"
)

var (
	// ErrGone: the read is cancelled, used or too old.
	ErrGone = errors.New("this read has ended")
	// ErrOutdated: the server needs a newer version of this program.
	ErrOutdated = errors.New("a new version is needed")
	// ErrRefused: the server got the request and does not accept it. Another try does not help.
	ErrRefused = errors.New("the server refused the request")
	// ErrUnreachable: no answer, or a fault in the server. Another try can help.
	ErrUnreachable = errors.New("the server gave no answer")
)

// Answer is what the server says about a read.
type Answer struct {
	Practice struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"practice"`
	Locale string `json:"locale"`
}

// Client is the connection for one read.
type Client struct {
	url  string
	key  []byte
	http *http.Client
}

// Transport checks the server's certificate with the certificates of the operating system.
func Transport() http.RoundTripper {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	return transport
}

// New makes a client for the server at url. The caller overwrites the key after use.
func New(url string, key []byte, transport http.RoundTripper) *Client {
	return &Client{url: url, key: key, http: &http.Client{
		Transport: transport,
		Timeout:   20 * time.Second,
		// The key goes to this server only, so a redirect is not followed.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Report tells the server the state of the read.
func (c *Client) Report(ctx context.Context, state State) (Answer, error) {
	var answer Answer
	response, err := c.post(ctx, "/api/eid/program/state", []byte(`{"state":"`+string(state)+`"}`))
	if err != nil {
		return answer, err
	}
	defer response.Body.Close()
	err = check(response)
	// A 426 can hold the locale too; without it the locale stays empty.
	parsed := json.NewDecoder(io.LimitReader(response.Body, 1<<16)).Decode(&answer)
	if err == nil && parsed != nil {
		return Answer{}, ErrUnreachable
	}
	return answer, err
}

// Send sends the six files.
func (c *Client) Send(ctx context.Context, files *card.Files) error {
	response, err := c.post(ctx, "/api/eid/program/card", encode(files))
	if err != nil {
		return err
	}
	defer response.Body.Close()
	return check(response)
}

func (c *Client) post(ctx context.Context, path string, body []byte) (*http.Response, error) {
	content := &wipedBody{data: body}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+path, content)
	if err != nil {
		content.Close()
		return nil, ErrRefused
	}
	request.ContentLength = int64(len(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+string(c.key))
	request.Header.Set("x-matocare-eid", version.String())
	response, err := c.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrUnreachable
	}
	return response, nil
}

func check(response *http.Response) error {
	switch code := response.StatusCode; {
	case code == http.StatusOK || code == http.StatusNoContent:
		return nil
	case code == http.StatusGone:
		return ErrGone
	case code == http.StatusUpgradeRequired:
		return ErrOutdated
	case code >= 500 || code == http.StatusTooManyRequests:
		return ErrUnreachable
	}
	return ErrRefused
}

// encode writes the JSON by hand into one slice, because the standard encoder leaves copies of the
// card in memory. Base64 and these names need no escape characters.
func encode(files *card.Files) []byte {
	fields := []struct {
		name string
		file []byte
	}{
		{"identity", files.Identity},
		{"identitySignature", files.IdentitySignature},
		{"address", files.Address},
		{"addressSignature", files.AddressSignature},
		{"photo", files.Photo},
		{"nationalRegisterCertificate", files.Certificate},
	}
	size := 2
	for _, f := range fields {
		size += len(f.name) + len(`"":"",`) + base64.StdEncoding.EncodedLen(len(f.file))
	}
	body := append(make([]byte, 0, size), '{')
	for i, f := range fields {
		if i > 0 {
			body = append(body, ',')
		}
		body = append(body, '"')
		body = append(body, f.name...)
		body = append(body, `":"`...)
		body = base64.StdEncoding.AppendEncode(body, f.file)
		body = append(body, '"')
	}
	return append(body, '}')
}

// wipedBody overwrites the request's content when the HTTP client is finished with it. The client
// can close it from another goroutine, also after the answer came.
type wipedBody struct {
	mu   sync.Mutex
	data []byte
	at   int
}

func (b *wipedBody) Read(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.at == len(b.data) {
		return 0, io.EOF
	}
	n := copy(p, b.data[b.at:])
	b.at += n
	return n, nil
}

func (b *wipedBody) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	clear(b.data)
	b.data, b.at = nil, 0
	return nil
}
