package cli

import (
	"fmt"
	"io"

	"github.com/sspross/customcode-go/internal/setting"
)

const usageExitCode = 2

type Command struct {
	Name     string
	Summary  string
	Settings []setting.Setting
	Run      func(args []string, stdout, stderr io.Writer) int
}

func (command Command) Flags(program string, output io.Writer) *setting.Flags {
	return setting.NewFlags(program+" "+command.Name, output, command.Settings)
}

func Run(program string, commands []Command, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		writeUsage(stderr, program, commands)
		return usageExitCode
	}
	for _, command := range commands {
		if command.Name == args[0] {
			return command.Run(args[1:], stdout, stderr)
		}
	}
	_, _ = fmt.Fprintf(stderr, "%s: unknown command %q\n\n", program, args[0])
	writeUsage(stderr, program, commands)
	return usageExitCode
}

func writeUsage(w io.Writer, program string, commands []Command) {
	nameWidth := 0
	for _, command := range commands {
		nameWidth = max(nameWidth, len(command.Name))
	}
	_, _ = fmt.Fprintf(w, "Usage: %s <command> [arguments]\n\nCommands:\n", program)
	for _, command := range commands {
		_, _ = fmt.Fprintf(w, "  %-*s  %s\n", nameWidth, command.Name, command.Summary)
	}
}
