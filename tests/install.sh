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

# the machine type in the ELF header of each build
for arch in x86_64:3e aarch64:b7; do
    machine="$(od -An -tx1 -j18 -N1 "$root/usr/local/lib/steammutator/${arch%:*}/steammutator" | tr -d ' ')"
    [ "$machine" = "${arch#*:}" ] || fail "wrong build for ${arch%:*}"
done
ln -s "$root/usr/local/bin/steammutator" "$root/link"
"$root/link" --version >/dev/null 2>&1 || fail "does not start through a link"

mkdir -p "$root/etc/steammutator"
printf '# Architectures: x86_64 aarch64\n' >"$root/etc/steammutator/70-mine.sh.disabled"
"${mutator[@]}" enable 70-mine.sh
grep -q '^\[x\] 70-mine.sh' <<<"$("${mutator[@]}" list)" || fail "script not enabled"
"${mutator[@]}" enable 00-pacman.sh 90-ssh.sh
grep -q '^\[x\] 90-ssh.sh' <<<"$("${mutator[@]}" list)" || fail "shipped script not enabled"
if [ "$(uname -m)" != x86_64 ] && "${mutator[@]}" enable 90-grub.sh 2>/dev/null; then
    fail "enabled a script for another architecture"
fi

tools/install.sh --root "$root" --uninstall
cmp "$root/original.conf" "$root/etc/rauc/system.conf" || fail "hook not restored"
[ ! -e "$root/usr/local/bin/steammutator" ] || fail "binary left behind"
[ ! -e "$root/usr/local/lib/steammutator" ] || fail "builds left behind"
[ -e "$root/etc/steammutator/70-mine.sh" ] || fail "user configuration removed"
echo "install: ok"
