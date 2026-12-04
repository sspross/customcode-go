package configpayload_test

import (
	"context"
	"testing"

	"github.com/sspross/customcode-go/internal/configpayload"
	"github.com/sspross/customcode-go/internal/configstore"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/store"
)

const (
	emptyStoreHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	oneSkillHash   = "309373cf010653e4efbd1e694f251a74856238b9559adfa6a5637a6f5d95b32c"
)

type fixture struct {
	config *configstore.Store
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	opened, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = opened.Close() })
	return &fixture{config: configstore.New(opened)}
}

func (f *fixture) create(t *testing.T, section, path, text string) {
	t.Helper()
	if err := f.config.Create(context.Background(), path, text, section); err != nil {
		t.Fatalf("Create(%s, %s): %v", section, path, err)
	}
}

func (f *fixture) save(t *testing.T, section, path, text string) {
	t.Helper()
	if err := f.config.Save(context.Background(), path, text, section); err != nil {
		t.Fatalf("Save(%s, %s): %v", section, path, err)
	}
}

func (f *fixture) createOneSkill(t *testing.T) {
	t.Helper()
	f.create(t, harness.SharedSection, "CLAUDE.md", "hi\n")
	f.create(t, harness.SharedSection, "skills/a/SKILL.md", "x")
}

func (f *fixture) payload(t *testing.T, owner harness.Harness) configpayload.Payload {
	t.Helper()
	payload, err := configpayload.Load(context.Background(), f.config, owner)
	if err != nil {
		t.Fatalf("Load(%s): %v", owner.Key, err)
	}
	return payload
}

func (f *fixture) hashes(t *testing.T) map[string]string {
	t.Helper()
	hashes := map[string]string{}
	for _, owner := range harness.All() {
		hashes[owner.Key] = f.payload(t, owner).Hash()
	}
	return hashes
}

func entryLines(entries []configpayload.Entry) []string {
	lines := []string{}
	for _, entry := range entries {
		lines = append(lines, entry.Section+" "+entry.Path)
	}
	return lines
}
