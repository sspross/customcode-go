package repocheck_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

const bridgeIntoTheExternalTestPackage = "export_test.go"

func TestEveryTestFileIsInTheExternalTestPackage(t *testing.T) {
	root := repositoryRoot(t)
	for _, directory := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, directory), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), "_test.go") || entry.Name() == bridgeIntoTheExternalTestPackage {
				return nil
			}
			parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.PackageClauseOnly)
			if err != nil {
				return err
			}
			if !strings.HasSuffix(parsed.Name.Name, "_test") {
				relative, _ := filepath.Rel(root, path)
				t.Errorf("%s is in package %s; a test lives in the external package %s_test and reaches an internal through %s",
					relative, parsed.Name.Name, parsed.Name.Name, bridgeIntoTheExternalTestPackage)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
