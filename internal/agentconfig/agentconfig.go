package agentconfig

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/sspross/customcode-go/internal/configstore"
	"github.com/sspross/customcode-go/internal/harness"
)

const treeDirectory = "tree"

//go:embed all:tree
var embeddedTree embed.FS

type Shipped struct {
	DeployOwned []configstore.File
	Seeds       map[string][]configstore.File
}

func Tree() fs.FS {
	tree, err := fs.Sub(embeddedTree, treeDirectory)
	if err != nil {
		panic(err)
	}
	return tree
}

func isSeed(section, path string) bool {
	owner, found := harness.ByKey(section)
	return found && slices.Contains(owner.SeededFiles, path)
}

func Load(tree fs.FS) (Shipped, error) {
	shipped := Shipped{Seeds: map[string][]configstore.File{}}
	err := fs.WalkDir(tree, ".", func(treePath string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		section, path, inSection := strings.Cut(treePath, "/")
		if !inSection || !configstore.IsSection(section) {
			return fmt.Errorf("%s is not inside a section directory", treePath)
		}
		content, err := fs.ReadFile(tree, treePath)
		if err != nil {
			return fmt.Errorf("read %s: %w", treePath, err)
		}
		file := configstore.File{Section: section, Path: path, Content: string(content)}
		switch {
		case configstore.IsDeployOwnedIn(section, path):
			shipped.DeployOwned = append(shipped.DeployOwned, file)
		case isSeed(section, path):
			shipped.Seeds[section] = append(shipped.Seeds[section], file)
		default:
			return fmt.Errorf("%s is neither deploy-owned nor a declared seed", treePath)
		}
		return nil
	})
	if err != nil {
		return Shipped{}, fmt.Errorf("load the shipped Config Dir files: %w", err)
	}
	return shipped, nil
}

func WriteToStore(ctx context.Context, config *configstore.Store) error {
	shipped, err := Load(Tree())
	if err != nil {
		return err
	}
	return shipped.WriteToStore(ctx, config)
}

func (shipped Shipped) WriteToStore(ctx context.Context, config *configstore.Store) error {
	if err := config.WriteDeployOwned(ctx, shipped.DeployOwned); err != nil {
		return err
	}
	for _, each := range harness.All() {
		if err := config.SeedOnce(ctx, each.Key, shipped.Seeds[each.Key]); err != nil {
			return err
		}
	}
	return nil
}
