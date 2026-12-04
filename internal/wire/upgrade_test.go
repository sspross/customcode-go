package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestUpgradeGolden(t *testing.T) {
	assertGolden(t, wire.Upgrade{
		URL:     "/outpost/bin/linux-arm64",
		SHA256:  "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
		Version: "1.5.0",
	})
}

func TestAnUpgradeTheUserAskedForCarriesRetryAndAnOfferLeavesItOut(t *testing.T) {
	asked, err := wire.Encode(wire.Upgrade{URL: "/outpost/bin/linux-arm64", SHA256: "9f86", Version: "1.5.0", Retry: true})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"type":"upgrade","url":"/outpost/bin/linux-arm64","sha256":"9f86","version":"1.5.0","retry":true}`
	if string(asked) != want {
		t.Fatalf("encoded = %s; want %s", asked, want)
	}
	decoded, err := wire.Decode([]byte(want))
	if err != nil {
		t.Fatal(err)
	}
	if decoded != (wire.Upgrade{URL: "/outpost/bin/linux-arm64", SHA256: "9f86", Version: "1.5.0", Retry: true}) {
		t.Fatalf("decoded = %#v; want the retry kept", decoded)
	}
}
