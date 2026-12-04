package outpostsocket_test

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"runtime"
	"strconv"
	"testing"

	"github.com/sspross/customcode-go/internal/api"
	"github.com/sspross/customcode-go/internal/fakeoutpost"
	_ "github.com/sspross/customcode-go/internal/outpostdist"
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/wire"
)

const hashOfTheRunningOutpost = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"

func (s stack) connectReporting(machine fakeoutpost.Machine, hello wire.Hello) *fakeoutpost.Outpost {
	s.t.Helper()
	hello.Credential, hello.Hostname = machine.Credential, machine.Name
	outpost := fakeoutpost.Dial(s.t, s.endpoint)
	outpost.Send(hello)
	if _, isHelloOK := outpost.Next().(wire.HelloOK); !isHelloOK {
		s.t.Fatalf("the hello %+v was not answered with hello_ok", hello)
	}
	return outpost
}

func (s stack) hashOfTheBuildServedFor(platform string) string {
	s.t.Helper()
	answer := s.server.Get("/outpost/bin/" + platform)
	if answer.Status != http.StatusOK {
		s.t.Fatalf("GET /outpost/bin/%s: status = %d", platform, answer.Status)
	}
	sum := sha256.Sum256([]byte(answer.Body))
	return hex.EncodeToString(sum[:])
}

func (s stack) outpostOf(machine fakeoutpost.Machine) api.OutpostOut {
	s.t.Helper()
	listed := s.listedMachine(machine.ID).Outpost
	if polled := s.polledMachines()[strconv.Itoa(machine.ID)].Outpost; polled != listed {
		s.t.Fatalf("status poll outpost = %+v, machine list outpost = %+v; want the same", polled, listed)
	}
	return listed
}

func TestAMachineWhoseOutpostNeverSaidHelloReadsUnknown(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.enroll("laptop")

	want := api.OutpostOut{State: "unknown"}
	if got := stack.outpostOf(machine); got != want {
		t.Fatalf("outpost = %+v; want %+v", got, want)
	}
}

func TestAnOutpostOfTheServersVersionReadsCurrentBesideTheHashOfTheBuildForItsPlatform(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.enroll("laptop")

	stack.connectReporting(machine, wire.Hello{Version: release, OS: "linux", Arch: "arm64", SHA256: hashOfTheRunningOutpost})

	want := api.OutpostOut{
		State: "current", Version: release, Os: "linux", Arch: "arm64",
		Hash: hashOfTheRunningOutpost, OfferedHash: stack.hashOfTheBuildServedFor("linux-arm64"),
	}
	if got := stack.outpostOf(machine); got != want {
		t.Fatalf("outpost = %+v; want %+v", got, want)
	}
}

func TestAnOutpostOfAnotherVersionReadsOutdatedWhetherOlderOrNewer(t *testing.T) {
	for _, otherVersion := range []string{"1.3.9", "1.4.0-rc.0", "1.4.0", "2.0.0", "dev"} {
		t.Run(otherVersion, func(t *testing.T) {
			stack := newStack(t, outposthub.Timing{})
			machine := stack.enroll("laptop")

			stack.connectReporting(machine, wire.Hello{Version: otherVersion, OS: "darwin", Arch: "arm64", SHA256: hashOfTheRunningOutpost})

			want := api.OutpostOut{
				State: "outdated", Version: otherVersion, Os: "darwin", Arch: "arm64",
				Hash: hashOfTheRunningOutpost, OfferedHash: stack.hashOfTheBuildServedFor("darwin-arm64"),
			}
			if got := stack.outpostOf(machine); got != want {
				t.Fatalf("outpost = %+v; want %+v", got, want)
			}
		})
	}
}

func TestAHelloWithoutAVersionStillConnectsAndReadsOutdated(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.enroll("laptop")
	outpost := fakeoutpost.Dial(t, stack.endpoint)

	outpost.SendText(`{"type":"hello","credential":"` + machine.Credential + `","hostname":"laptop","terminals":[]}`)

	if _, isHelloOK := outpost.Next().(wire.HelloOK); !isHelloOK {
		t.Fatal("a hello without a version was not answered with hello_ok")
	}
	if listed := stack.listedMachine(machine.ID); !listed.Connected {
		t.Fatal("the Machine does not read connected")
	}
	want := api.OutpostOut{State: "outdated"}
	if got := stack.outpostOf(machine); got != want {
		t.Fatalf("outpost = %+v; want %+v", got, want)
	}
}

