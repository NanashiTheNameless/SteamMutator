#!/bin/bash

#
# Publishes two builds to a local repository and checks that an installation of
# the first one updates itself to the second one.
#
# Author: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."
work="$(mktemp -d)"
server=
trap '[ -z "$server" ] || kill "$server"; command rm -rf -- "$work"' EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }

export GIT_CONFIG_GLOBAL=/dev/null GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@localhost
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@localhost
export STEAMMUTATOR_REPO=test/fork

mkdir -p "$work"/{bin,src,www,root/etc/rauc}
# GitHub release backed by a directory
cat >"$work/bin/gh" <<'EOF'
#!/bin/bash
case "$1 $2" in
"release view") [ -e "$WWW/.release" ] && { [ "$#" -eq 3 ] || ls "$WWW"; } ;;
"release create") touch "$WWW/.release" ;;
"release download") cat "$WWW/latest" ;;
"release upload") cp "$5" "$WWW" ;;
"release delete-asset") rm -f "$WWW/$4" ;;
"release edit") ;;
"api --silent") echo "$7" >"$WWW/.tag" ;;
*) echo "unexpected: gh $*" >&2; exit 1 ;;
esac
EOF
chmod +x "$work/bin/gh"
export PATH="$work/bin:$PATH" WWW="$work/www"
git ls-files -z -co --exclude-standard | while IFS= read -r -d '' file; do
    if [ -e "$file" ]; then printf '%s\0' "$file"; fi
done | tar -c --null -T - | tar -x -C "$work/src"
git init -q --bare "$work/origin.git"
git -C "$work/src" init -q -b main
git -C "$work/src" remote add origin "$work/origin.git"

publish() {
    git -C "$work/src" add -A
    git -C "$work/src" commit -q --allow-empty -m "$1"
    git -C "$work/src" push -q origin main
    "$work/src/tools/package.sh" "$work/dist-$1" >/dev/null
    "$work/src/tools/publish.sh" "$work/dist-$1"
    [ "$(cat "$work/www/.tag")" = "sha=$(git -C "$work/src" rev-parse HEAD)" ] || fail "tag not moved"
}

publish one
python3 -u -m http.server -b 127.0.0.1 -d "$work/www" 0 >"$work/server.log" 2>&1 &
server=$!
for _ in {1..50}; do
    port="$(sed -n 's/.* port \([0-9]*\) .*/\1/p' "$work/server.log")"
    [ -z "$port" ] || break
    sleep 0.1
done
[ -n "$port" ] || fail "server did not start"
export STEAMMUTATOR_URL="http://127.0.0.1:$port"

root="$work/root"
mutator=("$root/usr/local/bin/steammutator" --root "$root")
bash "$work/www/install.sh" --root "$root"
grep -q 'REPO:-test/fork}' "$root/usr/local/lib/steammutator/install.sh" || fail "wrong repository"
output="$("${mutator[@]}" enable 90-grub.sh 2>&1)"
[ -z "$output" ] || fail "update although already up to date: $output"

printf '#!/bin/bash\n# New.\n' >"$work/src/config/examples/95-new.sh"
publish two
[ "$(ls "$work/www" | wc -l)" -eq 4 ] || fail "previous build not kept"

if "${mutator[@]}" --no-update enable 95-new.sh 2>/dev/null; then fail "--no-update ignored"; fi
# only works if the new version runs the command after updating
"${mutator[@]}" enable 95-new.sh || fail "did not update"
output="$("${mutator[@]}" disable 95-new.sh 2>&1)"
[ -z "$output" ] || fail "updated twice: $output"

publish three
[ "$(ls "$work/www" | wc -l)" -eq 4 ] || fail "old builds not removed"
"${mutator[@]}" enable 95-new.sh || fail "did not update again"
"${mutator[@]}" disable 95-new.sh

# broken downloads and being offline must not break anything
sed -i 's/^......../00000000/; s/-[0-9a-f]\{40\}/-'"$(printf '%040d' 0)"'/' "$work/www/latest"
cp "$work"/dist-two/steammutator-*.tar.gz "$work/www/steammutator-$(printf '%040d' 0).tar.gz"
output="$("${mutator[@]}" enable 95-new.sh 2>&1)" || fail "bad checksum prevents usage"
grep -q 'Checksum mismatch' <<<"$output" || fail "bad checksum accepted: $output"
STEAMMUTATOR_URL=http://127.0.0.1:1 "${mutator[@]}" disable 95-new.sh 2>/dev/null || fail "does not work offline"
echo "update: ok"
