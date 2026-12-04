package parcel

import "time"

func SetNow(clock func() time.Time) (restore func()) {
	previous := now
	now = clock
	return func() { now = previous }
}

func SetMaxFileBytes(limit int64) (restore func()) {
	previous := maxFileBytes
	maxFileBytes = limit
	return func() { maxFileBytes = previous }
}
