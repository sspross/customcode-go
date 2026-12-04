package harnessprobe_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/harnessprobe"
)

const processPath = "/usr/bin:/bin"

func writeFile(t *testing.T, path, content string, mode os.FileMode) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func fakeShell(t *testing.T, script string) string {
	t.Helper()
	return writeFile(t, filepath.Join(t.TempDir(), "fakeshell"), "#!/bin/sh\n"+script, 0o755)
}

func environmentOf(home, shell string) []string {
	return []string{"HOME=" + home, "SHELL=" + shell, "PATH=" + processPath, "TERM=dumb"}
}

func TestADirectoryAddedByTheShellsRCFileIsOnTheResolvedPath(t *testing.T) {
	interactiveOnly := "case $- in *i*) ;; *) return ;; esac\n"
	shells := map[string]struct {
		rcFiles func(toolDirectory string) map[string]string
	}{
		"sh": {func(toolDirectory string) map[string]string {
			return map[string]string{".profile": "echo 'Welcome to this Machine'\nPATH=\"$PATH:" + toolDirectory + "\"\nexport PATH\necho 'You have mail.'\n"}
		}},
		"bash": {func(toolDirectory string) map[string]string {
			return map[string]string{
				".bash_profile": ". ~/.bashrc\n",
				".bashrc":       interactiveOnly + "echo 'Welcome to this Machine'\nexport PATH=\"$PATH:" + toolDirectory + "\"\necho 'You have mail.'\n",
			}
		}},
		"zsh": {func(toolDirectory string) map[string]string {
			return map[string]string{".zshrc": "echo 'Welcome to this Machine'\nexport PATH=\"$PATH:" + toolDirectory + "\"\necho 'You have mail.'\n"}
		}},
		"fish": {func(toolDirectory string) map[string]string {
			return map[string]string{".config/fish/config.fish": "echo 'Welcome to this Machine'\nif status is-interactive\n  set -gx PATH $PATH " + toolDirectory + "\nend\necho 'You have mail.'\n"}
		}},
	}
	for name, shell := range shells {
		t.Run(name, func(t *testing.T) {
			shellPath, err := exec.LookPath(name)
			if err != nil {
				t.Skipf("%s is not installed here", name)
			}
			home := t.TempDir()
			toolDirectory := filepath.Join(home, "version-manager", "v22.1.0", "bin")
			for rcFile, content := range shell.rcFiles(toolDirectory) {
				writeFile(t, filepath.Join(home, rcFile), content, 0o644)
			}

			resolved := harnessprobe.ResolveLoginPath(context.Background(), harnessprobe.LoginShell{Environment: environmentOf(home, shellPath)})

			if !resolved.FromShell {
				t.Fatalf("the PATH was not read from %s; got the fallback %q", name, resolved.Path)
			}
			directories := filepath.SplitList(resolved.Path)
			if directories[len(directories)-1] != toolDirectory {
				t.Fatalf("resolved PATH = %q; want it to end with the rc file's directory %s", resolved.Path, toolDirectory)
			}
			for _, directory := range directories {
				if !filepath.IsAbs(directory) {
					t.Fatalf("resolved PATH = %q holds %q, which is no directory; rc-file output leaked into the value", resolved.Path, directory)
				}
			}
		})
	}
}

func TestBannersPromptsAndEchoedCommandsAroundTheValueDoNotCorruptIt(t *testing.T) {
	noisyShells := map[string]string{
		"banner, prompt on the value's line and a goodbye": `echo 'Last login: Fri Dec  4 10:00:00 on ttys001'
printf 'user@laptop:~$ '
PATH=/opt/tools/bin:/usr/bin:/bin
export PATH
eval "$4"
printf 'user@laptop:~$ '
echo logout
`,
		"the command echoed back before it runs": `PATH=/opt/tools/bin:/usr/bin:/bin
export PATH
printf '%s\n' "$4"
eval "$4"
`,
		"the command traced on standard error": `PATH=/opt/tools/bin:/usr/bin:/bin
export PATH
printf '+ %s\n' "$4" >&2
eval "$4"
`,
		"carriage returns at every line end": `PATH=/opt/tools/bin:/usr/bin:/bin
export PATH
echo 'motd: 3 updates pending'
eval "$4" | sed 's/$/\r/'
`,
		"colour codes and a PATH-looking line in the banner": `PATH=/opt/tools/bin:/usr/bin:/bin
export PATH
printf '\033[1;32mPATH is /wrong/bin:/also/wrong\033[0m\n'
eval "$4"
printf '\033[0m/trailing/noise:/more\n'
`,
	}
	for name, script := range noisyShells {
		t.Run(name, func(t *testing.T) {
			shell := fakeShell(t, script)

			resolved := harnessprobe.ResolveLoginPath(context.Background(), harnessprobe.LoginShell{Environment: environmentOf(t.TempDir(), shell)})

			if !resolved.FromShell || resolved.Path != "/opt/tools/bin:/usr/bin:/bin" {
				t.Fatalf("resolved = %+v; want exactly /opt/tools/bin:/usr/bin:/bin from the shell", resolved)
			}
		})
	}
}

