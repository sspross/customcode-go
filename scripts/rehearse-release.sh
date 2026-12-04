#!/bin/sh
# Rehearses a published release the way a user meets it, in throwaway containers only:
# a fresh box with systemd, the container try-out with its "Remove it" steps, and an
# upgrade in place from an older release. Nothing is installed on the machine running this.
#
#   RELEASE=0.1.0-rc.2 FIRST=0.1.0-rc.1 sh scripts/rehearse-release.sh
#
# The release files come from GitHub through gh (RELEASE_FILES_DIR=<dir holding v<version>
# directories> skips the download) and are served inside each box by the release stub, so
# the boxes need no network and a private repository works. The Outpost upgrade is proven
# against a server built from this checkout as version LATER.
set -eu

DOCKER="${DOCKER:-docker}"
GH="${GH:-gh}"
RELEASE="${RELEASE:-}"
FIRST="${FIRST:-}"
LATER="${LATER:-999.0.0}"
RELEASE_FILES_DIR="${RELEASE_FILES_DIR:-}"
PARTS="${PARTS:-fresh_box try_out upgrade_in_place}"
prefix="${REHEARSAL_PREFIX:-customcode-rehearsal}"
github_repository=sspross/customcode-go
boot_wait_seconds=60

if [ -z "$RELEASE" ]; then
	echo "usage: RELEASE=<version> [FIRST=<older version>] sh scripts/rehearse-release.sh" >&2
	exit 2
fi

root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
box_image=$prefix-box
tryout_image=$prefix-tryout:$RELEASE
tryout_container=$prefix-tryout
tryout_volume=$prefix-tryout-data
boxes="$prefix-fresh $prefix-vm $prefix-upgrade"

cleanup() {
	for name in $boxes $tryout_container; do
		"$DOCKER" rm --force --volumes "$name" >/dev/null 2>&1 || true
	done
	"$DOCKER" volume rm "$tryout_volume" >/dev/null 2>&1 || true
	"$DOCKER" image rm "$tryout_image" "$box_image" >/dev/null 2>&1 || true
	rm -rf "$work"
}
trap cleanup EXIT

ok() {
	echo "  ok: $*"
}

fail() {
	echo "FAILED: $*" >&2
	exit 1
}

indented() {
	sed 's/^/    | /'
}

arch=$("$DOCKER" version --format '{{.Server.Arch}}')
case "$arch" in
amd64 | arm64) ;;
aarch64) arch=arm64 ;;
x86_64) arch=amd64 ;;
*) fail "unsupported Docker architecture: $arch" ;;
esac

release_files() {
	version=$1
	target=$work/files/releases/v$version
	if [ -n "$RELEASE_FILES_DIR" ]; then
		cp -R "$RELEASE_FILES_DIR/v$version" "$target"
	else
		mkdir -p "$target"
		"$GH" release download "v$version" --repo "$github_repository" --dir "$target" \
			--pattern "customcode-linux-$arch" --pattern SHA256SUMS --pattern install.sh
	fi
	(cd "$target" && grep " customcode-linux-$arch\$" SHA256SUMS | sha256sum --check --quiet) ||
		fail "customcode-linux-$arch of v$version does not match its SHA256SUMS"
}

prepare() {
	mkdir -p "$work/files/releases"
	release_files "$RELEASE"
	[ -s "$work/files/releases/v$RELEASE/install.sh" ] || fail "release v$RELEASE has no install.sh"
	if [ -n "$FIRST" ]; then
		release_files "$FIRST"
	fi
	make -C "$root" dist VERSION="$LATER" DIST_DIR="$work/files/releases/v$LATER" >"$work/dist.log" 2>&1 || {
		cat "$work/dist.log" >&2
		fail "make dist of this checkout"
	}
	(cd "$root" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -o "$work/files/releasestub" ./internal/tools/releasestub)
	cp "$root/scripts/rehearsal/in-box.sh" "$work/files/in-box.sh"
	"$DOCKER" build --quiet --tag "$box_image" "$root/scripts/install-test" >/dev/null
}

start_box() {
	name=$1
	shift
	"$DOCKER" run --detach --name "$name" --privileged --cgroupns=private --network none \
		--tmpfs /run --tmpfs /run/lock --tmpfs /tmp "$@" "$box_image" >/dev/null
	"$DOCKER" cp --quiet "$work/files" "$name:/opt/rehearsal"
	waited=0
	until [ "$("$DOCKER" exec "$name" systemctl is-system-running 2>/dev/null)" = running ]; do
		waited=$((waited + 1))
		if [ "$waited" -ge "$boot_wait_seconds" ]; then
			"$DOCKER" exec "$name" systemctl --failed >&2 || true
			fail "systemd did not finish booting in $name"
		fi
		sleep 1
	done
	in_box "$name" give_tester_a_user_session || fail "tester has no systemd user session in $name"
}

start_box_behind_the_release_host() {
	start_box "$1" --hostname server --add-host server:127.0.0.1 \
		--add-host github.com:127.0.0.1 --add-host release-assets.githubusercontent.com:127.0.0.1
	in_box "$1" answer_as_the_release_host "$RELEASE" || fail "the release stub does not answer in $1"
}