func TestAPlatformTheServerHasNoBuildForShowsNoOfferedHash(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.enroll("laptop")

	stack.connectReporting(machine, wire.Hello{Version: release, OS: "freebsd", Arch: "riscv64", SHA256: hashOfTheRunningOutpost})

	want := api.OutpostOut{State: "current", Version: release, Os: "freebsd", Arch: "riscv64", Hash: hashOfTheRunningOutpost}
	if got := stack.outpostOf(machine); got != want {
		t.Fatalf("outpost = %+v; want %+v", got, want)
	}
}

func TestTheLastSeenBuildStaysOnTheRowAfterTheOutpostIsGone(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.enroll("laptop")
	outpost := stack.connectReporting(machine, wire.Hello{Version: "1.3.9", OS: "linux", Arch: "amd64", SHA256: hashOfTheRunningOutpost})

	outpost.Disconnect()
	stack.waitUntil("the Machine reads disconnected", func() bool { return !stack.listedMachine(machine.ID).Connected })

	want := api.OutpostOut{
		State: "outdated", Version: "1.3.9", Os: "linux", Arch: "amd64",
		Hash: hashOfTheRunningOutpost, OfferedHash: stack.hashOfTheBuildServedFor("linux-amd64"),
	}
	if got := stack.outpostOf(machine); got != want {
		t.Fatalf("outpost = %+v; want %+v", got, want)
	}
}

func TestALaterHelloReplacesWhatTheRowRemembers(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.enroll("laptop")
	stack.connectReporting(machine, wire.Hello{Version: "1.3.9", OS: "linux", Arch: "amd64", SHA256: hashOfTheRunningOutpost}).Disconnect()
	stack.waitUntil("the Machine reads disconnected", func() bool { return !stack.listedMachine(machine.ID).Connected })

	stack.connectReporting(machine, wire.Hello{})

	want := api.OutpostOut{State: "outdated"}
	if got := stack.outpostOf(machine); got != want {
		t.Fatalf("outpost = %+v; want %+v", got, want)
	}
}

func TestTheConnectionCarriesTheBuildItsHelloReported(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.enroll("laptop")

	stack.connectReporting(machine, wire.Hello{Version: "1.3.9", OS: "linux", Arch: "arm64", SHA256: hashOfTheRunningOutpost})

	connection, connected := stack.hub.Connection(machine.ID)
	if !connected {
		t.Fatal("the hub has no connection of the Machine")
	}
	want := outposthub.OutpostBuild{Version: "1.3.9", OS: "linux", Arch: "arm64", SHA256: hashOfTheRunningOutpost}
	if got := connection.Outpost(); got != want {
		t.Fatalf("connection.Outpost() = %+v; want %+v", got, want)
	}
}

func TestTheFakeOutpostConnectsAsACurrentOne(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.enroll("laptop")

	stack.connect(machine)

	if got := stack.outpostOf(machine); got.State != "current" || got.Version != release {
		t.Fatalf("outpost = %+v; want a current one of %s", got, release)
	}
}

func TestTheRealOutpostOfTheServersBuildReadsCurrentOnItsOwnPlatform(t *testing.T) {
	stack := newStack(t, outposthub.Timing{})
	machine := stack.enroll("laptop")

	stack.run(stack.realOutpost(machine))

	stack.waitUntil("the Machine reads connected", func() bool { return stack.listedMachine(machine.ID).Connected })
	want := api.OutpostOut{State: "current", Version: release, Os: runtime.GOOS, Arch: runtime.GOARCH}
	got := stack.outpostOf(machine)
	got.OfferedHash = ""
	if got != want {
		t.Fatalf("outpost = %+v; want %+v", got, want)
	}
}
