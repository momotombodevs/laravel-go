package clockwork

import (
	"crypto/rand"
	"fmt"
	"time"
)

const (
	idMillisLength = 13
	idRandomLength = 26
	idLength       = idMillisLength + 1 + idRandomLength
)

// newID returns the start time in milliseconds, so ids sort by when their
// requests started, then 26 random base32 characters, so ids can't be
// guessed: 1796630400000-K7Q2M4X6Z3B5N7P2R4T6V3W5Y2.
func newID(started time.Time) string {
	return fmt.Sprintf("%0*d-%s", idMillisLength, max(started.UnixMilli(), 0), rand.Text()[:idRandomLength])
}

func validID(text string) bool {
	if len(text) != idLength || text[idMillisLength] != '-' {
		return false
	}
	for i := range idMillisLength {
		if text[i] < '0' || text[i] > '9' {
			return false
		}
	}
	for _, c := range []byte(text[idMillisLength+1:]) {
		if (c < 'A' || c > 'Z') && (c < '2' || c > '7') {
			return false
		}
	}

	return true
}
