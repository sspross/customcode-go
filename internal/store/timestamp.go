package store

import "time"

func Timestamp(moment time.Time) string {
	return moment.UTC().Format(storedTimestampLayout)
}
