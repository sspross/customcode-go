package waittest

import (
	"testing"
	"time"
)

const (
	DefaultWait = 10 * time.Second
	pollEvery   = 10 * time.Millisecond
)

func Until(t testing.TB, what string, holds func() bool) {
	t.Helper()
	UntilWithin(t, DefaultWait, what, holds)
}

func UntilWithin(t testing.TB, wait time.Duration, what string, holds func() bool) {
	t.Helper()
	if !HoldsWithin(wait, holds) {
		t.Fatalf("timed out after %s waiting until %s", wait, what)
	}
}

func HoldsWithin(wait time.Duration, holds func() bool) bool {
	deadline := time.Now().Add(wait)
	for !holds() {
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(pollEvery)
	}
	return true
}

func UntilEqual[T comparable](t testing.TB, what string, want T, read func() T) {
	t.Helper()
	UntilEqualWithin(t, DefaultWait, what, want, read)
}

func UntilEqualWithin[T comparable](t testing.TB, wait time.Duration, what string, want T, read func() T) {
	t.Helper()
	var got T
	reached := HoldsWithin(wait, func() bool {
		got = read()
		return got == want
	})
	if !reached {
		t.Fatalf("%s = %v after %s; want %v", what, got, wait, want)
	}
}
