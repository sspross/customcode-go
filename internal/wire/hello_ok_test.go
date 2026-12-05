package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestHelloOKGolden(t *testing.T) {
	assertGolden(t, wire.HelloOK{MachineID: 3, Name: "laptop", ServerVersion: "0.1.0", Endpoints: []string{"https://customcode.example.com"}})
}
