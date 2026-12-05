package cli_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/cli"
)

func fixtureCommands() []cli.Command {
	return []cli.Command{
		{
			Name:    "greet",
			Summary: "print a greeting",
			Run: func(args []string, stdout, _ io.Writer) int {
				_, _ = io.WriteString(stdout, "hello "+strings.Join(args, ",")+"\n")
				return 0
			},
		},
		{
			Name:    "fail",
			Summary: "exit with seven",
			Run: func(_ []string, _, _ io.Writer) int {
				return 7
			},
		},
	}
}

func TestRunDispatchesToTheNamedCommandWithTheRemainingArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer

	exitCode := cli.Run("tool", fixtureCommands(), []string{"greet", "a", "b"}, &stdout, &stderr)

	if exitCode != 0 {
		t.Fatalf("exit code = %d, want 0", exitCode)
	}
	if stdout.String() != "hello a,b\n" {
		t.Fatalf("stdout = %q, want %q", stdout.String(), "hello a,b\n")
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}

func TestRunReturnsTheExitCodeOfTheCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer

	exitCode := cli.Run("tool", fixtureCommands(), []string{"fail"}, &stdout, &stderr)

	if exitCode != 7 {
		t.Fatalf("exit code = %d, want 7", exitCode)
	}
}

func TestRunRefusesAnUnknownCommandAndListsTheCommands(t *testing.T) {
	var stdout, stderr bytes.Buffer

	exitCode := cli.Run("tool", fixtureCommands(), []string{"nope"}, &stdout, &stderr)

	want := "tool: unknown command \"nope\"\n" +
		"\n" +
		"Usage: tool <command> [arguments]\n" +
		"\n" +
		"Commands:\n" +
		"  greet  print a greeting\n" +
		"  fail   exit with seven\n"
	if exitCode != 2 {
		t.Fatalf("exit code = %d, want 2", exitCode)
	}
	if stderr.String() != want {
		t.Fatalf("stderr = %q, want %q", stderr.String(), want)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
}

func TestRunWithoutACommandListsTheCommandsAndFails(t *testing.T) {
	var stdout, stderr bytes.Buffer

	exitCode := cli.Run("tool", fixtureCommands(), nil, &stdout, &stderr)

	want := "Usage: tool <command> [arguments]\n" +
		"\n" +
		"Commands:\n" +
		"  greet  print a greeting\n" +
		"  fail   exit with seven\n"
	if exitCode != 2 {
		t.Fatalf("exit code = %d, want 2", exitCode)
	}
	if stderr.String() != want {
		t.Fatalf("stderr = %q, want %q", stderr.String(), want)
	}
}
