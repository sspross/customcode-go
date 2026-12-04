package wire_test

import (
	"reflect"
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestHelloGolden(t *testing.T) {
	assertGolden(t, wire.Hello{
		Credential: "credential-of-laptop",
		Hostname:   "laptop",
		Terminals: wire.HelloTerminals{
			{TerminalID: 7, Alive: true},
			{TerminalID: 8, Alive: false, ExitCode: new(130)},
			{TerminalID: 9, Alive: false},
		},
		Version: "1.4.0-rc.1",
		OS:      "linux",
		Arch:    "arm64",
		SHA256:  "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
		Config: wire.ConfigStates{
			"claude": {Hash: new("309373cf010653e4efbd1e694f251a74856238b9559adfa6a5637a6f5d95b32c")},
			"codex":  {},
		},
	})
}

func TestHelloWithoutTerminalsEncodesAnEmptyList(t *testing.T) {
	encoded, err := wire.Encode(wire.Hello{Credential: "credential-of-laptop", Hostname: "laptop"})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	want := `{"type":"hello","credential":"credential-of-laptop","hostname":"laptop","terminals":[]}`
	if string(encoded) != want {
		t.Errorf("encoded = %s, want %s", encoded, want)
	}
}

func TestHelloDecodesWithOnlyACredential(t *testing.T) {
	decoded, err := wire.Decode([]byte(`{"type":"hello","credential":"credential-of-laptop"}`))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	hello, isHello := decoded.(wire.Hello)
	if !isHello {
		t.Fatalf("decoded = %#v, want a Hello", decoded)
	}
	if !reflect.DeepEqual(hello, wire.Hello{Credential: "credential-of-laptop"}) {
		t.Errorf("hello = %#v; want only the credential", hello)
	}
}
