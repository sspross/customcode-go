package store

import (
	"fmt"
	"time"
)

func Timestamp(moment time.Time) string {
	return moment.UTC().Format(storedTimestampLayout)
}

func ParseTimestamp(stored string) (time.Time, error) {
	moment, err := time.ParseInLocation(storedTimestampLayout, stored, time.UTC)
	if err != nil {
		return time.Time{}, fmt.Errorf("stored timestamp %q: %w", stored, err)
	}
	return moment, nil
}
