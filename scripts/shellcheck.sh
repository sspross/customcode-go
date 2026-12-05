#!/bin/sh
set -eu

image=${SHELLCHECK_IMAGE:-koalaman/shellcheck:v0.11.0@sha256:61862eba1fcf09a484ebcc6feea46f1782532571a34ed51fedf90dd25f925a8d}

if command -v shellcheck >/dev/null 2>&1; then
	exec shellcheck "$@"
fi
if command -v docker >/dev/null 2>&1; then
	exec docker run --rm --volume "$PWD:/mnt:ro" --workdir /mnt "$image" "$@"
fi
echo "shellcheck is not installed and docker is not there to run it from $image" >&2
exit 1
