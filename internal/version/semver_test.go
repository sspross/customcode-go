package version_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/version"
)

func TestCompareOrdersReleasesAndPreReleases(t *testing.T) {
	ascending := []string{
		"0.1.0-alpha",
		"0.1.0-alpha.1",
		"0.1.0-alpha.beta",
		"0.1.0-beta",
		"0.1.0-beta.2",
		"0.1.0-beta.11",
		"0.1.0-rc.1",
		"0.1.0-rc.2",
		"0.1.0-rc.10",
		"0.1.0",
		"0.1.1",
		"0.2.0",
		"0.10.0",
		"1.0.0-0",
		"1.0.0-1",
		"1.0.0-a",
		"1.0.0",
		"2.0.0",
		"10.0.0",
	}
	for lower := range ascending {
		for higher := lower + 1; higher < len(ascending); higher++ {
			if got, comparable := version.Compare(ascending[lower], ascending[higher]); !comparable || got != -1 {
				t.Errorf("Compare(%q, %q) = %d, %v; want -1, true", ascending[lower], ascending[higher], got, comparable)
			}
			if got, comparable := version.Compare(ascending[higher], ascending[lower]); !comparable || got != 1 {
				t.Errorf("Compare(%q, %q) = %d, %v; want 1, true", ascending[higher], ascending[lower], got, comparable)
			}
		}
	}
}

func TestCompareIgnoresBuildMetadataAndALeadingV(t *testing.T) {
	equal := [][2]string{
		{"1.4.0", "1.4.0"},
		{"1.4.0-rc.1", "1.4.0-rc.1"},
		{"1.4.0+build.7", "1.4.0+build.9"},
		{"1.4.0-rc.1+build.7", "1.4.0-rc.1"},
		{"v1.4.0", "1.4.0"},
	}
	for _, pair := range equal {
		if got, comparable := version.Compare(pair[0], pair[1]); !comparable || got != 0 {
			t.Errorf("Compare(%q, %q) = %d, %v; want 0, true", pair[0], pair[1], got, comparable)
		}
	}
}

func TestCompareRefusesWhatIsNoSemVer(t *testing.T) {
	notSemVer := []string{"", "dev", "1", "1.2", "1.2.3.4", "01.2.3", "1.02.3", "1.2.3-", "1.2.3-rc..1", "1.2.3-01", "1.2.3-rc_1", "1.2.3+", "a.b.c", "-1.2.3", "1.2.x"}
	for _, text := range notSemVer {
		if _, comparable := version.Compare(text, "1.2.3"); comparable {
			t.Errorf("Compare(%q, 1.2.3) is comparable; want it refused", text)
		}
		if _, comparable := version.Compare("1.2.3", text); comparable {
			t.Errorf("Compare(1.2.3, %q) is comparable; want it refused", text)
		}
	}
}

func TestSameIsEqualityOfVersionsAndOfAnythingElseByText(t *testing.T) {
	cases := []struct {
		left, right string
		want        bool
	}{
		{"1.4.0", "1.4.0", true},
		{"1.4.0+build.7", "1.4.0", true},
		{"1.4.0", "1.4.1", false},
		{"1.4.0-rc.1", "1.4.0", false},
		{"dev", "dev", true},
		{"dev", "1.4.0", false},
		{"", "1.4.0", false},
		{"", "", false},
	}
	for _, testCase := range cases {
		if got := version.Same(testCase.left, testCase.right); got != testCase.want {
			t.Errorf("Same(%q, %q) = %v; want %v", testCase.left, testCase.right, got, testCase.want)
		}
	}
}
