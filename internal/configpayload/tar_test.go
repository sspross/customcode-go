package configpayload_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/sspross/customcode-go/internal/configpayload"
	"github.com/sspross/customcode-go/internal/harness"
)

type tarMember struct {
	Name     string
	Typeflag byte
	Mode     int64
	Content  string
}

func buildTar(t *testing.T, payload configpayload.Payload) []byte {
	t.Helper()
	packed, err := payload.Tar()
	if err != nil {
		t.Fatalf("Tar: %v", err)
	}
	return packed
}

func unpack(t *testing.T, packed []byte) []tarMember {
	t.Helper()
	compressed, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		t.Fatalf("gzip: %v", err)
	}
	if !compressed.ModTime.IsZero() {
		t.Fatalf("gzip mtime = %v, want none", compressed.ModTime)
	}
	reader := tar.NewReader(compressed)
	members := []tarMember{}
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return members
		}
		if err != nil {
			t.Fatalf("tar: %v", err)
		}
		if header.ModTime.Unix() != 0 || header.Uid != 0 || header.Gid != 0 || header.Uname != "" || header.Gname != "" {
			t.Fatalf("header of %s carries an owner or a time: %+v", header.Name, header)
		}
		content, err := io.ReadAll(reader)
		if err != nil {
			t.Fatalf("read %s: %v", header.Name, err)
		}
		members = append(members, tarMember{header.Name, header.Typeflag, header.Mode, string(content)})
	}
}

func TestTheTarOfAnEmptyStoreHoldsOnlyTheHashMember(t *testing.T) {
	created := newFixture(t)
	got := unpack(t, buildTar(t, created.payload(t, harness.ClaudeCode)))
	want := []tarMember{{"hash", tar.TypeReg, 0o644, emptyStoreHash}}
	if !slices.Equal(got, want) {
		t.Fatalf("members:\n got  %+v\n want %+v", got, want)
	}
}

func TestTheTarRoundTripsWithTheHashMemberFirst(t *testing.T) {
	created := newFixture(t)
	created.createOneSkill(t)
	created.create(t, harness.Pi.Key, "skills/a/SKILL.md", "pi ✓")
	payload := created.payload(t, harness.Pi)

	got := unpack(t, buildTar(t, payload))
	want := []tarMember{
		{"hash", tar.TypeReg, 0o644, payload.Hash()},
		{"CLAUDE.md", tar.TypeReg, 0o644, "hi\n"},
		{"skills", tar.TypeDir, 0o755, ""},
		{"skills/a", tar.TypeDir, 0o755, ""},
		{"skills/a/SKILL.md", tar.TypeReg, 0o644, "pi ✓"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("members:\n got  %+v\n want %+v", got, want)
	}
}

func TestTheHashMemberCarriesTheGoldenHash(t *testing.T) {
	created := newFixture(t)
	created.createOneSkill(t)
	got := unpack(t, buildTar(t, created.payload(t, harness.ClaudeCode)))
	if got[0].Name != configpayload.HashMemberName || got[0].Content != oneSkillHash {
		t.Fatalf("first member = %+v, want hash = %s", got[0], oneSkillHash)
	}
}

func TestAMemberNameLongerThanATarHeaderFieldSurvives(t *testing.T) {
	created := newFixture(t)
	long := "skills/a/" + string(bytes.Repeat([]byte("n"), 240)) + "/ü.md"
	created.create(t, harness.SharedSection, long, "deep")
	got := unpack(t, buildTar(t, created.payload(t, harness.Codex)))
	last := got[len(got)-1]
	if last.Name != long || last.Content != "deep" {
		t.Fatalf("last member = %+v", last)
	}
}

func TestTheSameStoreBuildsTheSameBytes(t *testing.T) {
	created := newFixture(t)
	created.createOneSkill(t)
	first := buildTar(t, created.payload(t, harness.Antigravity))
	second := buildTar(t, created.payload(t, harness.Antigravity))
	if !bytes.Equal(first, second) {
		t.Fatal("two builds of an unchanged store differ")
	}
}
