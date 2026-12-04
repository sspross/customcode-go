package repocheck_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const generatedTypeScriptTypesPath = "web/src/spa/api/schema.d.ts"

func skipSchemaGenerationWhenShort(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("runs the type generators, which need web/node_modules")
	}
}

func copyOfRepositoryFile(t *testing.T, path, appended string) string {
	t.Helper()
	copyPath := filepath.Join(t.TempDir(), filepath.Base(path))
	if err := os.WriteFile(copyPath, append(repositoryFile(t, path), appended...), 0o644); err != nil {
		t.Fatal(err)
	}
	return copyPath
}

func TestSchemaCheckPassesOnTheRepository(t *testing.T) {
	skipSchemaGenerationWhenShort(t)

	output, err := makeTarget(t, repositoryRoot(t), "schema.check")

	if err != nil {
		t.Fatalf("make schema.check: %v\n%s", err, output)
	}
}

func TestSchemaCheckFailsOnAHandEditedGoFile(t *testing.T) {
	skipSchemaGenerationWhenShort(t)
	edited := copyOfRepositoryFile(t, generatedGoTypesPath, "\ntype EditedByHand struct{}\n")

	output, err := makeTarget(t, repositoryRoot(t), "schema.check", "API_GO_TYPES="+edited)

	if err == nil {
		t.Fatalf("make schema.check passed over a hand-edited Go file\n%s", output)
	}
	if !strings.Contains(output, "+type EditedByHand struct{}") || !strings.Contains(output, edited+" is not what api/openapi.json generates: run make schema") {
		t.Errorf("output does not name the edit and the file\n%s", output)
	}
}

func TestSchemaCheckFailsOnAHandEditedTypeScriptFile(t *testing.T) {
	skipSchemaGenerationWhenShort(t)
	edited := copyOfRepositoryFile(t, generatedTypeScriptTypesPath, "export type EditedByHand = string;\n")

	output, err := makeTarget(t, repositoryRoot(t), "schema.check", "API_TS_TYPES="+edited)

	if err == nil {
		t.Fatalf("make schema.check passed over a hand-edited schema.d.ts\n%s", output)
	}
	if !strings.Contains(output, "+export type EditedByHand = string;") || !strings.Contains(output, edited+" is not what api/openapi.json generates: run make schema") {
		t.Errorf("output does not name the edit and the file\n%s", output)
	}
}

func TestSchemaWritesTheSameFilesOnEveryRun(t *testing.T) {
	skipSchemaGenerationWhenShort(t)
	directory := t.TempDir()
	runs := [2][2]string{}
	for run := range runs {
		goTypes := filepath.Join(directory, "types.gen.go")
		typeScriptTypes := filepath.Join(directory, "schema.d.ts")
		if output, err := makeTarget(t, repositoryRoot(t), "schema", "API_GO_TYPES="+goTypes, "API_TS_TYPES="+typeScriptTypes); err != nil {
			t.Fatalf("make schema: %v\n%s", err, output)
		}
		for index, path := range []string{goTypes, typeScriptTypes} {
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			runs[run][index] = string(content)
		}
	}

	if runs[0] != runs[1] {
		t.Error("make schema wrote different files on its second run")
	}
	if runs[0][0] != string(repositoryFile(t, generatedGoTypesPath)) || runs[0][1] != string(repositoryFile(t, generatedTypeScriptTypesPath)) {
		t.Error("make schema writes files that differ from the checked-in ones")
	}
}
