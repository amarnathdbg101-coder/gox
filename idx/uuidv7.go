package idx

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"sync/atomic"
	"time"
)

var (
	ErrInvalidUUID = errors.New("idx: invalid UUID format")
	lastMs         uint64
	seqCounter     uint32
)

// UUIDv7 generates a 128-bit time-ordered UUIDv7 string (RFC 9562).
// Time-ordered in the upper 48-bits (Unix millisecond epoch) for B-Tree index efficiency
// with zero database fragmentation.
func UUIDv7() string {
	var b [16]byte
	now := uint64(time.Now().UnixMilli())

	// 48-bit timestamp
	b[0] = byte(now >> 40)
	b[1] = byte(now >> 32)
	b[2] = byte(now >> 24)
	b[3] = byte(now >> 16)
	b[4] = byte(now >> 8)
	b[5] = byte(now)

	// Random 10 bytes for version, variant, and randomness
	if _, err := io.ReadFull(rand.Reader, b[6:]); err != nil {
		// Fallback to atomic sequence on entropy error
		seq := atomic.AddUint32(&seqCounter, 1)
		b[6] = byte(seq >> 24)
		b[7] = byte(seq >> 16)
		b[8] = byte(seq >> 8)
		b[9] = byte(seq)
	}

	// Set version 7 (0b0111) in byte 6
	b[6] = (b[6] & 0x0f) | 0x70
	// Set RFC 4122 variant (0b10) in byte 8
	b[8] = (b[8] & 0x3f) | 0x80

	return formatUUID(b)
}

// ExtractUUIDv7Time extracts the embedded creation time from a UUIDv7 string.
func ExtractUUIDv7Time(uuidStr string) (time.Time, error) {
	b, err := parseUUIDBytes(uuidStr)
	if err != nil {
		return time.Time{}, err
	}
	if (b[6] >> 4) != 7 {
		return time.Time{}, errors.New("idx: not a UUIDv7")
	}

	ms := uint64(b[0])<<40 |
		uint64(b[1])<<32 |
		uint64(b[2])<<24 |
		uint64(b[3])<<16 |
		uint64(b[4])<<8 |
		uint64(b[5])

	return time.UnixMilli(int64(ms)).UTC(), nil
}

func formatUUID(b [16]byte) string {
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

func parseUUIDBytes(s string) ([16]byte, error) {
	var b [16]byte
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return b, ErrInvalidUUID
	}

	src := []byte(s)
	n1, err1 := hex.Decode(b[0:4], src[0:8])
	n2, err2 := hex.Decode(b[4:6], src[9:13])
	n3, err3 := hex.Decode(b[6:8], src[14:18])
	n4, err4 := hex.Decode(b[8:10], src[19:23])
	n5, err5 := hex.Decode(b[10:16], src[24:36])

	if err1 != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil ||
		n1 != 4 || n2 != 2 || n3 != 2 || n4 != 2 || n5 != 6 {
		return b, ErrInvalidUUID
	}
	return b, nil
}
