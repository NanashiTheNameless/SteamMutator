#!/bin/bash

#
# Runs the RAUC hook with all SteamOS commands replaced by stubs. Commands for
# the updated system are only logged, apart from the ones handled below.
#
# Author: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

# shellcheck disable=SC2016 # stubs expand their variables when they run

set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
work="$(mktemp -d)"
trap 'command rm -rf -- "$work"' EXIT
fail() { echo "FAIL: $*" >&2; cat "$work/log" "$work/output" >&2; exit 1; }

export WORK="$work" SKIP_RESOLVCONF=1
mkdir -p "$work"/{bin,lib,share,etc/mods,etc/default,etc/rauc}
hook="$work/lib/post-install.sh"
sed -e "s|@libsubdir@|$work/lib|g" -e "s|@datasubdir@|$work/share|g" \
    -e "s|@sysconfsubdir@|$work/etc/mods|g" -e "s|@sysconfdir@|$work/etc|g" \
    -e "s|@bindir@|$work/bin|g" -e "s|@PACKAGE@|mods|g" scripts/post-install.sh.in >"$hook"

stub() { printf '#!/bin/bash\n%s\n' "$2" >"$work/bin/$1"; }
stub steamos-bootconf 'echo A'
stub realpath 'echo "$1"'
stub findmnt 'exit 1'
stub killall 'exit 1'
stub btrfs 'echo ro=false'
stub mount ':'
stub umount ':'
# arguments: --partset SLOT -- env ID=... bash -c PREFIX -- COMMAND...
stub steamos-chroot '
echo "$2 ${*:10}" >>"$WORK/log"
case "${10}" in
sed) if [ "${*: -1}" = /etc/rauc/system.conf ]; then sed "${@:11:$#-11}" "$WORK/other.conf"; fi ;;
tar) tar -t >>"$WORK/copied" ;;
esac'
stub original-hook 'echo original-hook >>"$WORK/log"'
chmod +x "$hook" "$work"/bin/*
export PATH="$work/bin:$PATH"

printf '[handlers]\n#post-install=%s\npost-install=%s\n' "$work/bin/original-hook" "$hook" >"$work/etc/rauc/system.conf"
printf '[handlers]\npost-install=/stock.sh\n' >"$work/other.conf"
echo 'SOME_VALUE=1' >"$work/etc/default/mods"
echo data >"$work/file"
cat >"$work/etc/mods/10-test.sh" <<'EOF'
run --write change-something
run touch "/value-$SOME_VALUE"
copy "$WORK/file"
set_readonly disable
EOF

run_hook() { : >"$work/log"; : >"$work/copied"; "$hook" "$@" >"$work/output" 2>&1 || fail "hook failed"; }

run_hook --dry-run
[ ! -s "$work/log" ] || fail "dry run executed commands"
grep -q 'Would run on slot B.*change-something' "$work/output" || fail "dry run does not list commands"

run_hook
grep -qx original-hook "$work/log" || fail "previous hook not called"
grep -qx 'B touch /value-1' "$work/log" || fail "command not run on updated slot"
grep -q '^B sh -c mount -o remount,rw / && btrfs property set / ro false' "$work/log" || fail "set_readonly"
for path in file lib/post-install.sh etc/mods/10-test.sh etc/default/mods; do
    grep -qx ".$work/$path" "$work/copied" || fail "$path not copied"
done

run_hook
expected="$(printf '[handlers]\n#post-install=/stock.sh\npost-install=%s' "$hook")"
[ "$(cat "$work/other.conf")" = "$expected" ] || { cat "$work/other.conf" >&2; fail "hook entry not idempotent"; }

echo 'copy /does/not/exist' >"$work/etc/mods/10-test.sh"
if "$hook" >"$work/output" 2>&1; then fail "copying a missing file succeeded"; fi
echo "hook: ok"
