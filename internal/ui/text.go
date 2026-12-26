// Package ui holds the few native windows of the program and their texts.
package ui

import (
	"context"
	"strings"
	"unicode"
)

// Message is a text that needs no answer.
type Message int

// The messages.
const (
	Installed Message = iota
	Move              // to the Applications folder of macOS
	NotInstalled
	Outdated
	NoAnswer
)

type texts struct {
	question, yes, no string // %s in the question is the name of the practice
	unknown           string // when the server gives no name
	messages          map[Message]string
}

var languages = map[string]texts{
	"nl": {
		question: "Mag %s eID-kaarten lezen op deze computer?",
		yes:      "Toestaan",
		no:       "Niet toestaan",
		unknown:  "een praktijk zonder naam",
		messages: map[Message]string{
			Installed:    "MatoCare eID is geïnstalleerd. Ga terug naar MatoCare en lees de kaart.",
			Move:         "Verplaats MatoCare eID naar de map Apps en open het daar opnieuw.",
			NotInstalled: "MatoCare eID is niet geïnstalleerd. Probeer het opnieuw.",
			Outdated:     "Installeer de nieuwe versie van MatoCare eID om kaarten te lezen.",
			NoAnswer:     "MatoCare antwoordt niet. Probeer het opnieuw.",
		},
	},
	"fr": {
		question: "Autoriser %s à lire des cartes eID sur cet ordinateur ?",
		yes:      "Autoriser",
		no:       "Ne pas autoriser",
		unknown:  "un cabinet sans nom",
		messages: map[Message]string{
			Installed:    "MatoCare eID est installé. Retournez dans MatoCare et lisez la carte.",
			Move:         "Placez MatoCare eID dans le dossier Applications et rouvrez-le.",
			NotInstalled: "MatoCare eID n'est pas installé. Réessayez.",
			Outdated:     "Installez la nouvelle version de MatoCare eID pour lire des cartes.",
			NoAnswer:     "MatoCare ne répond pas. Réessayez.",
		},
	},
	"en": {
		question: "Allow %s to read eID cards on this computer?",
		yes:      "Allow",
		no:       "Don't allow",
		unknown:  "a practice without a name",
		messages: map[Message]string{
			Installed:    "MatoCare eID is installed. Go back to MatoCare and read the card.",
			Move:         "Move MatoCare eID to the Applications folder and open it again.",
			NotInstalled: "MatoCare eID is not installed. Try again.",
			Outdated:     "Install the new version of MatoCare eID to read cards.",
			NoAnswer:     "MatoCare does not answer. Try again.",
		},
	},
}

// in gives the texts of a locale such as fr or fr-BE; Dutch when it is not known.
func in(locale string) texts {
	language, _, _ := strings.Cut(strings.ReplaceAll(strings.ToLower(locale), "_", "-"), "-")
	if found, ok := languages[language]; ok {
		return found
	}
	return languages["nl"]
}

const longestName = 60

// Question is the text that asks whether a practice may read cards on this computer.
//
// Anyone with an account chooses the name of their practice. So it is made short, on one line, and
// without the invisible characters that can turn or hide the rest of the text.
func Question(locale, practice string) string {
	visible := strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case !unicode.IsPrint(r):
			return -1
		}
		return r
	}, strings.ToValidUTF8(practice, ""))
	name := []rune(strings.Join(strings.Fields(visible), " "))
	t := in(locale)
	if len(name) == 0 {
		name = []rune(t.unknown)
	}
	if len(name) > longestName {
		name = append(name[:longestName-1:longestName-1], '…')
	}
	return strings.Replace(t.question, "%s", string(name), 1)
}

const title = "MatoCare eID"

// Native shows the windows of the operating system.
type Native struct{}

// Ask asks whether a practice may read cards here. Only a click on the yes button is a yes: a
// closed window, a fault or the end of ctx is a no.
func (Native) Ask(ctx context.Context, locale, practice string) bool {
	t := in(locale)
	return show(ctx, Question(locale, practice), t.yes, t.no)
}

// Tell shows a message until the person closes it or ctx ends.
func (Native) Tell(ctx context.Context, locale string, message Message) {
	show(ctx, in(locale).messages[message], "OK", "")
}
