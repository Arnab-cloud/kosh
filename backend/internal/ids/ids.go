// Package ids generates and validates note identifiers.
//
// The backend generates UUIDv7 identifiers (RFC 9562): a 48-bit Unix
// millisecond timestamp followed by random bits, so ids sort roughly by
// creation time and keep the primary-key index insert-friendly.
package ids

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

// NewV7 returns a new UUIDv7 in canonical lowercase 8-4-4-4-12 form.
func NewV7() (string, error) {
	return NewV7At(time.Now())
}

// NewV7At returns a UUIDv7 whose timestamp is t. Exposed for tests.
func NewV7At(t time.Time) (string, error) {
	var b [16]byte

	ms := uint64(t.UnixMilli())
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)

	if _, err := rand.Read(b[6:]); err != nil {
		return "", fmt.Errorf("generate uuidv7: %w", err)
	}

	b[6] = (b[6] & 0x0f) | 0x70 // version 7
	b[8] = (b[8] & 0x3f) | 0x80 // RFC 4122/9562 variant

	return format(b), nil
}

// Parse validates s as a UUID in canonical 8-4-4-4-12 form (any version) and
// returns it lowercased. The boolean is false when s is not a valid UUID.
func Parse(s string) (string, bool) {
	if len(s) != 36 {
		return "", false
	}
	out := make([]byte, 36)
	for i := 0; i < 36; i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return "", false
			}
			out[i] = '-'
		default:
			switch {
			case c >= '0' && c <= '9', c >= 'a' && c <= 'f':
				out[i] = c
			case c >= 'A' && c <= 'F':
				out[i] = c + ('a' - 'A')
			default:
				return "", false
			}
		}
	}
	return string(out), true
}

func format(b [16]byte) string {
	var buf [36]byte
	hex.Encode(buf[0:8], b[0:4])
	buf[8] = '-'
	hex.Encode(buf[9:13], b[4:6])
	buf[13] = '-'
	hex.Encode(buf[14:18], b[6:8])
	buf[18] = '-'
	hex.Encode(buf[19:23], b[8:10])
	buf[23] = '-'
	hex.Encode(buf[24:36], b[10:16])
	return string(buf[:])
}
