package pcsc

import "testing"

// It needs no reader. On Windows and macOS it shows that the calls to the system are well formed.
func TestReadersDoesNotCrash(t *testing.T) {
	readers, err := Service{}.Readers()
	t.Logf("%d readers, error: %v", len(readers), err)
}
