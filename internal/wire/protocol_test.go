package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestTheFrozenDialConstants(t *testing.T) {
	if wire.OutpostPath != "/ws/outpost/" {
		t.Errorf("OutpostPath = %q", wire.OutpostPath)
	}
	if wire.CloseUnauthenticated != 4401 {
		t.Errorf("CloseUnauthenticated = %d", wire.CloseUnauthenticated)
	}
	if wire.CloseSuperseded != 4409 {
		t.Errorf("CloseSuperseded = %d", wire.CloseSuperseded)
	}
}
