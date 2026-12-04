package safename

import "time"

const stampLayout = "20060102-150405"

func Stamped(original string, now time.Time, unique string) string {
	return now.UTC().Format(stampLayout) + "-" + unique + "-" + Basename(original)
}
