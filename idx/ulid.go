package idx

import (
	"crypto/rand"
	"errors"
	"io"
	"time"
)

const crockfordAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// ULID generates a 26-character Crockford Base32 lexicographically sortable identifier.
// Formatted as: 10 chars (48-bit timestamp) + 16 chars (80-bit entropy).
func ULID() string {
	var b [16]byte
	now := uint64(time.Now().UnixMilli())

	// 48-bit timestamp
	b[0] = byte(now >> 40)
	b[1] = byte(now >> 32)
	b[2] = byte(now >> 24)
	b[3] = byte(now >> 16)
	b[4] = byte(now >> 8)
	b[5] = byte(now)

	// 80-bit random entropy
	_, _ = io.ReadFull(rand.Reader, b[6:])

	return encodeULID(b)
}

// ExtractULIDTime extracts embedded creation time from a 26-char ULID string.
func ExtractULIDTime(ulidStr string) (time.Time, error) {
	if len(ulidStr) != 26 {
		return time.Time{}, errors.New("idx: invalid ULID length")
	}

	// Decode 10-char timestamp (48-bit)
	var ms uint64
	for i := 0; i < 10; i++ {
		ch := ulidStr[i]
		val := uint64(decCrockford(ch))
		if val == 0xFF {
			return time.Time{}, errors.New("idx: invalid ULID character")
		}
		ms = (ms << 5) | val
	}

	return time.UnixMilli(int64(ms)).UTC(), nil
}

func encodeULID(b [16]byte) string {
	var dst [26]byte

	// Timestamp (48-bit / 10 chars)
	dst[0] = crockfordAlphabet[(b[0]&0xE0)>>5]
	dst[1] = crockfordAlphabet[(b[0]&0x1F)]
	dst[2] = crockfordAlphabet[(b[1]&0xF8)>>3]
	dst[3] = crockfordAlphabet[((b[1]&0x07)<<2)|((b[2]&0xC0)>>6)]
	dst[4] = crockfordAlphabet[(b[2]&0x3E)>>1]
	dst[5] = crockfordAlphabet[((b[2]&0x01)<<4)|((b[3]&0xF0)>>4)]
	dst[6] = crockfordAlphabet[((b[3]&0x0F)<<1)|((b[4]&0x80)>>7)]
	dst[7] = crockfordAlphabet[(b[4]&0x7C)>>2]
	dst[8] = crockfordAlphabet[((b[4]&0x03)<<3)|((b[5]&0xE0)>>5)]
	dst[9] = crockfordAlphabet[(b[5]&0x1F)]

	// Entropy (80-bit / 16 chars)
	dst[10] = crockfordAlphabet[(b[6]&0xF8)>>3]
	dst[11] = crockfordAlphabet[((b[6]&0x07)<<2)|((b[7]&0xC0)>>6)]
	dst[12] = crockfordAlphabet[(b[7]&0x3E)>>1]
	dst[13] = crockfordAlphabet[((b[7]&0x01)<<4)|((b[8]&0xF0)>>4)]
	dst[14] = crockfordAlphabet[((b[8]&0x0F)<<1)|((b[9]&0x80)>>7)]
	dst[15] = crockfordAlphabet[(b[9]&0x7C)>>2]
	dst[16] = crockfordAlphabet[((b[9]&0x03)<<3)|((b[10]&0xE0)>>5)]
	dst[17] = crockfordAlphabet[(b[10]&0x1F)]
	dst[18] = crockfordAlphabet[(b[11]&0xF8)>>3]
	dst[19] = crockfordAlphabet[((b[11]&0x07)<<2)|((b[12]&0xC0)>>6)]
	dst[20] = crockfordAlphabet[(b[12]&0x3E)>>1]
	dst[21] = crockfordAlphabet[((b[12]&0x01)<<4)|((b[13]&0xF0)>>4)]
	dst[22] = crockfordAlphabet[((b[13]&0x0F)<<1)|((b[14]&0x80)>>7)]
	dst[23] = crockfordAlphabet[(b[14]&0x7C)>>2]
	dst[24] = crockfordAlphabet[((b[14]&0x03)<<3)|((b[15]&0xE0)>>5)]
	dst[25] = crockfordAlphabet[(b[15]&0x1F)]

	return string(dst[:])
}

func decCrockford(c byte) byte {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'A' && c <= 'H':
		return c - 'A' + 10
	case c >= 'a' && c <= 'h':
		return c - 'a' + 10
	case c == 'J' || c == 'j':
		return 18
	case c == 'K' || c == 'k':
		return 19
	case c == 'M' || c == 'm':
		return 20
	case c == 'N' || c == 'n':
		return 21
	case c >= 'P' && c <= 'T':
		return c - 'P' + 22
	case c >= 'p' && c <= 't':
		return c - 'p' + 22
	case c >= 'V' && c <= 'Z':
		return c - 'V' + 27
	case c >= 'v' && c <= 'z':
		return c - 'v' + 27
	default:
		return 0xFF
	}
}
