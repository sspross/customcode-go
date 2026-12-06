#!/bin/sh
# Runs inside the throwaway container of scripts/test-install.sh, as root.
set -eu

test_directory=/opt/install-test
repository=https://github.com/sspross/customcode-go
install_command="curl -fsSL $repository/releases/latest/download/install.sh | sh"
uninstall_command=$(cat "$test_directory/documented-uninstall.sh")
binary=/usr/local/bin/customcode
data_directory=/var/lib/customcode
unit=customcode.service
output=/tmp/install-output
cookies=/tmp/cookies
tailscale_log=/var/log/tailscale-stand-in.log
wait_seconds=30

fail() {
	echo "FAILED: $*" >&2
	if [ -f "$output" ]; then
		sed 's/^/    | /' "$output" >&2
	fi
	exit 1
}

passed() {
	echo "    ok: $*"
}

wait_until() {
	waited=0
	until "$@" >/dev/null 2>&1; do
		waited=$((waited + 1))
		[ "$waited" -lt "$wait_seconds" ] || return 1
		sleep 1
	done
}

show_output() {
	if [ -n "${SHOW_OUTPUT:-}" ]; then
		sed 's/^/    | /' "$output"
	fi
}

as_tester() {
	runuser -u tester -- env HOME=/home/tester XDG_RUNTIME_DIR="/run/user/$(id -u tester)" "$@"
}

prepare() {
	systemd-run --quiet --unit release-stub "$test_directory/releasestub" \
		-releases "$test_directory/releases" -latest v0.2.0 \
		-authority /usr/local/share/ca-certificates/release-stub.crt
	wait_until test -s /usr/local/share/ca-certificates/release-stub.crt || fail "the release stub did not start"
	update-ca-certificates >/dev/null 2>&1
	wait_until curl -fsSL -o /dev/null "$repository/releases/download/v0.1.0/SHA256SUMS" ||
		fail "the release stub does not answer as $repository"
	loginctl enable-linger tester
	wait_until test -S "/run/user/$(id -u tester)/bus" || fail "tester has no systemd user session"
}

install_on_terminal() {
	typed=$1
	arguments=$2
	if printf '%s' "$typed" | as_tester script -qec "$install_command$arguments" /dev/null >"$output.raw" 2>&1; then
		status=0
	else
		status=$?
	fi
	tr -d '\r' <"$output.raw" >"$output"
	show_output
}

install_without_terminal() {
	arguments=$1
	if as_tester setsid -w sh -c "$install_command$arguments" </dev/null >"$output" 2>&1; then
		status=0
	else
		status=$?
	fi
	show_output
}

sudo_calls() {
	journalctl --sync >/dev/null 2>&1 || true
	journalctl --quiet --no-pager --identifier sudo | grep -c 'COMMAND=' || true
}

shown() {
	grep -qF -- "$1" "$output"
}

server_answers_on() {
	curl -fsS -o /dev/null "http://127.0.0.1:$1/healthz"
}

listens_on_loopback_only() {
	listeners=$(ss -Hltn "sport = :$1" | awk '{ print $4 }')
	[ "$listeners" = "127.0.0.1:$1" ]
}

installed_version() {
	"$binary" version
}

require_running_server() {
	version=$1
	port=$2
	[ "$status" -eq 0 ] || fail "the install exited $status"
	[ "$(installed_version)" = "$version" ] || fail "installed version is $(installed_version), want $version"
	systemctl is-active --quiet "$unit" || fail "$unit is not active"
	systemctl is-enabled --quiet "$unit" || fail "$unit is not enabled"
	server_answers_on "$port" || fail "the server does not answer on 127.0.0.1:$port"
	listens_on_loopback_only "$port" || fail "the server listens on more than loopback: $(ss -Hltn "sport = :$port")"
	main_pid=$(systemctl show --property=MainPID --value "$unit")
	[ "$(ps -o user= -p "$main_pid" | tr -d ' ')" = customcode ] || fail "the server does not run as customcode"
	passed "$unit runs version $version as customcode on 127.0.0.1:$port only"
}

outpost_runs_as_tester() {
	as_tester systemctl --user is-active --quiet customcode-outpost.service &&
		[ "$(pgrep -u tester -f 'outpost/outpost run' | wc -l)" -eq 1 ]
}

host_is_a_connected_machine() {
	curl -fsS -b "$cookies" "http://localhost:$1/api/machines" | grep -q '"connected":true'
}

uninstall_on_terminal() {
	typed=$1
	if printf '%s' "$typed" | as_tester script -qec "$uninstall_command" /dev/null >"$output.raw" 2>&1; then
		status=0
	else
		status=$?
	fi
	tr -d '\r' <"$output.raw" >"$output"
	show_output
}

