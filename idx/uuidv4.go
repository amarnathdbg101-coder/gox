package idx

import (
	"crypto/rand"
	"fmt"
	"io"
	"sync/atomic"
	"time"
)

var billCounter uint32

// UUIDv4 generates a fast RFC 4122 Version 4 random UUID string.
func UUIDv4() string {
	var b [16]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		now := time.Now().UnixNano()
		return fmt.Sprintf("%08x-%04x-4%03x-%04x-%012x",
			uint32(now),
			uint16(now>>32),
			uint16(now>>48)&0x0fff,
			0x8000|(uint16(now)&0x3fff),
			now&0xffffffffffff,
		)
	}

	b[6] = (b[6] & 0x0f) | 0x40 // Version 4
	b[8] = (b[8] & 0x3f) | 0x80 // Variant 10

	return formatUUID(b)
}

// BillNo generates a business bill or invoice number string e.g. "BILL-20261229-8912".
func BillNo(prefix string) string {
	if prefix == "" {
		prefix = "BILL"
	}
	now := time.Now()
	dateStr := now.Format("20060102")
	seq := atomic.AddUint32(&billCounter, 1) % 10000
	return fmt.Sprintf("%s-%s-%04d", prefix, dateStr, seq)
}
