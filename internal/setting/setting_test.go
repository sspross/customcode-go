package setting_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/setting"
)

var (
	dataDir = setting.Setting{Flag: "data-dir", EnvVar: "CUSTOMCODE_DATA_DIR", Help: "directory of the database"}
	port    = setting.Setting{Flag: "port", EnvVar: "CUSTOMCODE_PORT", Default: "8000", Help: "port to bind"}
	name    = setting.Setting{Flag: "name", DefaultText: "this host's name", Help: "name of the Machine"}
	yes     = setting.Setting{Flag: "yes", Switch: true, Help: "do not ask"}
	send    = setting.Setting{Flag: "send", Switch: true, Internal: true}
	level   = setting.Setting{EnvVar: "CUSTOMCODE_OUTPOST_LOG_LEVEL", Default: "info", Help: "log level"}
)

func TestAFlagWinsOverItsVariableAndTheVariableOverTheDefault(t *testing.T) {
	t.Setenv("CUSTOMCODE_DATA_DIR", "/from/environment")
	t.Setenv("CUSTOMCODE_PORT", "")
	flags := setting.NewFlags("customcode serve", io.Discard, []setting.Setting{dataDir, port, yes})
	if err := flags.Parse(nil); err != nil {
		t.Fatal(err)
	}
	if got := flags.String(dataDir); got != "/from/environment" {
		t.Errorf("data-dir = %q, want the variable's value", got)
	}
	if got := flags.String(port); got != "8000" {
		t.Errorf("port = %q, want the default, an empty variable counts as unset", got)
	}
	if flags.Bool(yes) || flags.Given(dataDir) {
		t.Error("a flag that was not passed reads as given")
	}

	flags = setting.NewFlags("customcode serve", io.Discard, []setting.Setting{dataDir, port, yes})
	if err := flags.Parse([]string{"--data-dir", "/from/flag", "--yes", "rest"}); err != nil {
		t.Fatal(err)
	}
	if got := flags.String(dataDir); got != "/from/flag" {
		t.Errorf("data-dir = %q, want the flag's value", got)
	}
	if !flags.Bool(yes) || !flags.Given(dataDir) || flags.NArg() != 1 {
		t.Errorf("yes=%v given=%v narg=%d, want true, true, 1", flags.Bool(yes), flags.Given(dataDir), flags.NArg())
	}
}

func TestASettingWithoutAFlagIsReadFromItsVariable(t *testing.T) {
	flags := setting.NewFlags("outpost run", io.Discard, []setting.Setting{level})
	if got := flags.String(level); got != "info" {
		t.Errorf("level = %q, want the default", got)
	}
	t.Setenv("CUSTOMCODE_OUTPOST_LOG_LEVEL", "debug")
	if got := flags.String(level); got != "debug" {
		t.Errorf("level = %q, want the variable's value", got)
	}
}

func TestTheHelpTextComesFromTheSettingAndLeavesInternalFlagsOut(t *testing.T) {
	var printed bytes.Buffer
	flags := setting.NewFlags("customcode enroll-command", &printed, []setting.Setting{dataDir, port, name, send})
	if err := flags.Parse([]string{"-h"}); err == nil {
		t.Fatal("-h parsed without an error")
	}
	want := `Usage of customcode enroll-command:
  -data-dir string
    	directory of the database (CUSTOMCODE_DATA_DIR)
  -name string
    	name of the Machine (default: this host's name)
  -port string
    	port to bind (CUSTOMCODE_PORT) (default "8000")
`
	if printed.String() != want {
		t.Errorf("help text:\n%s\nwant:\n%s", printed.String(), want)
	}
}

func TestAnInternalFlagStillParses(t *testing.T) {
	flags := setting.NewFlags("outpost statusline", io.Discard, []setting.Setting{send})
	if err := flags.Parse([]string{"--send"}); err != nil || !flags.Bool(send) {
		t.Errorf("--send: err=%v value=%v", err, flags.Bool(send))
	}
}

func TestReadingASettingTheCommandDoesNotListPanics(t *testing.T) {
	flags := setting.NewFlags("customcode serve", io.Discard, []setting.Setting{dataDir})
	defer func() {
		recovered, _ := recover().(string)
		if !strings.Contains(recovered, "--port is not a setting of customcode serve") {
			t.Errorf("recovered %q", recovered)
		}
	}()
	_ = flags.String(port)
}
