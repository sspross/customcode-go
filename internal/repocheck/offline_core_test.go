package repocheck_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/sspross/customcode-go/internal/outbound"
)

const (
	offlineCoreModeVariable     = "OFFLINE_CORE_MODE"
	offlineCoreEarlierVariable  = "OFFLINE_CORE_EARLIER_RELEASE"
	offlineCoreLaterVariable    = "OFFLINE_CORE_LATER_RELEASE"
	offlineCoreRequiredVariable = "OFFLINE_CORE_REQUIRED"
	offlineCoreScenario         = "TestInsideANetworkNamespaceTheCoreWorksAndThreeFeaturesDegrade"
	offlineCoreEarlierVersion   = "0.1.0"
	offlineCoreLaterVersion     = "0.2.0"
	offlineCoreTimeout          = "10m"
	noRouteOut                  = "no-route"
	everyPacketDropped          = "black-hole"
	blackHoleInterface          = "offline0"
	unreachableNameserver       = "192.0.2.53"
	addressNoHostAnswersAt      = "198.51.100.1"
	resolverFileMode            = 0o644
)

const cutOffNamespaceScript = `set -eu
mode="$1"
resolv_conf="$2"
nsswitch_conf="$3"
login_profile="$4"
hosts="$5"
real_uid="$6"
real_gid="$7"
shift 7
ip link set lo up
if [ "$mode" = "` + everyPacketDropped + `" ]; then
	ip link add ` + blackHoleInterface + ` type dummy
	ip addr add 198.18.0.1/24 dev ` + blackHoleInterface + `
	ip link set ` + blackHoleInterface + ` up
	ip route add default dev ` + blackHoleInterface + `
fi
mount --bind "$resolv_conf" /etc/resolv.conf
mount --bind "$hosts" /etc/hosts
if [ -e /etc/nsswitch.conf ]; then
	mount --bind "$nsswitch_conf" /etc/nsswitch.conf
fi
if [ -e /etc/profile ]; then
	mount --bind "$login_profile" /etc/profile
fi
exec unshare --user --map-user="$real_uid" --map-group="$real_gid" "$@"
`

type cutOffNamespace struct {
	resolvConf   string
	nsswitchConf string
	loginProfile string
	hosts        string
}

func (n cutOffNamespace) command(mode string, inside ...string) *exec.Cmd {
	arguments := append([]string{
		"--user", "--map-root-user", "--net", "--mount", "sh", "-c", cutOffNamespaceScript, "sh",
		mode, n.resolvConf, n.nsswitchConf, n.loginProfile, n.hosts, strconv.Itoa(os.Getuid()), strconv.Itoa(os.Getgid()),
	}, inside...)
	return exec.Command("unshare", arguments...)
}

func cutOffNamespaceOrSkip(t *testing.T) cutOffNamespace {
	t.Helper()
	directory := t.TempDir()
	namespace := cutOffNamespace{
		resolvConf:   filepath.Join(directory, "resolv.conf"),
		nsswitchConf: filepath.Join(directory, "nsswitch.conf"),
		loginProfile: filepath.Join(directory, "profile"),
		hosts:        filepath.Join(directory, "hosts"),
	}
	listedHosts := "127.0.0.1 localhost\n::1 localhost\n"
	for _, connection := range outbound.Connections {
		for _, host := range connection.Hosts {
			listedHosts += addressNoHostAnswersAt + " " + host + "\n"
		}
	}
	files := map[string]string{
		namespace.resolvConf:   "nameserver " + unreachableNameserver + "\n",
		namespace.nsswitchConf: "hosts: files dns\n",
		namespace.loginProfile: "",
		namespace.hosts:        listedHosts,
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), resolverFileMode); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []string{noRouteOut, everyPacketDropped} {
		output, err := namespace.command(mode, "true").CombinedOutput()
		if err == nil {
			continue
		}
		reason := "this host gives an unprivileged user no " + mode + " network namespace (unshare, ip, a dummy interface): " + err.Error() + "\n" + string(output)
		if os.Getenv(offlineCoreRequiredVariable) != "" {
			t.Fatal(reason)
		}
		t.Skip(reason + "\nmake test.offline fails instead of skipping")
	}
	return namespace
}

func TestWithTheNetworkCutForRealTheCoreWorksAndThreeFeaturesDegrade(t *testing.T) {
	namespace := cutOffNamespaceOrSkip(t)
	earlierRelease := makeBuild(t, "VERSION="+offlineCoreEarlierVersion, "CGO_ENABLED=0")
	laterRelease := makeBuild(t, "VERSION="+offlineCoreLaterVersion, "CGO_ENABLED=0")
	testBinary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	for _, mode := range []string{noRouteOut, everyPacketDropped} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			inside := namespace.command(mode, testBinary,
				"-test.run", "^"+offlineCoreScenario+"$", "-test.v", "-test.count=1", "-test.timeout", offlineCoreTimeout)
			inside.Env = append(os.Environ(),
				offlineCoreModeVariable+"="+mode,
				offlineCoreEarlierVariable+"="+earlierRelease,
				offlineCoreLaterVariable+"="+laterRelease,
				"TMPDIR="+t.TempDir(),
			)
			output, err := inside.CombinedOutput()
			t.Logf("inside the %s namespace:\n%s", mode, output)
			if err != nil {
				t.Fatalf("the scenario failed inside the %s namespace: %v", mode, err)
			}
		})
	}
}
