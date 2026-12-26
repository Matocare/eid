// Package link reads the link that starts the program. The link is untrusted: any web page can
// open one. It chooses one of two servers by a short name and can never give an address.
package link

import (
	"errors"
	"regexp"
	"strings"
)

// Scheme is the link's scheme, registered with the operating system.
const Scheme = "matocare-eid"

// The only two servers that this program talks to.
const (
	appURL = "https://app.matocare.be"
	devURL = "https://dev.matocare.be"
)

// ErrBad is the one answer for every link that is not exactly right. It does not repeat the link,
// because the link holds a key.
var ErrBad = errors.New("not a valid link")

const uuid = "[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}"

var keyForm = regexp.MustCompile("^" + uuid + "[.]" + uuid + "[.][A-Za-z0-9_-]{43}$")

// Link is a checked link.
type Link struct {
	Host string // "app" or "dev"
	URL  string // the address of that server
	Key  []byte // the key of one read; the caller overwrites it after use
}

// Parse accepts matocare-eid:read?h=<app|dev>&k=<key> and nothing else: no other field, no field
// twice, no escaped characters.
func Parse(raw string) (Link, error) {
	query, ok := strings.CutPrefix(raw, Scheme+":read?")
	if !ok {
		return Link{}, ErrBad
	}
	first, second, ok := strings.Cut(query, "&")
	if !ok {
		return Link{}, ErrBad
	}
	if strings.HasPrefix(first, "k=") {
		first, second = second, first
	}
	host, okHost := strings.CutPrefix(first, "h=")
	key, okKey := strings.CutPrefix(second, "k=")
	// The form of the key has no "&" and no "=", so a third field or a second k fails here.
	if !okHost || !okKey || !keyForm.MatchString(key) {
		return Link{}, ErrBad
	}
	switch host {
	case "app":
		return Link{Host: host, URL: appURL, Key: []byte(key)}, nil
	case "dev":
		return Link{Host: host, URL: devURL, Key: []byte(key)}, nil
	}
	return Link{}, ErrBad
}
