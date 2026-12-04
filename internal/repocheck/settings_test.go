package repocheck_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/outpostcli"
	"github.com/sspross/customcode-go/internal/servercli"
)

const settingPackageDirectory = "internal/setting"

var (
	environmentVariableOfTheProduct = regexp.MustCompile(`CUSTOMCODE_[A-Z0-9_]*`)
	directoriesThatShipInNoBinary   = []string{"internal/docgen", "internal/repocheck", "internal/tools"}
)

func listedEnvironmentVariables(commandTables ...[]cli.Command) []string {
	var listed []string
	for _, commands := range commandTables {
		for _, command := range commands {
			for _, each := range command.Settings {
				if each.EnvVar != "" {
					listed = append(listed, each.EnvVar)
				}
			}
		}
	}
	return listed
}

func settingsOutsideTheCommandTables(t *testing.T, root string, listed []string) []string {
	t.Helper()
	var findings []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relativePath, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relativePath = filepath.ToSlash(relativePath)
		if entry.IsDir() {
			hidden := strings.HasPrefix(entry.Name(), ".") && relativePath != "."
			if hidden || entry.Name() == "node_modules" || entry.Name() == "testdata" || slices.Contains(directoriesThatShipInNoBinary, relativePath) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(relativePath, ".go") || strings.HasSuffix(relativePath, "_test.go") {
			return nil
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fileSet := token.NewFileSet()
		file, err := parser.ParseFile(fileSet, relativePath, source, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			literal, isLiteral := node.(*ast.BasicLit)
			if !isLiteral || literal.Kind != token.STRING {
				return true
			}
			text, err := strconv.Unquote(literal.Value)
			if err != nil {
				t.Fatalf("%s: %s: %v", relativePath, literal.Value, err)
			}
			at := relativePath + ":" + strconv.Itoa(fileSet.Position(literal.Pos()).Line) + ": "
			if text == "flag" && slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool { return spec.Path == literal }) {
				if filepath.ToSlash(filepath.Dir(relativePath)) != settingPackageDirectory {
					findings = append(findings, at+"import of flag outside "+settingPackageDirectory)
				}
				return true
			}
			for _, variable := range environmentVariableOfTheProduct.FindAllString(text, -1) {
				if !slices.Contains(listed, variable) {
					findings = append(findings, at+variable+" is the environment variable of no setting a command lists")
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return findings
}

func TestEveryFlagAndEnvironmentVariableIsASettingACommandLists(t *testing.T) {
	listed := listedEnvironmentVariables(servercli.Commands(), outpostcli.Commands())
	for _, finding := range settingsOutsideTheCommandTables(t, repositoryRoot(t), listed) {
		t.Errorf("%s; describe it as a setting.Setting in the Settings of its command, then run `make docs`", finding)
	}
}

func TestTheSettingsCheckFindsAnUnlistedVariableAndAFlagSetOfItsOwn(t *testing.T) {
	root := t.TempDir()
	plantGoFile(t, root, "internal/servercli/serve.go", `package servercli

import "os"

var dataDir = os.Getenv("CUSTOMCODE_DATA_DIR")
var secret = os.Getenv("CUSTOMCODE_SECRET_KNOB")
var built = os.Getenv("CUSTOMCODE_" + "BUILT")
`)
	plantGoFile(t, root, "internal/outpostcli/run.go", `package outpostcli

import (
	options "flag"
)

var verbose = options.Bool("verbose", false, "")
`)
	plantGoFile(t, root, "internal/setting/setting.go", `package setting

import "flag"

var set = flag.NewFlagSet("", flag.ContinueOnError)
`)
	plantGoFile(t, root, "internal/tools/releasestub/main.go", `package main

import "flag"

var listen = flag.String("listen", "", "CUSTOMCODE_TOOL_ONLY")
`)
	got := settingsOutsideTheCommandTables(t, root, []string{"CUSTOMCODE_DATA_DIR"})
	want := []string{
		"internal/outpostcli/run.go:4: import of flag outside internal/setting",
		"internal/servercli/serve.go:6: CUSTOMCODE_SECRET_KNOB is the environment variable of no setting a command lists",
		"internal/servercli/serve.go:7: CUSTOMCODE_ is the environment variable of no setting a command lists",
	}
	if !slices.Equal(got, want) {
		t.Errorf("findings:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
