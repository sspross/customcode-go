package skillcommandstest

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"regexp"
	"testing"
	"time"

	"github.com/sspross/customcode-go/internal/agentconfig"
	"github.com/sspross/customcode-go/internal/spawnenv"
	"github.com/sspross/customcode-go/internal/terminaltoken"
)

const commandSeconds = 30

var shellBlock = regexp.MustCompile("(?s)```sh\n(.*?)```")

func SkillPath(skillName string) string {
	return "shared/skills/" + skillName + "/SKILL.md"
}

func SkillText(t *testing.T, skillName string) string {
	t.Helper()
	text, err := fs.ReadFile(agentconfig.Tree(), SkillPath(skillName))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func Documented(t *testing.T, skillName string) []string {
	t.Helper()
	var commands []string
	for _, block := range shellBlock.FindAllStringSubmatch(SkillText(t, skillName), -1) {
		commands = append(commands, block[1])
	}
	if len(commands) == 0 {
		t.Fatalf("%s documents no sh block", SkillPath(skillName))
	}
	return commands
}

func RunInTerminal(t *testing.T, command, serverURL, token string) string {
	t.Helper()
	if _, err := exec.LookPath("curl"); err != nil {
		t.Fatalf("this test runs a skill's documented command and needs curl on PATH: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), commandSeconds*time.Second)
	defer cancel()
	shell := exec.CommandContext(ctx, "sh", "-c", command)
	shell.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir()}
	if serverURL != "" {
		shell.Env = append(shell.Env, spawnenv.ServerURLVariable+"="+serverURL)
	}
	if token != "" {
		shell.Env = append(shell.Env, terminaltoken.EnvironmentVariable+"="+token)
	}
	output, err := shell.CombinedOutput()
	if err != nil {
		t.Fatalf("the documented command failed: %v\n%s\n%s", err, command, output)
	}
	return string(output)
}
