#!/bin/bash

#
# Installs an archive into a scratch directory, uses and removes it.
#
# usage: tests/install.sh ARCHIVE
#
# Author: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

set -euo pipefail

archive="$(realpath "$1")"
cd "$(dirname "${BASH_SOURCE[0]}")/.."
root="$(mktemp -d)"
trap 'command rm -rf -- "$root"' EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }

mkdir -p "$root/etc/rauc"
chmod 700 "$root/etc"
printf '[handlers]\npost-install=/usr/lib/rauc/post-install.sh\n' >"$root/etc/rauc/system.conf"
cp "$root/etc/rauc/system.conf" "$root/original.conf"
mutator=("$root/usr/local/bin/steammutator" --root "$root")

for _ in 1 2; do # the second run is an update
    tools/install.sh --archive "$archive" --root "$root" --enable-hook
done
[ "$(stat -c %a "$root/etc")" = 700 ] || fail "mode of existing directory changed"
grep -qx 'post-install=/usr/local/lib/steammutator/post-install.sh' "$root/etc/rauc/system.conf" ||
    fail "hook not enabled"
[ -x "$root/usr/local/lib/steammutator/post-install.sh" ] || fail "hook not executable"
if grep -n '@[A-Za-z]*@' "$root/usr/local/lib/steammutator/post-install.sh"; then
    fail "unreplaced placeholders in hook"
fi

version="$("${mutator[@]}" --version 2>&1)"
[[ "$version" =~ ^[0-9]{4}\.[0-9]{2}\.[0-9]{2}-[0-9a-f]{7}$ ]] || fail "unexpected version $version"

"${mutator[@]}" enable 00-pacman.sh 90-ssh.sh
grep -q '^\[x\] 90-ssh.sh' <<<"$("${mutator[@]}" list)" || fail "script not enabled"

tools/install.sh --root "$root" --uninstall
cmp "$root/original.conf" "$root/etc/rauc/system.conf" || fail "hook not restored"
[ ! -e "$root/usr/local/bin/steammutator" ] || fail "binary left behind"
[ -L "$root/etc/steammutator/00-pacman.sh" ] || fail "user configuration removed"
echo "install: ok"
