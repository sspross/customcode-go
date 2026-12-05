package waittest_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/waittest"
)

type recordedFailure struct {
	testing.TB

	messages []string
}

func (recorded *recordedFailure) Helper() {}

func (recorded *recordedFailure) Fatalf(format string, arguments ...any) {
	recorded.messages = append(recorded.messages, fmt.Sprintf(format, arguments...))
}

func TestUntilReturnsOnceTheConditionHoldsAndAsksAgainUntilThen(t *testing.T) {
	asked := 0

	waittest.Until(t, "the third ask", func() bool {
		asked++
		return asked == 3
	})

	if asked != 3 {
		t.Fatalf("asked %d times; want 3", asked)
	}
}

func TestUntilFailsTheTestNamingWhatNeverHeld(t *testing.T) {
	recorded := &recordedFailure{}

	waittest.UntilWithin(recorded, time.Millisecond, "the Machine is listed", func() bool { return false })

	want := []string{"timed out after 1ms waiting until the Machine is listed"}
	if fmt.Sprint(recorded.messages) != fmt.Sprint(want) {
		t.Fatalf("failures = %q; want %q", recorded.messages, want)
	}
}

func TestUntilEqualFailsWithTheLastValueItRead(t *testing.T) {
	recorded := &recordedFailure{}
	read := 0

	waittest.UntilEqualWithin(recorded, time.Millisecond, "the count", -1, func() int {
		read++
		return read
	})

	want := fmt.Sprintf("the count = %d after 1ms; want -1", read)
	if len(recorded.messages) != 1 || recorded.messages[0] != want {
		t.Fatalf("failures = %q; want %q", recorded.messages, want)
	}
}

func TestUntilEqualReturnsOnTheFirstEqualRead(t *testing.T) {
	read := 0

	waittest.UntilEqual(t, "the count", 2, func() int {
		read++
		return read
	})

	if read != 2 {
		t.Fatalf("read %d times; want 2", read)
	}
}
