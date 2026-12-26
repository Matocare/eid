package ui

import (
	"strings"
	"testing"
)

func TestQuestionCleansTheName(t *testing.T) {
	const lineSeparator, rightToLeft, zeroWidth = rune(0x2028), rune(0x202E), rune(0x200B)
	nasty := " A\r\n\tB\x00\x1b" + string(lineSeparator) + "C" + string(rightToLeft) + string(zeroWidth) + " "
	for name, c := range map[string]struct{ locale, practice, want string }{
		"dutch":              {"nl", "Praktijk Test", "Mag Praktijk Test eID-kaarten lezen op deze computer?"},
		"unknown language":   {"de", "Praktijk Test", "Mag Praktijk Test eID-kaarten lezen op deze computer?"},
		"french of belgium":  {"fr-BE", "Cabinet Test", "Autoriser Cabinet Test à lire des cartes eID sur cet ordinateur ?"},
		"control characters": {"en", nasty, "Allow A B C to read eID cards on this computer?"},
		"a name with a verb": {"en", "%s%d", "Allow %s%d to read eID cards on this computer?"},
		"no name":            {"en", "\n", "Allow a practice without a name to read eID cards on this computer?"},
		"a long name": {"en", strings.Repeat("é", 500),
			"Allow " + strings.Repeat("é", 59) + "… to read eID cards on this computer?"},
	} {
		if got := Question(c.locale, c.practice); got != c.want {
			t.Errorf("%s: got %q", name, got)
		}
	}
}
