package setting

import (
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
)

type Setting struct {
	Flag        string
	EnvVar      string
	Default     string
	DefaultText string
	Help        string
	Switch      bool
	Required    bool
	Internal    bool
}

func (setting Setting) Label() string {
	if setting.Flag != "" {
		return "--" + setting.Flag
	}
	return setting.EnvVar
}

func (setting Setting) usage() string {
	usage := setting.Help
	if setting.DefaultText != "" {
		usage += " (default: " + setting.DefaultText + ")"
	}
	if setting.EnvVar != "" {
		usage += " (" + setting.EnvVar + ")"
	}
	return usage
}

func (setting Setting) fromEnvironment() string {
	if setting.EnvVar != "" {
		if value := os.Getenv(setting.EnvVar); value != "" {
			return value
		}
	}
	return setting.Default
}

type Flags struct {
	command  string
	settings []Setting
	set      *flag.FlagSet
	texts    map[string]*string
	switches map[string]*bool
}

func NewFlags(command string, output io.Writer, settings []Setting) *Flags {
	flags := &Flags{
		command:  command,
		settings: settings,
		set:      flag.NewFlagSet(command, flag.ContinueOnError),
		texts:    map[string]*string{},
		switches: map[string]*bool{},
	}
	flags.set.SetOutput(output)
	shown := flag.NewFlagSet(command, flag.ContinueOnError)
	shown.SetOutput(output)
	for _, each := range settings {
		if each.Flag == "" {
			continue
		}
		if each.Switch {
			flags.switches[each.Flag] = flags.set.Bool(each.Flag, false, each.usage())
		} else {
			flags.texts[each.Flag] = flags.set.String(each.Flag, each.fromEnvironment(), each.usage())
		}
		if each.Internal {
			continue
		}
		if each.Switch {
			shown.Bool(each.Flag, false, each.usage())
		} else {
			shown.String(each.Flag, each.Default, each.usage())
		}
	}
	flags.set.Usage = func() {
		_, _ = fmt.Fprintf(output, "Usage of %s:\n", command)
		shown.PrintDefaults()
	}
	return flags
}

func (flags *Flags) Parse(args []string) error {
	return flags.set.Parse(args)
}

func (flags *Flags) NArg() int {
	return flags.set.NArg()
}

func (flags *Flags) String(setting Setting) string {
	flags.mustList(setting)
	if value, isFlag := flags.texts[setting.Flag]; isFlag {
		return *value
	}
	return setting.fromEnvironment()
}

func (flags *Flags) Bool(setting Setting) bool {
	flags.mustList(setting)
	value, isSwitch := flags.switches[setting.Flag]
	return isSwitch && *value
}

func (flags *Flags) Given(setting Setting) bool {
	flags.mustList(setting)
	given := false
	flags.set.Visit(func(passed *flag.Flag) {
		given = given || passed.Name == setting.Flag
	})
	return given
}

func (flags *Flags) mustList(setting Setting) {
	if !slices.Contains(flags.settings, setting) {
		panic(setting.Label() + " is not a setting of " + flags.command)
	}
}
