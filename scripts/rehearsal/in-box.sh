#!/bin/sh
# Runs inside a box of scripts/rehearse-release.sh, as root: in-box.sh <function> [arguments]
set -eu

files=/opt/rehearsal
repository=https://github.com/sspross/customcode-go
wait_seconds=30

as_tester() {
	runuser -u tester -- env HOME=/home/tester XDG_RUNTIME_DIR="/run/user/$(id -u tester)" "$@"
}

wait_until() {
	waited=0
	until "$@" >/dev/null 2>&1; do
		waited=$((waited + 1))
		[ "$waited" -lt "$wait_seconds" ] || return 1
		sleep 1
	done
}

give_tester_a_user_session() {
	loginctl enable-linger tester
	wait_until test -S "/run/user/$(id -u tester)/bus"
}

answer_as_the_release_host() {
	systemd-run --quiet --unit release-stub "$files/releasestub" \
		-releases "$files/releases" -latest "" \
		-authority /usr/local/share/ca-certificates/release-stub.crt
	wait_until test -s /usr/local/share/ca-certificates/release-stub.crt
	update-ca-certificates >/dev/null 2>&1
	wait_until curl -fsSL -o /dev/null "$repository/releases/download/v$1/SHA256SUMS"
}

install_on_a_terminal() {
	script_version=$1
	version=$2
	typed=$3
	command="curl -fsSL $repository/releases/download/v$script_version/install.sh | sh -s -- --version $version"
	echo "\$ $command"
	if printf '%b' "$typed" | as_tester script -qec "$command" /dev/null >/tmp/install-output 2>&1; then
		status=0
	else
		status=$?
	fi
	tr -d '\r' </tmp/install-output
	return "$status"
}

tester_runs() {
	as_tester setsid -w sh -c "$1" </dev/null
}

outpost_service_pid() {
	as_tester systemctl --user show --property=MainPID --value customcode-outpost.service
}

"$@"
