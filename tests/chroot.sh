#!/bin/bash

#
# Checks that the run command stops everything that is left running in the chroot
# and nothing else. Uses a disposable container since this needs a real chroot.
#
# Author: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

set -euo pipefail

if [ "${1:-}" != --inside ]; then
    cd "$(dirname "${BASH_SOURCE[0]}")/.."
    exec docker run --rm --privileged --network none -v "$PWD:/src:ro" ubuntu:24.04 \
        bash /src/tests/chroot.sh --inside
fi

fail() { echo "FAIL: $*" >&2; cat /tmp/output >&2; ps ax >&2 || true; exit 1; }
stub() { printf '#!/bin/bash\n%s\n' "$2" >"/usr/local/bin/$1"; chmod +x "/usr/local/bin/$1"; }
alive() { [ -s "/new/tmp/$1" ] || fail "$1 never started"; [ -d "/proc/$(cat "/new/tmp/$1")" ] && [ "$(cut -d' ' -f3 "/proc/$(cat "/new/tmp/$1")/stat")" != Z ]; }

mkdir -p /new/{proc,tmp,dev,etc,var} /mods /usr/lib/rauc
cp -a /usr /bin /lib /lib64 /new
mount --bind /proc /new/proc
mount --bind /dev /new/dev
stub steamos-bootconf 'echo A'
stub realpath 'echo "$1"'
# shellcheck disable=SC2016
stub findmnt '[[ "$*" == */B/rootfs ]] && echo /new'
sed -e 's|@sysconfsubdir@|/mods|g' -e 's|@[a-z]*@|/none|g' -e 's|@PACKAGE@|none|g' \
    /src/scripts/post-install.sh.in >/hook.sh
# only the user scripts matter here
sed -i '/^# Configure our post-install hook in rauc/,$d' /hook.sh

# must survive: processes outside, and older ones inside
sleep 301 & echo $! >/new/tmp/outside
chroot /new env -i /usr/bin/setsid -f /bin/bash -c 'echo $$ >/tmp/older; exec sleep 302'
sleep 1.1

cat >/new/tmp/daemon.sh <<'EOF'
trap "" TERM
echo $$ >/tmp/untagged
while :; do sleep 1; done
EOF
cat >/mods/10-test.sh <<'EOF'
run bash -c 'sleep 303 & echo $! >/tmp/tagged'
# like something started through sudo that became a daemon
run bash -c 'env -i /usr/bin/setsid -f /bin/bash /tmp/daemon.sh; until [ -s /tmp/untagged ]; do sleep 0.1; done'
# neither side of a pipe may stop the other one
run bash -c 'echo piped' | run bash -c 'sleep 1.5; env -i /bin/bash -c "sleep 1; cat"' >/tmp/piped
if run bash -c 'exit 7'; then exit 1; else [ $? -eq 7 ]; fi
EOF
export SKIP_OFFLOAD=1 SKIP_RESOLVCONF=1
bash /hook.sh -s >/tmp/output 2>&1 || fail "hook failed"

if alive tagged; then fail "background process still running"; fi
if alive untagged; then fail "background process without ID still running"; fi
alive outside || fail "stopped a process outside of the chroot"
alive older || fail "stopped an older process"
[ "$(cat /tmp/piped)" = piped ] || fail "pipe broken"
umount /new/dev || fail "chroot still busy"
echo "chroot: ok"
