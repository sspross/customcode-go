#!/bin/sh
set -eu

repository=https://github.com/sspross/customcode-go
binary_path=/usr/local/bin/customcode
data_directory=/var/lib/customcode
service_user=customcode
unit_name=customcode.service
unit_path=/etc/systemd/system/$unit_name
default_port=8000
health_wait_seconds=30
outpost_binary_in_home=.customcode/outpost/outpost

fail() {
	echo "customcode: $*" >&2
	exit 1
}

usage() {
	echo "usage: install.sh [--version <version>]" >&2
	echo "       install.sh --uninstall [--yes]" >&2
	exit 2
}

is_root() {
	[ "$(id -u)" -eq 0 ]
}

as_root() {
	if is_root; then
		"$@"
	else
		sudo "$@"
	fi
}

as_service_user() {
	if is_root; then
		runuser -u "$service_user" -- "$@"
	else
		sudo -u "$service_user" "$@"
	fi
}

has_terminal() {
	(exec </dev/tty >/dev/tty) 2>/dev/null
}

ask() {
	printf '%s ' "$1" >/dev/tty
	IFS= read -r answer </dev/tty || answer=""
}

unit_setting() {
	printf '%s\n' "$unit_environment" | tr ' ' '\n' | sed -n "s/^$1=//p" | tail -n 1
}

server_cli() {
	cli_command=$1
	shift
	if [ -n "$url_setting" ]; then
		as_service_user "$binary_path" "$cli_command" --data-dir "$data_directory" --port "$port" --url "$url_setting" "$@"
	else
		as_service_user "$binary_path" "$cli_command" --data-dir "$data_directory" --port "$port" "$@"
	fi
}

checksum_of() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d ' ' -f 1
	else
		shasum -a 256 "$1" | cut -d ' ' -f 1
	fi
}

latest_stable_version() {
	location=$(curl -fsS --proto =https -o /dev/null -w '%{redirect_url}' "$repository/releases/latest") ||
		fail "could not ask $repository/releases/latest for the latest release"
	case "$location" in
	"$repository/releases/tag/v"*) latest=${location#"$repository/releases/tag/v"} ;;
	*) fail "there is no stable release at $repository/releases; pin a version with --version <version>" ;;
	esac
	case "$latest" in
	*-*) fail "the latest release $latest is a pre-release; it is installed only when pinned with --version $latest" ;;
	esac
	echo "$latest"
}

download() {
	curl -fsSL --proto =https --proto-redir =https -o "$2" "$1" || fail "could not download $1"
}

wait_for_server() {
	waited_seconds=0
	while [ "$waited_seconds" -lt "$health_wait_seconds" ]; do
		if curl -fsS -o /dev/null "http://127.0.0.1:$port/healthz" 2>/dev/null ||
			curl -fsSk -o /dev/null "https://127.0.0.1:$port/healthz" 2>/dev/null; then
			return 0
		fi
		sleep 1
		waited_seconds=$((waited_seconds + 1))
	done
	fail "the server did not answer on 127.0.0.1:$port within $health_wait_seconds seconds; see: ${sudo_prefix}journalctl -u $unit_name -n 50"
}

write_unit() {
	cat >"$1" <<UNIT
[Unit]
Description=customcode server
After=network-online.target
Wants=network-online.target

[Service]
User=$service_user
Group=$service_user
Environment=CUSTOMCODE_DATA_DIR=$data_directory
ExecStart=$binary_path serve
Restart=on-failure
RestartSec=5
NoNewPrivileges=true
ProtectSystem=strict
ReadWritePaths=$data_directory
PrivateTmp=true

[Install]
WantedBy=multi-user.target
UNIT
}

install_with_sudo() {
	echo "This needs ${sudo_prefix:+sudo for }three things:"
	echo "  1. the binary $binary_path"
	echo "  2. the system user $service_user with its data directory $data_directory"
	echo "  3. the systemd unit $unit_path, enabled and started"
	if [ "$upgrade" = yes ]; then
		echo "customcode is installed here already: this run replaces the binary and restarts the server."
		echo "Data and settings stay as they are."
	fi

	as_root install -m 0755 -o root -g root "$work/$asset" "$binary_path.new"
	as_root mv -f "$binary_path.new" "$binary_path"

	if ! id -u "$service_user" >/dev/null 2>&1; then
		as_root useradd --system --user-group --home-dir "$data_directory" --no-create-home \
			--shell /usr/sbin/nologin "$service_user"
	fi
	as_root install -d -m 0750 -o "$service_user" -g "$service_user" "$data_directory"

	write_unit "$work/$unit_name"
	as_root install -m 0644 -o root -g root "$work/$unit_name" "$unit_path"
	as_root systemctl daemon-reload
	as_root systemctl enable --quiet "$unit_name"
	as_root systemctl restart "$unit_name"
}

