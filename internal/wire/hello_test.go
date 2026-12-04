package wire_test

import (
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
	if hello.Credential != "credential-of-laptop" || hello.Hostname != "" || len(hello.Terminals) != 0 {
		t.Errorf("hello = %#v", hello)
	}
}
