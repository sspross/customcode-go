#!/bin/sh
set -eu

usage() {
	echo "usage: install.sh --token <token> --url <customcode-url>" >&2
	exit 2
}

token=""
url=""
while [ $# -gt 0 ]; do
	case "$1" in
	--token)
		[ $# -ge 2 ] || usage
		token=$2
		shift 2
		;;
	--url)
		[ $# -ge 2 ] || usage
		url=${2%/}
		shift 2
		;;
	*) usage ;;
	esac
done
[ -n "$token" ] && [ -n "$url" ] || usage

system=$(uname -s)
machine=$(uname -m)
case "$system" in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) os="" ;;
esac
case "$machine" in
x86_64 | amd64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*) arch="" ;;
esac
if [ -z "$os" ] || [ -z "$arch" ]; then
	echo "customcode: unsupported system $system $machine (supported: Linux and macOS on x86_64 or arm64)" >&2
	exit 1
fi

directory=$HOME/.customcode/outpost
binary=$directory/outpost
download=$binary.download

mkdir -p "$directory"
trap 'rm -f "$download"' EXIT
curl -fsS --proto =http,https -o "$download" "$url/outpost/bin/$os-$arch"
chmod 755 "$download"
mv -f "$download" "$binary"
trap - EXIT

exec "$binary" install --token "$token" --url "$url"
