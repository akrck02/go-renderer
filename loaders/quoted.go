package loaders

import (
	"unicode/utf8"

	"github.com/akrck02/go-renderer/failure"
)

// largestQuotedBytes is the most an error of the loader quotes of one text, in bytes: a name in a
// file (a picture's, an extension's, an accessor's type) can be megabytes long, and a person
// needs only enough of it to find it.
const largestQuotedBytes = 200

// wrap makes every error of the loader, as failure.Wrap does, with what it quotes cut to
// largestQuotedBytes: its details and the text of the error underneath, which still unwraps to
// that error, so errors.Is and errors.As reach it as before. The loader makes its errors here,
// so no message forgets the bound; only LoadModel, the author's, refuses with a fixed text of its
// own.
func wrap(code *failure.Code, details string, cause error) error {
	if cause != nil && len(cause.Error()) > largestQuotedBytes {
		cause = shortenedCause{cause}
	}
	return failure.Wrap(code, shortened(details), cause)
}

// shortenedCause is an error whose text is cut to largestQuotedBytes.
type shortenedCause struct{ error }

func (cause shortenedCause) Error() string { return shortened(cause.error.Error()) }
func (cause shortenedCause) Unwrap() error { return cause.error }

// shortened is a text cut to largestQuotedBytes, with "…" where it was cut. The cut steps back
// to the start of the character it falls in, at most utf8.UTFMax-1 bytes; where none starts that
// close, the bytes are no characters and are cut where they are, so nothing before is lost.
func shortened(text string) string {
	if len(text) <= largestQuotedBytes {
		return text
	}
	for back := range utf8.UTFMax {
		if utf8.RuneStart(text[largestQuotedBytes-back]) {
			return text[:largestQuotedBytes-back] + "…"
		}
	}
	return text[:largestQuotedBytes] + "…"
}
