#!/bin/sh
# Runs scripts/install.sh for real in throwaway containers that boot systemd, against a
# stub that answers as the release host. Nothing is installed on the machine running this.
set -eu

DOCKER="${DOCKER:-docker}"
RELEASES_DIR="${RELEASES_DIR:-}"
IMAGE="${INSTALL_TEST_IMAGE:-customcode-install-test}"
SCENARIOS="${SCENARIOS:-fresh_then_upgrade no_terminal tailscale_and_settings as_root}"
versions="0.1.0 0.2.0 0.3.0-rc.1"
tampered_version=0.9.9
boot_wait_seconds=60

root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
container=""
cleanup() {
	if [ -n "$container" ]; then
		"$DOCKER" rm --force --volumes "$container" >/dev/null 2>&1 || true
	fi
	rm -rf "$work"
}
trap cleanup EXIT

arch=$("$DOCKER" version --format '{{.Server.Arch}}')
case "$arch" in
amd64 | arm64) ;;
aarch64) arch=arm64 ;;
x86_64) arch=amd64 ;;
*)
	echo "unsupported Docker architecture: $arch" >&2
	exit 1
	;;
esac

mkdir -p "$work/files/releases"
for version in $versions; do
	if [ -n "$RELEASES_DIR" ]; then
		cp -R "$RELEASES_DIR/v$version" "$work/files/releases/v$version"
	else
		make -C "$root" dist VERSION="$version" DIST_DIR="$work/files/releases/v$version" >"$work/dist-$version.log" 2>&1 || {
			cat "$work/dist-$version.log" >&2
			exit 1
		}
	fi
	cp "$root/scripts/install.sh" "$work/files/releases/v$version/install.sh"
done
cp -R "$work/files/releases/v0.1.0" "$work/files/releases/v$tampered_version"
echo "tampered" >>"$work/files/releases/v$tampered_version/customcode-linux-$arch"

(cd "$root" && CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -o "$work/files/releasestub" ./internal/tools/releasestub)
cp "$root/scripts/install-test/scenarios.sh" "$work/files/scenarios.sh"
awk '/^## /{ in_section = ($0 == "## Uninstall") } in_section && /^```/{ in_block = !in_block; next } in_section && in_block' \
	"$root/docs/install.md" >"$work/files/documented-uninstall.sh"
[ "$(wc -l <"$work/files/documented-uninstall.sh")" -eq 1 ] || {
	echo "docs/install.md does not have exactly one command under \"## Uninstall\"" >&2
	exit 1
}
"$DOCKER" build --quiet --tag "$IMAGE" "$root/scripts/install-test" >/dev/null

for scenario in $SCENARIOS; do
	echo "$scenario"
	container=$("$DOCKER" run --detach --privileged --cgroupns=private --network none \
		--hostname server --add-host server:127.0.0.1 \
		--tmpfs /run --tmpfs /run/lock --tmpfs /tmp \
		--add-host github.com:127.0.0.1 --add-host release-assets.githubusercontent.com:127.0.0.1 \
		"$IMAGE")
	"$DOCKER" cp --quiet "$work/files" "$container:/opt/install-test"
	waited=0
	until [ "$("$DOCKER" exec "$container" systemctl is-system-running 2>/dev/null)" = running ]; do
		waited=$((waited + 1))
		if [ "$waited" -ge "$boot_wait_seconds" ]; then
			echo "systemd did not finish booting in the container" >&2
			"$DOCKER" exec "$container" systemctl --failed >&2 || true
			exit 1
		fi
		sleep 1
	done
	"$DOCKER" exec --env SHOW_OUTPUT="${SHOW_OUTPUT:-}" "$container" sh /opt/install-test/scenarios.sh "$scenario"
	"$DOCKER" rm --force --volumes "$container" >/dev/null
	container=""
done
echo "every scenario passed"
