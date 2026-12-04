package terminaltoken_test

import (
	"context"
	"reflect"
	"regexp"
	"testing"

	"github.com/sspross/customcode-go/internal/store"
	"github.com/sspross/customcode-go/internal/terminaltoken"
)

func openStore(t *testing.T, dataDirectory string) *store.Store {
	t.Helper()
	opened, err := store.Open(context.Background(), dataDirectory)
	if err != nil {
		t.Fatalf("open the store: %v", err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	return opened
}

func tokenOf(t *testing.T, opened *store.Store, terminalID int) string {
	t.Helper()
	token, err := terminaltoken.Of(context.Background(), opened, terminalID)
	if err != nil {
		t.Fatalf("token of terminal %d: %v", terminalID, err)
	}
	return token
}

func TestATokenIs64HexCharactersAndDiffersPerTerminal(t *testing.T) {
	opened := openStore(t, t.TempDir())

	first, second := tokenOf(t, opened, 1), tokenOf(t, opened, 2)

	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(first) {
		t.Fatalf("token = %q; want 64 lowercase hex characters", first)
	}
	if first == second {
		t.Fatal("two Terminals share one token")
	}
}

func TestATokenSurvivesAServerRestart(t *testing.T) {
	dataDirectory := t.TempDir()
	first := openStore(t, dataDirectory)
	before := tokenOf(t, first, 7)
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	if after := tokenOf(t, openStore(t, dataDirectory), 7); after != before {
		t.Fatalf("token after the restart = %q; want the one before, %q", after, before)
	}
}

func TestTwoServersMintDifferentTokensForTheSameTerminalID(t *testing.T) {
	one, other := tokenOf(t, openStore(t, t.TempDir()), 7), tokenOf(t, openStore(t, t.TempDir()), 7)

	if one == other {
		t.Fatal("two servers with their own secrets mint the same token")
	}
}

func TestAStoreWithoutASecretMintsNoToken(t *testing.T) {
	opened := openStore(t, t.TempDir())
	if err := opened.SetSetting(context.Background(), store.SettingServerSecret, ""); err != nil {
		t.Fatal(err)
	}

	if token, err := terminaltoken.Of(context.Background(), opened, 7); err == nil {
		t.Fatalf("minted %q without a server secret; want an error", token)
	}
}

func TestOnlyARegisteredOrAdoptedTokenResolves(t *testing.T) {
	index := terminaltoken.NewIndex()
	index.Register(1, "token-one")
	index.Adopt(2, "token-two")

	for token, want := range map[string]int{"token-one": 1, "token-two": 2} {
		if terminalID, found := index.Resolve(token); !found || terminalID != want {
			t.Errorf("Resolve(%q) = %d, %v; want %d", token, terminalID, found, want)
		}
	}
	for _, unknown := range []string{"token-three", ""} {
		if terminalID, found := index.Resolve(unknown); found {
			t.Errorf("Resolve(%q) = %d; want nothing", unknown, terminalID)
		}
	}
}

func TestANewTokenForATerminalRetiresItsOldOne(t *testing.T) {
	index := terminaltoken.NewIndex()
	index.Register(1, "old")
	index.Register(1, "new")
	index.Adopt(2, "older")
	index.Adopt(2, "newer")

	for _, retired := range []string{"old", "older"} {
		if _, found := index.Resolve(retired); found {
			t.Errorf("the retired token %q still resolves", retired)
		}
	}
	if terminalID, found := index.Resolve("new"); !found || terminalID != 1 {
		t.Errorf("Resolve(new) = %d, %v; want 1", terminalID, found)
	}
}

func TestAnUnregisteredTerminalsTokenNoLongerResolves(t *testing.T) {
	index := terminaltoken.NewIndex()
	index.Register(1, "token-one")
	index.Register(2, "token-two")

	index.Unregister(1)
	index.Unregister(99)

	if _, found := index.Resolve("token-one"); found {
		t.Fatal("the token of a deleted Terminal still resolves")
	}
	if _, found := index.Resolve("token-two"); !found {
		t.Fatal("unregistering one Terminal took another's token")
	}
}

func TestANewShellAndADeletedTerminalResetWhatWasKeptPerTerminalAndAnAdoptionDoesNot(t *testing.T) {
	index := terminaltoken.NewIndex()
	var reset []int
	index.OnReset(func(terminalID int) { reset = append(reset, terminalID) })

	index.Register(1, "token-one")
	index.Adopt(2, "token-two")
	index.Unregister(2)

	if want := []int{1, 2}; !reflect.DeepEqual(reset, want) {
		t.Fatalf("reset Terminals = %v; want %v", reset, want)
	}
}
