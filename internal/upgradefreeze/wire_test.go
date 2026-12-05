package upgradefreeze_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/sspross/customcode-go/internal/apitest"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	"github.com/sspross/customcode-go/internal/outpostdist"
	_ "github.com/sspross/customcode-go/internal/outpostsocket"
	"github.com/sspross/customcode-go/internal/upgradefreeze"
	_ "github.com/sspross/customcode-go/internal/upgradepolicy"
	"github.com/sspross/customcode-go/internal/version"
	"github.com/sspross/customcode-go/internal/wire"
	_ "github.com/sspross/customcode-go/internal/workspace"
)

const (
	frozenOutpostPath         = "/ws/outpost/"
	frozenCloseUnauthorized   = 4401
	frozenCloseSuperseded     = 4409
	frozenCredentialOfFixture = "credential-of-laptop"
	releaseOfTheFrozenAnswers = "1.4.0"
	waitSeconds               = 10
)

func TestTheServerReadsTheHelloOfTheOldestOutpost(t *testing.T) {
	decoded, err := wire.Decode(upgradefreeze.File(t, "hello.json"))
	if err != nil {
		upgradefreeze.Violated(t, "the frozen hello no longer decodes: %v", err)
		return
	}
	hello, isHello := decoded.(wire.Hello)
	if !isHello {
		upgradefreeze.Violated(t, "the frozen hello decodes to %#v", decoded)
		return
	}
	got := [5]string{hello.Credential, hello.Version, hello.OS, hello.Arch, hello.SHA256}
	want := [5]string{frozenCredentialOfFixture, "0.1.0", "linux", "arm64", fixtureSHA256}
	if got != want {
		upgradefreeze.Violated(t, "credential, version, os, arch, sha256 of the frozen hello read %q, want %q", got, want)
	}
}

func TestTheServerReadsTheUpgradeFailedOfTheOldestOutpost(t *testing.T) {
	decoded, err := wire.Decode(upgradefreeze.File(t, "upgrade_failed.json"))
	want := wire.UpgradeFailed{
		Version: "1.4.0",
		SHA256:  fixtureSHA256,
		Error:   "the self-test of the new build failed: exit status 1: no PTY on this Machine",
	}
	if err != nil || !reflect.DeepEqual(decoded, want) {
		upgradefreeze.Violated(t, "the frozen upgrade_failed decodes to %#v (%v), want %#v", decoded, err, want)
	}
}

func TestTheSocketPathTheCloseCodesAndTheBuildPathsAreTheFrozenOnes(t *testing.T) {
	if wire.OutpostPath != frozenOutpostPath {
		upgradefreeze.Violated(t, "the Outpost socket is at %q, want %q", wire.OutpostPath, frozenOutpostPath)
	}
	if wire.CloseUnauthenticated != frozenCloseUnauthorized || wire.CloseSuperseded != frozenCloseSuperseded {
		upgradefreeze.Violated(t, "close codes = %d and %d, want %d and %d",
			wire.CloseUnauthenticated, wire.CloseSuperseded, frozenCloseUnauthorized, frozenCloseSuperseded)
	}
	frozenBuildPaths := map[[2]string]string{
		{"linux", "amd64"}:  "/outpost/bin/linux-amd64",
		{"linux", "arm64"}:  "/outpost/bin/linux-arm64",
		{"darwin", "amd64"}: "/outpost/bin/darwin-amd64",
		{"darwin", "arm64"}: "/outpost/bin/darwin-arm64",
	}
	for platform, want := range frozenBuildPaths {
		if got := outpostdist.BuildPath(platform[0], platform[1]); got != want {
			upgradefreeze.Violated(t, "the build for %s/%s is at %q, want %q", platform[0], platform[1], got, want)
		}
		if _, served := outpostdist.ForPlatform(platform[0], platform[1]); !served {
			upgradefreeze.Violated(t, "no build is served for %s/%s", platform[0], platform[1])
		}
	}
}

type oldOutpost struct {
	t      *testing.T
	ctx    context.Context
	socket *websocket.Conn
}

func dialAsAnOldOutpost(t *testing.T, endpoint string) *oldOutpost {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitSeconds*time.Second)
	socket, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(endpoint, "http")+frozenOutpostPath, nil) //nolint:bodyclose // the library closes the handshake body
	if err != nil {
		cancel()
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() {
		cancel()
		_ = socket.CloseNow()
	})
	return &oldOutpost{t: t, ctx: ctx, socket: socket}
}

func (outpost *oldOutpost) sayFrozenHello(credential string) {
	outpost.t.Helper()
	hello := bytes.TrimSpace(upgradefreeze.File(outpost.t, "hello.json"))
	hello = bytes.Replace(hello, []byte(frozenCredentialOfFixture), []byte(credential), 1)
	if err := outpost.socket.Write(outpost.ctx, websocket.MessageText, hello); err != nil {
		outpost.t.Fatalf("send the frozen hello: %v", err)
	}
}

func (outpost *oldOutpost) nextText() []byte {
	outpost.t.Helper()
	for {
		messageType, frame, err := outpost.socket.Read(outpost.ctx)
		if err != nil {
			upgradefreeze.Violated(outpost.t, "the server did not send the expected message to an Outpost that said the frozen hello: %v", err)
			outpost.t.FailNow()
		}
		if messageType == websocket.MessageText {
			return frame
		}
	}
}