in_box() {
	name=$1
	shift
	"$DOCKER" exec "$name" sh /opt/rehearsal/in-box.sh "$@"
}

in_browser() {
	NODE_PATH="$root/web/node_modules" REHEARSAL_DOCKER="$DOCKER" node "$root/scripts/rehearsal/browse.cjs" "$@"
}

server_version_in() {
	"$DOCKER" exec "$1" /usr/local/bin/customcode version
}

status_with_the_session() {
	"$DOCKER" exec "$1" curl -s -o /dev/null -w '%{http_code}' -b /tmp/cookies "http://localhost:$2/api/me"
}

fresh_box() {
	box=$prefix-fresh
	log=$work/fresh-box.log
	echo "fresh box: the install script of v$RELEASE on a host with systemd"
	start_box_behind_the_release_host "$box"
	in_box "$box" install_on_a_terminal "$RELEASE" "$RELEASE" 'y\n' >"$log" 2>&1 || {
		indented <"$log"
		fail "the install exited non-zero"
	}
	indented <"$log"
	grep -qF "customcode $RELEASE for linux-$arch: the download matches its SHA256SUMS entry." "$log" || fail "no checksum line"
	grep -qF "This needs sudo for three things:" "$log" || fail "the three sudo actions were not named"
	grep -qF "Enroll this host as your first Machine? [Y/n]" "$log" || fail "no enrollment question"
	grep -qF "This host is enrolled as a Machine; its Outpost runs as tester." "$log" || fail "the host was not enrolled"
	grep -qF "ssh -L 8000:localhost:8000 tester@server" "$log" || fail "no SSH forward line"
	setup_link=$(grep -o 'http://localhost:8000/accounts/setup/[A-Za-z0-9_-]*' "$log" | tail -n 1)
	[ -n "$setup_link" ] || fail "no setup link"
	ok "checksum verified, three sudo actions named, host enrolled, SSH forward line and setup link printed"
	[ "$(server_version_in "$box")" = "$RELEASE" ] || fail "the server is not $RELEASE"
	[ "$("$DOCKER" exec "$box" ss -Hltn 'sport = :8000' | awk '{ print $4 }')" = "127.0.0.1:8000" ] ||
		fail "the server listens on more than loopback"
	ok "customcode.service runs $RELEASE on 127.0.0.1:8000 only"
	EXPECT_VERSION=$RELEASE in_browser first_run "$box" 8000 "$setup_link" server || fail "the browser part failed"

	echo "Outpost upgrade: the released Outpost of v$RELEASE follows a server of this checkout, built as $LATER"
	pid_before=$(in_box "$box" outpost_service_pid)
	released_outpost=$("$DOCKER" exec "$box" sha256sum /home/tester/.customcode/outpost/outpost | cut -d ' ' -f 1)
	grep -q "^$released_outpost  outpost-linux-$arch\$" "$work/files/releases/v$RELEASE/SHA256SUMS" ||
		fail "the installed Outpost is not the released outpost-linux-$arch"
	ok "the installed Outpost is the released one, $released_outpost"
	in_box "$box" install_on_a_terminal "$RELEASE" "$LATER" '' >"$log" 2>&1 || {
		indented <"$log"
		fail "the server upgrade exited non-zero"
	}
	[ "$(server_version_in "$box")" = "$LATER" ] || fail "the server was not upgraded to $LATER"
	OLD_VERSION=$RELEASE EXPECT_VERSION=$LATER in_browser outpost_follows "$box" 8000 || fail "the browser part failed"
	[ "$("$DOCKER" exec "$box" /home/tester/.customcode/outpost/outpost version)" = "$LATER" ] ||
		fail "the Outpost binary was not replaced"
	[ "$("$DOCKER" exec "$box" sha256sum /home/tester/.customcode/outpost/outpost.previous | cut -d ' ' -f 1)" = "$released_outpost" ] ||
		fail "outpost.previous is not the released Outpost"
	[ "$(in_box "$box" outpost_service_pid)" = "$pid_before" ] || fail "the Outpost service's main process changed"
	ok "the Outpost replaced itself in place as process $pid_before and keeps the released build as outpost.previous"
	"$DOCKER" rm --force --volumes "$box" >/dev/null
}

