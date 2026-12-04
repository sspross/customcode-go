package harnessprobe_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/harnessprobe"
	"github.com/sspross/customcode-go/internal/wire"
)

func fakeCLI(t *testing.T, directory, name, script string) {
	t.Helper()
	writeFile(t, filepath.Join(directory, name), "#!/bin/sh\n"+script, 0o755)
}

func TestEveryHarnessCLIAndGHIsProbedUnderTheGivenPath(t *testing.T) {
	tools := t.TempDir()
	fakeCLI(t, tools, "claude", `[ "$1" = --version ] && echo '2.1.300 (Claude Code)'`)
	fakeCLI(t, tools, "pi", `[ "$1" = --version ] && echo '1.6.1'`)
	fakeCLI(t, tools, "opencode", `[ "$1" = --version ] && echo '0.15.2' >&2`)
	fakeCLI(t, tools, "codex", `[ "$1" = --version ] && echo 'codex-cli 0.40.0'`)
	fakeCLI(t, tools, "agy", `[ "$1" = --version ] && echo 'agy 1.5.11 (build 77)'`)
	fakeCLI(t, tools, "gh", `[ "$1" = --version ] && printf 'gh version 2.60.0 (2024-10-23)\nhttps://github.com/cli/cli/releases/tag/v2.60.0\n'`)

	found := harnessprobe.Probe(context.Background(), harnessprobe.Probing{Path: "/nowhere/bin:" + tools, Environment: environmentOf(t.TempDir(), "/bin/sh")})

	want := wire.Tools{Claude: new("2.1.300"), Pi: new("1.6.1"), Opencode: new("0.15.2"), Codex: new("0.40.0"), Agy: new("1.5.11"), GH: new("2.60.0")}
	assertTools(t, found, want)
}

func assertTools(t *testing.T, got, want wire.Tools) {
	t.Helper()
	gotEncoded, err := wire.Encode(got)
	if err != nil {
		t.Fatal(err)
	}
	wantEncoded, err := wire.Encode(want)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotEncoded) != string(wantEncoded) {
		t.Fatalf("probed\n%s\nwant\n%s", gotEncoded, wantEncoded)
	}
}

func TestACLIThatIsAbsentBrokenOrHangingIsNull(t *testing.T) {
	tools := t.TempDir()
	fakeCLI(t, tools, "claude", `echo 'claude: cannot find module'; exit 1`)
	fakeCLI(t, tools, "pi", `sleep 60`)
	fakeCLI(t, tools, "codex", `echo 'codex-cli 0.40.0'`)
	writeFile(t, filepath.Join(tools, "opencode"), "#!/bin/sh\necho 0.15.2\n", 0o644)
	started := time.Now()

	found := harnessprobe.Probe(context.Background(), harnessprobe.Probing{
		Path:        tools,
		Environment: environmentOf(t.TempDir(), "/bin/sh"),
		Timeout:     300 * time.Millisecond,
	})

	assertTools(t, found, wire.Tools{Codex: new("0.40.0")})
	encoded, _ := wire.Encode(found)
	if want := `{"type":"tools","claude":null,"pi":null,"opencode":null,"codex":"0.40.0","agy":null,"gh":null}`; string(encoded) != want {
		t.Fatalf("tools message = %s; want every absent CLI as null: %s", encoded, want)
	}
	if waited := time.Since(started); waited > 5*time.Second {
		t.Fatalf("the probe took %s; want a hanging CLI given up at the timeout", waited)
	}
}

func TestACLIRunsWithTheResolvedPathSoItsInterpreterIsFound(t *testing.T) {
	versionManager := t.TempDir()
	fakeCLI(t, versionManager, "fake-node", `echo '2.1.300 (Claude Code)'`)
	writeFile(t, filepath.Join(versionManager, "claude"), "#!/usr/bin/env fake-node\n", 0o755)

	found := harnessprobe.Probe(context.Background(), harnessprobe.Probing{Path: versionManager + ":/usr/bin:/bin", Environment: environmentOf(t.TempDir(), "/bin/sh")})

	if found.Claude == nil || *found.Claude != "2.1.300" {
		t.Fatalf("claude = %v; want 2.1.300 printed by the interpreter on the resolved PATH", found.Claude)
	}
}
