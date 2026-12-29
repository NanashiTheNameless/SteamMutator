#!/bin/bash

#
# Builds the archive that install.sh installs. Set STEAMMUTATOR_REPO to the GitHub
# repository it gets published in to make the result update itself from there.
#
# usage: tools/package.sh [output directory]
#
# Author: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

set -euo pipefail
umask 022

cd "$(dirname "${BASH_SOURCE[0]}")/.."
out="${1:-dist}"
mkdir -p "$out"
out="$(realpath "$out")"
version="$(tools/version.sh)"
commit="$(git rev-parse HEAD)"
repo="${STEAMMUTATOR_REPO:-}"
work="$(mktemp -d)"
trap 'command rm -rf -- "$work"' EXIT

# build in a copy to not litter the source directory
mkdir "$work/src" "$work/stage"
git ls-files -z -co --exclude-standard | while IFS= read -r -d '' file; do
    if [ -e "$file" ]; then printf '%s\0' "$file"; fi
done | tar -c --null -T - | tar -x -C "$work/src"
echo "$version" >"$work/src/VERSION"
(
    # chained since `set -e` has no effect left of ||
    cd "$work/src" &&
        ./autogen.sh &&
        ./configure --prefix=/usr/local --sysconfdir=/etc &&
        make &&
        make install DESTDIR="$work/stage"
) >"$work/build.log" 2>&1 || { cat "$work/build.log" >&2; exit 1; }

# directories are named like the output of `uname -m`, which the launcher uses
for arch in amd64:x86_64 arm64:aarch64; do
    CGO_ENABLED=0 GOOS=linux GOARCH="${arch%:*}" go build -trimpath \
        -ldflags "-s -w -X main.version=$version -X main.commit=$commit -X main.repo=$repo" \
        -o "$work/stage/usr/local/lib/steammutator/${arch#*:}/steammutator" ./cmd/steammutator
done
install -D -m 755 tools/launcher.sh "$work/stage/usr/local/bin/steammutator"

sed "s|STEAMMUTATOR_REPO:-[^}]*|STEAMMUTATOR_REPO:-${repo:-NanashiTheNameless/SteamMutator}|" \
    tools/install.sh >"$out/install.sh"
install -m 755 "$out/install.sh" "$work/stage/usr/local/lib/steammutator/install.sh"

# only list files, so that modes of existing system directories stay untouched
asset="steammutator-$commit.tar.gz"
(cd "$work/stage" && find . -type f -printf '%P\0' | sort -z) |
    tar -cz -f "$out/$asset" --owner=0 --group=0 -C "$work/stage" --null -T -
(cd "$out" && sha256sum "$asset" >latest)
echo "$out/$asset ($version)"