require_no_server_left() {
	! systemctl is-active --quiet "$unit" || fail "$unit still runs"
	! systemctl cat "$unit" >/dev/null 2>&1 || fail "systemd still knows $unit"
	! pgrep -u customcode >/dev/null 2>&1 || fail "a process of customcode is left"
	! id -u customcode >/dev/null 2>&1 || fail "the user customcode is left"
	! getent group customcode >/dev/null || fail "the group customcode is left"
	for left in "$binary" "$data_directory" "/etc/systemd/system/$unit" "/etc/systemd/system/$unit.d"; do
		[ ! -e "$left" ] || fail "$left is left"
	done
}

scenario_fresh_then_upgrade() {
	echo "  a tampered binary"
	install_on_terminal "y
" " -s -- --version 0.9.9"
	[ "$status" -ne 0 ] || fail "a tampered binary was installed"
	shown "checksum mismatch for customcode-linux-" || fail "the mismatch was not named"
	[ "$(sudo_calls)" -eq 0 ] || fail "sudo ran before the checksum was verified"
	[ ! -e "$binary" ] && [ ! -e "/etc/systemd/system/$unit" ] && [ ! -e "$data_directory" ] ||
		fail "something was installed"
	! id customcode >/dev/null 2>&1 || fail "the system user was created"
	passed "aborted with no sudo call, no binary, no user, no unit"

	echo "  a fresh run pinned to 0.1.0, answering yes"
	install_on_terminal "y
" " -s -- --version 0.1.0"
	require_running_server 0.1.0 8000
	[ "$(sudo_calls)" -gt 0 ] || fail "the sudo calls of a real install are not in the journal, so the count above proves nothing"
	shown "This needs sudo for three things:" || fail "the three sudo actions were not announced"
	shown "ssh -L 8000:localhost:8000 tester@" || fail "no SSH forward line"
	setup_link=$(grep -o 'http://localhost:8000/accounts/setup/[A-Za-z0-9_-]*' "$output" | tail -n 1)
	[ -n "$setup_link" ] || fail "no setup link"
	passed "printed the SSH forward line and a setup link"
	shown "Enroll this host as your first Machine? [Y/n]" || fail "the enrollment question was not asked"
	wait_until outpost_runs_as_tester || fail "no Outpost service runs as tester"
	[ "$(stat -c %U "$data_directory")" = customcode ] && [ "$(stat -c %a "$data_directory")" = 750 ] ||
		fail "the data directory is not customcode's alone"
	curl -fsS -o /dev/null -c "$cookies" -d username=owner -d "password=correct horse battery staple" "$setup_link" ||
		fail "the setup link did not create the account"
	wait_until host_is_a_connected_machine 8000 || fail "this host is not a connected Machine"
	passed "this host is a connected Machine; its Outpost runs as tester under systemd --user"

	echo "  a second run with no pin, 0.2.0 being the latest stable release and 0.3.0-rc.1 the newest"
	install_on_terminal "" ""
	require_running_server 0.2.0 8000
	! shown "Enroll this host" || fail "the upgrade asked about enrollment again"
	! shown "setup link" || fail "the upgrade printed a setup link although an account exists"
	wait_until host_is_a_connected_machine 8000 ||
		fail "the account, its session or the Machine did not survive the upgrade"
	wait_until outpost_runs_as_tester || fail "the Outpost did not survive the upgrade"
	passed "upgraded in place; the account, its session and the connected Machine are still there"

	echo "  a run pinned to the pre-release"
	install_without_terminal " -s -- --version 0.3.0-rc.1"
	require_running_server 0.3.0-rc.1 8000

	echo "  the uninstall command of docs/install.md, answering no"
	uninstall_on_terminal "n
"
	[ "$status" -eq 0 ] || fail "the uninstall exited $status"
	shown "Remove all of it? [y/N]" || fail "the question was not asked"
	shown "Nothing was removed." || fail "the no was not confirmed"
	server_answers_on 8000 || fail "the server is gone after a no"
	outpost_runs_as_tester || fail "the Outpost is gone after a no"
	passed "a no removes nothing"

	echo "  the same command, answering yes"
	uninstall_on_terminal "y
"
	[ "$status" -eq 0 ] || fail "the uninstall exited $status"
	shown "the Outpost of tester" || fail "the Outpost was not named"
	require_no_server_left
	! pgrep -u tester -f 'outpost/outpost' >/dev/null 2>&1 || fail "an Outpost process of tester is left"
	left=$(cd /home/tester && find .customcode .config/systemd/user -type f 2>/dev/null || true)
	[ -z "$left" ] || fail "files are left in the home of tester: $left"
	passed "no server, no unit, no user, no data directory and no Outpost are left"

	echo "  the same command once more"
	uninstall_on_terminal ""
	[ "$status" -eq 0 ] || fail "the uninstall exited $status"
	shown "customcode is not installed on this host; nothing was removed." || fail "the empty host was not named"
	passed "a second run finds nothing to remove"
}