offer_tailscale() {
	command -v tailscale >/dev/null 2>&1 || return 0
	echo
	echo "Tailscale is installed on this host. This command runs 'tailscale serve' for port $port"
	echo "and sets the customcode URL to this host's tailnet name:"
	echo "  $sudo_prefix$binary_path tailscale --data-dir $data_directory --port $port --yes"
	if ! has_terminal; then
		echo "There is no terminal to ask on, so it was not run. After running it, restart the server:"
		echo "  ${sudo_prefix}systemctl restart $unit_name"
		return 0
	fi
	ask "Run it now? [y/N]"
	case "$answer" in
	y | Y | yes | Yes | YES) ;;
	*)
		echo "Not run. The server stays reachable on this host only."
		return 0
		;;
	esac
	if as_root "$binary_path" tailscale --data-dir "$data_directory" --port "$port" --yes; then
		as_root systemctl restart "$unit_name"
		wait_for_server
	else
		echo "The URL was left unset. If a link was printed above, open it and allow what it asks for, then run:"
		echo "  $sudo_prefix$binary_path tailscale --data-dir $data_directory --port $port --yes"
		echo "  ${sudo_prefix}systemctl restart $unit_name"
	fi
}

offer_host_enrollment() {
	enroll_line="sudo -u $service_user $binary_path enroll-command$printed_cli_flags | sh"
	echo
	if is_root; then
		echo "This script runs as root, and a Machine's shells should not. To enroll this host as a"
		echo "Machine, run this as the user whose shells you want:"
		echo "  $enroll_line"
		return 0
	fi
	if ! has_terminal; then
		echo "There is no terminal to ask on, so this host was not enrolled as a Machine. To enroll it,"
		echo "run this as the user whose shells you want:"
		echo "  $enroll_line"
		return 0
	fi
	ask "Enroll this host as your first Machine? [Y/n]"
	case "$answer" in
	n | N | no | No | NO)
		echo "Not enrolled. To enroll this host later:"
		echo "  $enroll_line"
		return 0
		;;
	esac
	if ! enroll_command=$(server_cli enroll-command --url "http://localhost:$port" 2>"$work/enroll-command.err"); then
		cat "$work/enroll-command.err" >&2
		echo "This host was not enrolled; the server is installed and running. To retry:"
		echo "  $enroll_line"
		return 0
	fi
	if sh -c "$enroll_command"; then
		echo "This host is enrolled as a Machine; its Outpost runs as $(id -un)."
	else
		echo "Enrolling this host failed; the server is installed and running. To retry:"
		echo "  $enroll_line"
	fi
}

print_setup_link() {
	if ! setup_link=$(server_cli setup-link 2>"$work/setup-link.err"); then
		if ! grep -q "an account exists already" "$work/setup-link.err"; then
			cat "$work/setup-link.err" >&2
		fi
		return 0
	fi
	echo
	case "$setup_link" in
	http://localhost:*)
		echo "The server listens on this host only. To open it from your own computer, forward the port:"
		echo "  ssh -L $port:localhost:$port $(id -un)@$(uname -n)"
		echo "Then create your account with this setup link:"
		;;
	*) echo "Create your account with this setup link:" ;;
	esac
	echo "  $setup_link"
}

uninstall() {
	outpost_binary=${HOME:-}/$outpost_binary_in_home
	remove_outpost=no
	if ! is_root && [ -x "$outpost_binary" ]; then
		remove_outpost=yes
	fi
	service_user_exists=no
	if id -u "$service_user" >/dev/null 2>&1; then
		service_user_exists=yes
	fi
	if [ "$remove_outpost" = no ] && [ "$service_user_exists" = no ] && [ ! -e "$binary_path" ] &&
		[ ! -e "$unit_path" ] && [ ! -e "$unit_path.d" ] && [ ! -e "$data_directory" ]; then
		echo "customcode is not installed on this host; nothing was removed."
		return 0
	fi

	echo "This removes customcode from this host${sudo_prefix:+, the server with sudo}:"
	if [ "$remove_outpost" = yes ]; then
		echo "  - the Outpost of $(id -un), with its service and what customcode wrote into this home"
	fi
	echo "  - the systemd unit $unit_path with its drop-ins"
	echo "  - the binary $binary_path"
	echo "  - the system user $service_user and its data directory $data_directory: the database"
	echo "    with your account, the Rucksack, the Notebook and the backups"
	if [ "$assume_yes" = no ]; then
		has_terminal ||
			fail "there is no terminal to ask on, so nothing was removed; pass --yes to remove without the question"
		ask "Remove all of it? [y/N]"
		case "$answer" in
		y | Y | yes | Yes | YES) ;;
		*)
			echo "Nothing was removed."
			return 0
			;;
		esac
	fi

	if [ "$remove_outpost" = yes ]; then
		"$outpost_binary" uninstall ||
			fail "the Outpost was not removed completely, so the server was left as it is; fix the cause above and run this again"
	fi
	if systemctl cat "$unit_name" >/dev/null 2>&1; then
		as_root systemctl disable --quiet --now "$unit_name"
	fi
	as_root rm -f "$unit_path"
	as_root rm -rf "$unit_path.d"
	as_root systemctl daemon-reload
	as_root rm -f "$binary_path"
	if [ "$service_user_exists" = yes ]; then
		as_root userdel "$service_user"
	fi
	as_root rm -rf "$data_directory"

	echo "customcode is removed from this host."
	echo "An Outpost on another Machine, or of another user of this host, is removed there with:"
	echo "  ~/$outpost_binary_in_home uninstall"
	if command -v tailscale >/dev/null 2>&1; then
		echo "If 'tailscale serve' carried the server, switch that off the way it printed when it"
		echo "started; for a default setup:"
		echo "  ${sudo_prefix}tailscale serve --https=443 off"
	fi
}