func (outpost *oldOutpost) nextOfType(messageType string) []byte {
	outpost.t.Helper()
	for {
		frame := outpost.nextText()
		if typeOf(frame) == messageType {
			return frame
		}
	}
}

func (outpost *oldOutpost) closeCode() int {
	outpost.t.Helper()
	for {
		if _, _, err := outpost.socket.Read(outpost.ctx); err != nil {
			return int(websocket.CloseStatus(err))
		}
	}
}

func typeOf(frame []byte) string {
	var envelope struct {
		Type string `json:"type"`
	}
	_ = json.Unmarshal(frame, &envelope)
	return envelope.Type
}

func assertCarriesEveryFrozenField(t *testing.T, name string, frozen, sent []byte) {
	t.Helper()
	var frozenFields, sentFields map[string]json.RawMessage
	if err := json.Unmarshal(frozen, &frozenFields); err != nil {
		t.Fatalf("the frozen %s is not a JSON object: %v", name, err)
	}
	if err := json.Unmarshal(sent, &sentFields); err != nil {
		upgradefreeze.Violated(t, "the server sent %s where the frozen %s was due: %v", sent, name, err)
		return
	}
	for key, want := range frozenFields {
		if got, present := sentFields[key]; !present || !bytes.Equal(got, want) {
			upgradefreeze.Violated(t, "the server sent %s; an older Outpost needs %q to be %s as in frozen/%s (a new field beside the frozen ones is fine)",
				sent, key, want, name)
		}
	}
}

type frozenStack struct {
	endpoint string
	machine  fakeoutpost.Machine
}

func TestMain(m *testing.M) {
	if os.Getenv(fixtureOutpostEnvVar) == "" {
		version.Version = releaseOfTheFrozenAnswers
	}
	os.Exit(m.Run())
}

func newFrozenStack(t *testing.T) frozenStack {
	t.Helper()
	server := apitest.NewServer(t)
	return frozenStack{
		endpoint: fakeoutpost.Listen(t, server),
		machine:  fakeoutpost.Enroll(t, server, server.LogIn(t), "laptop"),
	}
}

func TestAnOutpostSayingTheFrozenHelloIsAnsweredOfferedTheBuildAndCanFetchIt(t *testing.T) {
	stack := newFrozenStack(t)
	outpost := dialAsAnOldOutpost(t, stack.endpoint)

	outpost.sayFrozenHello(stack.machine.Credential)

	first := outpost.nextText()
	assertCarriesEveryFrozenField(t, "hello_ok.json", upgradefreeze.File(t, "hello_ok.json"), first)
	offer := outpost.nextOfType("upgrade")
	var offered struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(offer, &offered); err != nil || !strings.HasPrefix(offered.URL, "/") || strings.HasPrefix(offered.URL, "//") {
		upgradefreeze.Violated(t, "the upgrade %s names no path on the server (%v)", offer, err)
		return
	}
	request, err := http.NewRequestWithContext(outpost.ctx, http.MethodGet, stack.endpoint+offered.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+stack.machine.Credential)
	response, err := http.DefaultTransport.RoundTrip(request)
	if err != nil {
		t.Fatalf("fetch %s: %v", offered.URL, err)
	}
	defer func() { _ = response.Body.Close() }()
	build, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read %s: %v", offered.URL, err)
	}
	if response.StatusCode != http.StatusOK {
		upgradefreeze.Violated(t, "GET %s with the Machine's credential as Bearer answered %d, want 200 with the build itself", offered.URL, response.StatusCode)
	}
	frozenOffer := bytes.Replace(upgradefreeze.File(t, "upgrade.json"), []byte(fixtureSHA256), []byte(hexSHA256(build)), 1)
	assertCarriesEveryFrozenField(t, "upgrade.json (its sha256 being the hash of the bytes served at url)", frozenOffer, offer)
}

func TestAHelloWithAnUnknownCredentialIsClosedWith4401(t *testing.T) {
	stack := newFrozenStack(t)
	outpost := dialAsAnOldOutpost(t, stack.endpoint)

	outpost.sayFrozenHello("not-the-credential-of-any-machine")

	if code := outpost.closeCode(); code != frozenCloseUnauthorized {
		upgradefreeze.Violated(t, "a hello with an unknown credential was closed with %d, want %d", code, frozenCloseUnauthorized)
	}
}

func TestASecondConnectionOfAMachineClosesTheFirstWith4409(t *testing.T) {
	stack := newFrozenStack(t)
	first := dialAsAnOldOutpost(t, stack.endpoint)
	first.sayFrozenHello(stack.machine.Credential)
	first.nextOfType("hello_ok")
	second := dialAsAnOldOutpost(t, stack.endpoint)

	second.sayFrozenHello(stack.machine.Credential)

	second.nextOfType("hello_ok")
	if code := first.closeCode(); code != frozenCloseSuperseded {
		upgradefreeze.Violated(t, "the superseded connection was closed with %d, want %d", code, frozenCloseSuperseded)
	}
}
