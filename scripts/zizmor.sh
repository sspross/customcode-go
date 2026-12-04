#!/bin/sh
set -eu

version=1.33.1
cache_dir=${ZIZMOR_CACHE_DIR:-${XDG_CACHE_HOME:-$HOME/.cache}/customcode-go/zizmor-$version}

release_file() {
	case "$(uname -s)-$(uname -m)" in
	Linux-x86_64) echo "zizmor-x86_64-unknown-linux-gnu.tar.gz 3e6a301c7a820a2501915f5a9de8c0486da82bdec7965f068477538a98743d43" ;;
	Linux-aarch64 | Linux-arm64) echo "zizmor-aarch64-unknown-linux-gnu.tar.gz aa487c792a7cbbe86e4f8dccd3b66de33b3b51813c090aaa0842d7ea08a3fc35" ;;
	Darwin-x86_64) echo "zizmor-x86_64-apple-darwin.tar.gz 8b609d38243c6dd6ddd29bf93d02d886eb507383fe4735b1cde73e66e4de4f29" ;;
	Darwin-arm64) echo "zizmor-aarch64-apple-darwin.tar.gz 68516d45723aac36e9c87c47d56e8418009fcb919c6ceb44514d85b9d0c1c011" ;;
	*)
		echo "zizmor $version has no release file for $(uname -s) on $(uname -m)" >&2
		return 1
		;;
	esac
}

sha256_of() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | cut -d ' ' -f 1
	else
		shasum -a 256 "$1" | cut -d ' ' -f 1
	fi
}

install_into_cache() {
	file_and_sum=$(release_file)
	file=${file_and_sum% *}
	want_sum=${file_and_sum#* }
	mkdir -p "$cache_dir"
	download_dir=$(mktemp -d "$cache_dir/download.XXXXXX")
	curl --fail --silent --show-error --location --output "$download_dir/$file" \
		"https://github.com/zizmorcore/zizmor/releases/download/v$version/$file"
	got_sum=$(sha256_of "$download_dir/$file")
	if [ "$got_sum" != "$want_sum" ]; then
		rm -rf "$download_dir"
		echo "$file has the SHA-256 $got_sum, want $want_sum" >&2
		return 1
	fi
	tar -xzf "$download_dir/$file" -C "$download_dir"
	mv "$download_dir/zizmor" "$cache_dir/zizmor"
	rm -rf "$download_dir"
}

is_pinned_version() {
	[ "$("$1" --version 2>/dev/null)" = "zizmor $version" ]
}

zizmor=$cache_dir/zizmor
if command -v zizmor >/dev/null 2>&1 && is_pinned_version zizmor; then
	zizmor=zizmor
elif ! is_pinned_version "$zizmor"; then
	install_into_cache
fi

if [ -z "${GH_TOKEN:-}" ]; then
	GH_TOKEN=${GITHUB_TOKEN:-}
fi
if [ -z "$GH_TOKEN" ] && command -v gh >/dev/null 2>&1; then
	GH_TOKEN=$(gh auth token 2>/dev/null || true)
fi
if [ -z "$GH_TOKEN" ]; then
	echo "the workflow audit compares each pinned action with its tag on GitHub and needs a token: set GH_TOKEN or log in with gh" >&2
	exit 1
fi
export GH_TOKEN

exec "$zizmor" "$@"