func TestTheShellIsStartedAsAnInteractiveLoginShell(t *testing.T) {
	shell := fakeShell(t, `PATH="/flags/$1$2$3:/usr/bin:/bin"
export PATH
eval "$4"
`)

	resolved := harnessprobe.ResolveLoginPath(context.Background(), harnessprobe.LoginShell{Environment: environmentOf(t.TempDir(), shell)})

	if resolved.Path != "/flags/-l-i-c:/usr/bin:/bin" {
		t.Fatalf("resolved PATH = %q; want the shell started with -l -i -c", resolved.Path)
	}
}

func TestAShellThatGivesNoUsableValueFallsBackToTheProcessPath(t *testing.T) {
	unusableShells := map[string]string{
		"exits before the command runs":  "echo 'rc file: syntax error near line 3' >&2\nexit 2\n",
		"prints nothing":                 "exit 0\n",
		"prints an empty PATH":           "PATH=\nexport PATH\n/bin/sh -c \"$4\"\n",
		"prints noise inside the value":  "eval \"$4\" | awk '/^\\//{print \"[1]+ Done\"} {print}'\n",
		"prints the opening marker only": "eval \"${4%%;*}\"\n",
	}
	for name, script := range unusableShells {
		t.Run(name, func(t *testing.T) {
			shell := fakeShell(t, script)

			resolved := harnessprobe.ResolveLoginPath(context.Background(), harnessprobe.LoginShell{Environment: environmentOf(t.TempDir(), shell)})

			if resolved.FromShell || resolved.Path != processPath {
				t.Fatalf("resolved = %+v; want the process PATH %s as the fallback", resolved, processPath)
			}
		})
	}
	t.Run("the shell does not exist", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "no-such-shell")

		resolved := harnessprobe.ResolveLoginPath(context.Background(), harnessprobe.LoginShell{Environment: environmentOf(t.TempDir(), missing)})

		if resolved.FromShell || resolved.Path != processPath {
			t.Fatalf("resolved = %+v; want the process PATH %s as the fallback", resolved, processPath)
		}
	})
}

func TestAHangingRCFileTimesOutAndFallsBackToTheProcessPath(t *testing.T) {
	stillRunning := filepath.Join(t.TempDir(), "child-survived")
	shell := fakeShell(t, "(sleep 2; touch "+stillRunning+") &\nsleep 60\n")
	started := time.Now()

	resolved := harnessprobe.ResolveLoginPath(context.Background(), harnessprobe.LoginShell{
		Environment: environmentOf(t.TempDir(), shell),
		Timeout:     300 * time.Millisecond,
	})

	if resolved.FromShell || resolved.Path != processPath {
		t.Fatalf("resolved = %+v; want the process PATH %s as the fallback", resolved, processPath)
	}
	if waited := time.Since(started); waited > 5*time.Second {
		t.Fatalf("the resolve took %s; want it to give up at the timeout", waited)
	}
	time.Sleep(2500 * time.Millisecond)
	if _, err := os.Stat(stillRunning); err == nil {
		t.Fatal("a process the rc file started outlived the timeout; want the shell's whole process group ended")
	}
}

func TestWithoutAShellVariableTheFallbackShellIsAsked(t *testing.T) {
	resolved := harnessprobe.ResolveLoginPath(context.Background(), harnessprobe.LoginShell{
		Environment: []string{"HOME=" + t.TempDir(), "PATH=" + processPath},
	})

	if !strings.Contains(resolved.Path, "/bin") {
		t.Fatalf("resolved = %+v; want a PATH holding /bin", resolved)
	}
}
