package repocheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var programStartingNames = map[string][]string{
	"os/exec":               {"Command", "CommandContext", "Cmd"},
	"os":                    {"StartProcess"},
	"syscall":               {"Exec", "ForkExec", "StartProcess"},
	"golang.org/x/sys/unix": {"Exec", "ForkExec"},
}

func FilesThatStartAProgram(root string, packageDirectories []string) ([]string, error) {
	var files []string
	for _, directory := range packageDirectories {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(directory)))
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			relativePath := directory + "/" + name
			source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relativePath)))
			if err != nil {
				return nil, err
			}
			starts, err := startsAProgram(relativePath, source)
			if err != nil {
				return nil, err
			}
			if starts {
				files = append(files, relativePath)
			}
		}
	}
	slices.Sort(files)
	return files, nil
}

func startsAProgram(relativePath string, source []byte) (bool, error) {
	file, err := parser.ParseFile(token.NewFileSet(), relativePath, source, parser.SkipObjectResolution)
	if err != nil {
		return false, err
	}
	importPathOfName := map[string]string{}
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return false, err
		}
		if _, watched := programStartingNames[importPath]; !watched {
			continue
		}
		name := importPath[strings.LastIndex(importPath, "/")+1:]
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if name == "." || name == "_" {
			return true, nil
		}
		importPathOfName[name] = importPath
	}
	found := false
	ast.Inspect(file, func(node ast.Node) bool {
		selector, isSelector := node.(*ast.SelectorExpr)
		if !isSelector {
			return !found
		}
		if qualifier, isIdentifier := selector.X.(*ast.Ident); isIdentifier {
			if slices.Contains(programStartingNames[importPathOfName[qualifier.Name]], selector.Sel.Name) {
				found = true
			}
		}
		return !found
	})
	return found, nil
}
