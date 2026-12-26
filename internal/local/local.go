// Package local keeps the two small files of this program on the computer: the practices that may
// read cards here, and a mark of the newest read. Neither holds a name, a key or a part of a card.
package local

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"time"
)

// Dir is the user's own directory for this program. On Windows it is the one that does not travel
// to other computers, because a practice is allowed on one computer.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if runtime.GOOS == "windows" {
		base, err = os.UserCacheDir()
	}
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "MatoCare eID"), nil
}

var idForm = regexp.MustCompile("^[0-9A-Za-z-]{1,64}$")

// ValidID says whether an id from the server can be kept.
func ValidID(id string) bool { return idForm.MatchString(id) }

func allowedFile(dir string) string { return filepath.Join(dir, "allowed.json") }

// load reads the practices per server. A file that is missing or damaged allows nobody.
func load(dir string) map[string][]string {
	allowed := map[string][]string{}
	content, err := os.ReadFile(allowedFile(dir))
	if err != nil || json.Unmarshal(content, &allowed) != nil || allowed == nil {
		return map[string][]string{}
	}
	return allowed
}

// Allowed says whether the person allowed this practice of this server on this computer.
func Allowed(dir, host, practice string) bool {
	return slices.Contains(load(dir)[host], practice)
}

// Allow keeps the person's yes.
func Allow(dir, host, practice string) error {
	allowed := load(dir)
	allowed[host] = append(allowed[host], practice)
	content, err := json.Marshal(allowed)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// First a new file and then its name, so that a stop halfway leaves the old list.
	temporary := allowedFile(dir) + ".new"
	if err := os.WriteFile(temporary, content, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, allowedFile(dir))
}

// Newest ends the reads that started earlier, also in another process, and returns a context that
// ends when a later read starts. Each read writes a random mark in one file and looks whether its
// mark is still there.
func Newest(ctx context.Context, dir string, look time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	mark := rand.Text()
	file := filepath.Join(dir, "newest-read")
	if os.MkdirAll(dir, 0o700) != nil || os.WriteFile(file, []byte(mark), 0o600) != nil {
		return ctx, cancel // without the file, the server still accepts each key only once
	}
	go func() {
		defer cancel()
		ticker := time.NewTicker(look)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			// Another length is a file that a newer read is writing now: look again later.
			now, err := os.ReadFile(file)
			if err == nil && len(now) == len(mark) && string(now) != mark {
				return
			}
		}
	}()
	return ctx, cancel
}