scenario_no_terminal() {
	echo "  a fresh run with no pin and no terminal"
	install_without_terminal ""
	require_running_server 0.2.0 8000
	shown "this host was not enrolled as a Machine" || fail "the skipped step was not named"
	enroll_line=$(grep -F "enroll-command" "$output" | sed 's/^ *//')
	[ "$enroll_line" = "sudo -u customcode $binary enroll-command --data-dir $data_directory | sh" ] ||
		fail "the command was not printed: $enroll_line"
	[ ! -e /home/tester/.customcode ] || fail "an Outpost was installed without a question"
	grep -q 'http://localhost:8000/accounts/setup/' "$output" || fail "no setup link"
	passed "skipped the enrollment, printed the command and the setup link"

	echo "  the printed command, run by tester"
	as_tester setsid -w sh -c "$enroll_line" </dev/null >"$output" 2>&1 || fail "the printed command failed"
	wait_until outpost_runs_as_tester || fail "no Outpost service runs as tester"
	passed "the printed command enrolls this host"
}

scenario_tailscale_and_settings() {
	cat >/usr/local/bin/tailscale <<STAND_IN
#!/bin/sh
echo "\$(id -un): tailscale \$*" >>$tailscale_log
case "\$1" in
status) echo '{"BackendState":"Running","Self":{"DNSName":"server.example.ts.net."}}' ;;
esac
STAND_IN
	chmod 755 /usr/local/bin/tailscale

	echo "  a fresh run on a host with a stand-in tailscale, answering yes, then no"
	install_on_terminal "y
n
" " -s -- --version 0.1.0"
	require_running_server 0.1.0 8000
	shown "  sudo $binary tailscale --data-dir $data_directory --port 8000 --yes" || fail "the command was not shown"
	grep -qxF "root: tailscale serve --bg http://127.0.0.1:8000" "$tailscale_log" ||
		fail "tailscale serve did not run as root: $(cat "$tailscale_log")"
	grep -q 'https://server.example.ts.net/accounts/setup/' "$output" || fail "the setup link is not under the new URL"
	! shown "ssh -L" || fail "an SSH forward line was printed although the URL is set"
	foreign=$(find "$data_directory" ! -user customcode | wc -l)
	[ "$foreign" -eq 0 ] || fail "the command left files in the data directory that customcode does not own: $(find "$data_directory" ! -user customcode)"
	passed "the command ran as root, set the URL, and every file in the data directory is still customcode's"

	echo "  a setting in a drop-in, then a second run"
	mkdir -p "/etc/systemd/system/$unit.d"
	printf '[Service]\nEnvironment=CUSTOMCODE_PORT=8100\n' >"/etc/systemd/system/$unit.d/override.conf"
	systemctl daemon-reload
	systemctl restart "$unit"
	install_without_terminal ""
	require_running_server 0.2.0 8100
	! shown "tailscale" || fail "the upgrade offered the tailscale command again"
	grep -q 'https://server.example.ts.net/accounts/setup/' "$output" || fail "the stored URL did not survive the upgrade"
	passed "the upgrade kept the port of the drop-in and the stored URL"
}

scenario_as_root() {
	echo "  a fresh run by root"
	if setsid -w sh -c "$install_command" </dev/null >"$output" 2>&1; then
		status=0
	else
		status=$?
	fi
	show_output
	require_running_server 0.2.0 8000
	[ "$(sudo_calls)" -eq 0 ] || fail "root went through sudo"
	shown "This script runs as root, and a Machine's shells should not." || fail "root was not told why the host is not enrolled"
	[ ! -e /root/.customcode ] || fail "an Outpost was installed for root"
	grep -q 'http://localhost:8000/accounts/setup/' "$output" || fail "no setup link"
	passed "installed without sudo, enrolled nothing, printed the setup link"

	echo "  the uninstall command of docs/install.md by root, without a terminal"
	mkdir -p "/etc/systemd/system/$unit.d"
	printf '[Service]\nEnvironment=CUSTOMCODE_PORT=8000\n' >"/etc/systemd/system/$unit.d/override.conf"
	if setsid -w sh -c "$uninstall_command" </dev/null >"$output" 2>&1; then
		fail "the uninstall ran without a terminal and without --yes"
	fi
	show_output
	shown "pass --yes to remove without the question" || fail "the refusal does not name --yes"
	server_answers_on 8000 || fail "the server is gone after the refusal"
	passed "without a terminal nothing is removed"

	echo "  the same command with --yes"
	setsid -w sh -c "$uninstall_command --yes" </dev/null >"$output" 2>&1 || fail "the uninstall failed"
	show_output
	require_no_server_left
	passed "no unit, no binary, no user and no data directory are left"
}

prepare
case "${1:-}" in
fresh_then_upgrade) scenario_fresh_then_upgrade ;;
no_terminal) scenario_no_terminal ;;
tailscale_and_settings) scenario_tailscale_and_settings ;;
as_root) scenario_as_root ;;
*)
	echo "usage: scenarios.sh fresh_then_upgrade|no_terminal|tailscale_and_settings|as_root" >&2
	exit 2
	;;
esac
