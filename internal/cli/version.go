package cli

import (
	"fmt"
	"io"

	"github.com/sspross/customcode-go/internal/version"
)

func VersionCommand() Command {
	return Command{
		Name:    "version",
		Summary: "print the version of this build",
		Run: func(_ []string, stdout, _ io.Writer) int {
			_, _ = fmt.Fprintln(stdout, version.Version)
			return 0
		},
	}
}
