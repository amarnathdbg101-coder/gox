package idx_test

import (
	"strings"
	"testing"
	"time"

	"github.com/amarnathdbg101-coder/gox/idx"
)

func TestUUIDv7(t *testing.T) {
	id1 := idx.UUIDv7()
	id2 := idx.UUIDv7()

	if len(id1) != 36 {
		t.Fatalf("expected UUIDv7 length 36, got %d", len(id1))
	}
	if id1[14] != '7' {
		t.Fatalf("expected version 7 char at index 14, got %c", id1[14])
	}
	if id1 == id2 {
		t.Fatalf("expected unique UUIDs, got collision: %s", id1)
	}

	ts, err := idx.ExtractUUIDv7Time(id1)
	if err != nil {
		t.Fatalf("ExtractUUIDv7Time failed: %v", err)
	}
	if time.Since(ts) > 5*time.Second {
		t.Fatalf("extracted timestamp out of range: %v", ts)
	}
}

func TestUUIDv4AndBillNo(t *testing.T) {
	u1 := idx.UUIDv4()
	u2 := idx.UUIDv4()

	if len(u1) != 36 {
		t.Fatalf("expected UUIDv4 length 36, got %d", len(u1))
	}
	if u1[14] != '4' {
		t.Fatalf("expected version 4 char at index 14, got %c", u1[14])
	}
	if u1 == u2 {
		t.Fatalf("expected unique UUIDv4s, got collision: %s", u1)
	}

	bill1 := idx.BillNo("INV")
	bill2 := idx.BillNo("INV")

	if !strings.HasPrefix(bill1, "INV-") {
		t.Fatalf("expected bill prefix 'INV-', got %s", bill1)
	}
	if bill1 == bill2 {
		t.Fatalf("expected unique sequential bill numbers: %s == %s", bill1, bill2)
	}
}

func TestULID(t *testing.T) {
	u1 := idx.ULID()
	u2 := idx.ULID()

	if len(u1) != 26 {
		t.Fatalf("expected ULID length 26, got %d", len(u1))
	}
	if u1 == u2 {
		t.Fatalf("expected unique ULIDs, got collision: %s", u1)
	}

	ts, err := idx.ExtractULIDTime(u1)
	if err != nil {
		t.Fatalf("ExtractULIDTime failed: %v", err)
	}
	if time.Since(ts) > 5*time.Second {
		t.Fatalf("extracted ULID timestamp out of range: %v", ts)
	}
}

func TestNanoIDAndPrefixed(t *testing.T) {
	nid := idx.NanoID()
	if len(nid) != 21 {
		t.Fatalf("expected NanoID length 21, got %d", len(nid))
	}

	shortNid := idx.NanoID(10)
	if len(shortNid) != 10 {
		t.Fatalf("expected short NanoID length 10, got %d", len(shortNid))
	}

	prefixed := idx.Prefixed("ord", idx.UUIDv7())
	if !strings.HasPrefix(prefixed, "ord_") {
		t.Fatalf("expected prefix 'ord_', got %s", prefixed)
	}
}
