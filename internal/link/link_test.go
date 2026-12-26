package link

import (
	"strings"
	"testing"
)

const (
	id     = "00000000-0000-4000-8000-000000000001"
	secret = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA_-"
	key    = id + "." + id + "." + secret
)

func TestParseTakesTheTwoServers(t *testing.T) {
	for host, url := range map[string]string{"app": "https://app.matocare.be", "dev": "https://dev.matocare.be"} {
		got, err := Parse("matocare-eid:read?h=" + host + "&k=" + key)
		if err != nil || got.URL != url || got.Host != host || string(got.Key) != key {
			t.Errorf("%s: got %q %q, %v", host, got.Host, got.URL, err)
		}
	}
}

func TestParseRefusesEveryOtherLink(t *testing.T) {
	for name, raw := range map[string]string{
		"empty":                   "",
		"no query":                "matocare-eid:read",
		"another scheme":          "https://app.matocare.be/read?h=app&k=" + key,
		"another command":         "matocare-eid:sign?h=app&k=" + key,
		"a path with slashes":     "matocare-eid://read?h=app&k=" + key,
		"another host":            "matocare-eid:read?h=evil.example&k=" + key,
		"an address as host":      "matocare-eid:read?h=https://evil.example&k=" + key,
		"no host":                 "matocare-eid:read?k=" + key,
		"empty host":              "matocare-eid:read?h=&k=" + key,
		"no key":                  "matocare-eid:read?h=app",
		"a second host":           "matocare-eid:read?h=app&h=dev&k=" + key,
		"a second key":            "matocare-eid:read?h=app&k=" + key + "&k=" + key,
		"another field":           "matocare-eid:read?h=app&k=" + key + "&x=1",
		"a fragment":              "matocare-eid:read?h=app&k=" + key + "#x",
		"a line break":            "matocare-eid:read?h=app&k=" + key + "\n",
		"an escaped key":          "matocare-eid:read?h=app&k=" + strings.Replace(key, ".", "%2E", 1),
		"a short secret":          "matocare-eid:read?h=app&k=" + key[:len(key)-1],
		"a long secret":           "matocare-eid:read?h=app&k=" + key + "A",
		"a sign not in base64url": "matocare-eid:read?h=app&k=" + key[:len(key)-1] + "+",
		"one id":                  "matocare-eid:read?h=app&k=" + id + "." + secret,
		"an id that is no id":     "matocare-eid:read?h=app&k=x" + key[1:],
	} {
		if got, err := Parse(raw); err == nil || got.Key != nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