try_out() {
	vm=$prefix-vm
	echo "try-out: an image built from the released binary of v$RELEASE, server container and Outpost in one stand-in for a VM"
	"$DOCKER" build --quiet --file "$root/Dockerfile" --build-arg VERSION="$RELEASE" --tag "$tryout_image" \
		"$work/files/releases/v$RELEASE" >/dev/null
	[ "$("$DOCKER" run --rm "$tryout_image" version)" = "$RELEASE" ] || fail "the image does not hold $RELEASE"
	start_box "$vm"
	"$DOCKER" run --detach --name "$tryout_container" --volume "$tryout_volume:/var/lib/customcode" \
		--network "container:$vm" "$tryout_image" >/dev/null
	in_box "$vm" wait_until curl -fsS -o /dev/null http://localhost:8000/healthz ||
		fail "the server does not answer on localhost:8000"
	setup_link=$("$DOCKER" logs "$tryout_container" 2>&1 | sed -n 's/^setup link: //p' | tail -n 1)
	[ -n "$setup_link" ] || fail "no setup link in the container log"
	ok "the container log holds the setup link"
	in_browser try_out "$vm" 8000 "$setup_link" || fail "the browser part failed"
	"$DOCKER" exec "$tryout_container" customcode enroll-command --name laptop 2>/dev/null |
		grep -q '^curl -fsS http://localhost:8000/outpost/install.sh | sh -s -- --token ' ||
		fail "docker exec ... enroll-command did not print the command"
	ok "docker exec ... enroll-command prints the command too"

	echo "try-out: Remove it"
	in_box "$vm" tester_runs "\$HOME/.customcode/outpost/outpost uninstall" | indented
	left=$("$DOCKER" exec "$vm" sh -c 'cd /home/tester && find .customcode .gemini .config/systemd/user -type f 2>/dev/null; pgrep -u tester -fa outpost/outpost; true')
	[ -z "$left" ] || fail "the uninstall left: $left"
	ok "no file of customcode in the home directory, no unit file, no Outpost process"
	"$DOCKER" rm --force "$tryout_container" >/dev/null
	"$DOCKER" volume rm "$tryout_volume" >/dev/null
	"$DOCKER" image rm "$tryout_image" >/dev/null
	ok "container, volume and image removed"
	"$DOCKER" rm --force --volumes "$vm" >/dev/null
}

upgrade_in_place() {
	box=$prefix-upgrade
	log=$work/upgrade.log
	data_directory=/var/lib/customcode
	drop_in=/etc/systemd/system/customcode.service.d/override.conf
	if [ -z "$FIRST" ]; then
		echo "upgrade in place: skipped, FIRST names no older release"
		return 0
	fi
	echo "upgrade in place: v$FIRST under the unit and the data directory, then the install command again for v$RELEASE"
	start_box_behind_the_release_host "$box"
	in_box "$box" install_on_a_terminal "$RELEASE" "$FIRST" 'n\n' >"$log" 2>&1 || {
		indented <"$log"
		fail "installing $FIRST exited non-zero"
	}
	[ "$(server_version_in "$box")" = "$FIRST" ] || fail "the server is not $FIRST"
	"$DOCKER" exec "$box" sh -c "mkdir -p $(dirname "$drop_in") && printf '[Service]\nEnvironment=CUSTOMCODE_PORT=8100\n' >$drop_in && systemctl daemon-reload && systemctl restart customcode"
	in_box "$box" wait_until curl -fsS -o /dev/null http://127.0.0.1:8100/healthz ||
		fail "$FIRST does not answer on the port of the drop-in"
	setup_link=$("$DOCKER" exec "$box" runuser -u customcode -- /usr/local/bin/customcode setup-link --data-dir "$data_directory" --port 8100)
	"$DOCKER" exec "$box" curl -fsS -o /dev/null -c /tmp/cookies -d username=owner -d "password=correct horse battery staple" "$setup_link" ||
		fail "the setup link of $FIRST did not create the account"
	[ "$(status_with_the_session "$box" 8100)" = 200 ] || fail "no session on $FIRST"
	ok "$FIRST runs on the drop-in's port 8100 with an account and a session"

	in_box "$box" install_on_a_terminal "$RELEASE" "$RELEASE" '' >"$log" 2>&1 || {
		indented <"$log"
		fail "the upgrade exited non-zero"
	}
	indented <"$log"
	grep -qF "customcode is installed here already" "$log" || fail "the run did not say it upgrades"
	if grep -q "Enroll this host\|accounts/setup" "$log"; then
		fail "the upgrade asked or printed what only a first run does"
	fi
	[ "$(server_version_in "$box")" = "$RELEASE" ] || fail "the server was not upgraded"
	[ "$(status_with_the_session "$box" 8100)" = 200 ] || fail "the port of the drop-in or the session did not survive"
	ok "$RELEASE answers on the kept port 8100 and the session opened on $FIRST still works"
	backups=$("$DOCKER" exec "$box" ls "$data_directory/backups")
	[ "$(echo "$backups" | grep -c -- "-$FIRST.db\$")" -eq 1 ] || fail "no backup of the $FIRST database: $backups"
	ok "the database of $FIRST was copied to backups/$backups before the migration"

	in_box "$box" tester_runs "sudo -u customcode /usr/local/bin/customcode enroll-command --data-dir $data_directory --port 8100 | sh" | indented
	in_browser after_server_upgrade "$box" 8100 "" server || fail "the browser part failed"
	"$DOCKER" rm --force --volumes "$box" >/dev/null
}

prepare
for part in $PARTS; do
	case "$part" in
	fresh_box | try_out | upgrade_in_place) "$part" ;;
	*) fail "unknown part: $part (fresh_box, try_out, upgrade_in_place)" ;;
	esac
done
echo "the rehearsal of v$RELEASE passed"
