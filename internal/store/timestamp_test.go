package store_test

import (
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/store"
)

func TestAStoredTimestampParsesBackToItsUTCMoment(t *testing.T) {
	moment, err := store.ParseTimestamp("2026-12-04 13:14:15.123456")

	want := time.Date(2026, time.December, 4, 13, 14, 15, 123456000, time.UTC)
	if err != nil || !moment.Equal(want) || moment.Location() != time.UTC {
		t.Fatalf("ParseTimestamp = %v, %v; want %v", moment, err, want)
	}
	if stored := store.Timestamp(want.In(time.FixedZone("ahead", 3600))); stored != "2026-12-04 13:14:15.123456" {
		t.Fatalf("Timestamp = %q; want the UTC text", stored)
	}
}

func TestTextThatIsNoStoredTimestampIsRefused(t *testing.T) {
	if moment, err := store.ParseTimestamp("2026-12-04T13:14:15Z"); err == nil {
		t.Fatalf("ParseTimestamp = %v, no error; want an error", moment)
	}
}
