package outpostupgrade_test

import (
	"context"
	"testing"

	"github.com/sspross/customcode-go/internal/outpostupgrade"
)

func TestTheSelfTestPassesWhereAShellRunsOnAPTY(t *testing.T) {
	if err := outpostupgrade.SelfTest(context.Background()); err != nil {
		t.Fatalf("SelfTest: %v", err)
	}
}