main() {
	pinned_version=""
	action=install
	assume_yes=no
	while [ $# -gt 0 ]; do
		case "$1" in
		--version)
			[ $# -ge 2 ] || usage
			pinned_version=${2#v}
			shift 2
			;;
		--uninstall)
			action=uninstall
			shift
			;;
		--yes)
			assume_yes=yes
			shift
			;;
		*) usage ;;
		esac
	done
	case "$pinned_version" in
	*[!0-9A-Za-z.+-]*) fail "not a version: $pinned_version" ;;
	esac
	if [ "$action" = uninstall ]; then
		[ -z "$pinned_version" ] || usage
	elif [ "$assume_yes" = yes ]; then
		usage
	fi

	system=$(uname -s)
	machine=$(uname -m)
	[ "$system" = Linux ] ||
		fail "this script installs on Linux with systemd; the server does not run on $system"
	case "$machine" in
	x86_64 | amd64) arch=amd64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*) fail "unsupported processor $machine (supported: x86_64 and arm64)" ;;
	esac
	unit_environment=$(systemctl show --property=Environment --value "$unit_name" 2>/dev/null) ||
		fail "systemd does not run this host; the plain binary from $repository/releases runs without it"
	if is_root; then
		sudo_prefix=""
	else
		command -v sudo >/dev/null 2>&1 || fail "sudo is needed and was not found; run this script as root instead"
		sudo_prefix="sudo "
	fi
	if [ "$action" = uninstall ]; then
		uninstall
		return 0
	fi
	command -v curl >/dev/null 2>&1 || fail "curl is needed and was not found"
	command -v sha256sum >/dev/null 2>&1 || command -v shasum >/dev/null 2>&1 ||
		fail "sha256sum or shasum is needed to verify the download and neither was found"

	port=$(unit_setting CUSTOMCODE_PORT)
	port=${port:-$default_port}
	url_setting=$(unit_setting CUSTOMCODE_URL)
	printed_cli_flags=" --data-dir $data_directory"
	if [ "$port" != "$default_port" ]; then
		printed_cli_flags="$printed_cli_flags --port $port"
	fi
	if [ -n "$url_setting" ]; then
		printed_cli_flags="$printed_cli_flags --url $url_setting"
	fi
	upgrade=no
	if [ -e "$binary_path" ] && [ -e "$unit_path" ]; then
		upgrade=yes
	fi

	version=$pinned_version
	if [ -z "$version" ]; then
		version=$(latest_stable_version)
	fi
	asset=customcode-linux-$arch
	work=$(mktemp -d)
	trap 'rm -rf "$work"' EXIT
	download "$repository/releases/download/v$version/$asset" "$work/$asset"
	download "$repository/releases/download/v$version/SHA256SUMS" "$work/SHA256SUMS"
	expected=$(awk -v name="$asset" '$2 == name || $2 == "*" name { print $1 }' "$work/SHA256SUMS")
	[ -n "$expected" ] || fail "the SHA256SUMS of release $version does not list $asset; nothing was installed"
	actual=$(checksum_of "$work/$asset")
	[ "$expected" = "$actual" ] ||
		fail "checksum mismatch for $asset of release $version: SHA256SUMS says $expected, the download is $actual; nothing was installed"
	echo "customcode $version for linux-$arch: the download matches its SHA256SUMS entry."

	install_with_sudo
	wait_for_server
	echo "customcode $version runs as $unit_name and answers on 127.0.0.1:$port."

	if [ "$upgrade" = no ]; then
		offer_tailscale
		offer_host_enrollment
	fi
	print_setup_link
}

main "$@"
