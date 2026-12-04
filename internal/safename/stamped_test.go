package safename_test

import (
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/safename"
)

func TestStamped(t *testing.T) {
	zurich := time.FixedZone("UTC+2", 2*60*60)
	cases := []struct {
		name     string
		original string
		now      time.Time
		unique   string
		want     string
	}{
		{
			"stamp, unique part and sanitized basename",
			"My Report.PDF",
			time.Date(2026, time.March, 9, 7, 5, 3, 0, time.UTC),
			"a1b2c3",
			"20260309-070503-a1b2c3-my-report.pdf",
		},
		{
			"the stamp is in UTC whatever the zone of the given time",
			"notes.txt",
			time.Date(2027, time.January, 1, 1, 30, 0, 0, zurich),
			"0f0f0f",
			"20261231-233000-0f0f0f-notes.txt",
		},
		{
			"sub-second precision is dropped",
			"notes.txt",
			time.Date(2026, time.December, 31, 23, 59, 59, 999_999_999, time.UTC),
			"ffffff",
			"20261231-235959-ffffff-notes.txt",
		},
		{
			"directories and an unusable name",
			"../../???",
			time.Date(2026, time.July, 4, 12, 0, 0, 0, time.UTC),
			"000000",
			"20260704-120000-000000-file",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := safename.Stamped(testCase.original, testCase.now, testCase.unique)
			if got != testCase.want {
				t.Errorf("Stamped(%q) = %q, want %q", testCase.original, got, testCase.want)
			}
		})
	}
}
