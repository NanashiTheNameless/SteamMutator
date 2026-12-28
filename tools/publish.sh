#!/bin/bash

#
# Replaces the contents of the rolling release with the output of
# tools/package.sh. Meant for CI, needs GH_TOKEN and GH_REPO.
#
# usage: tools/publish.sh DIRECTORY
#
# Author: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

set -euo pipefail

tag=Nightly-Rolling
dist="$(realpath "$1")"
cd "$(dirname "${BASH_SOURCE[0]}")/.."

# never go back to an older version, for example if an old run is repeated
branch="$(git rev-parse --abbrev-ref HEAD)"
commit="$(git rev-parse HEAD)"
if [ "$(git ls-remote origin "refs/heads/$branch" | cut -f1)" != "$commit" ]; then
    echo "$branch has newer commits, not publishing." >&2
    exit 0
fi

archive="steammutator-$commit.tar.gz"
notes="Automatic build of the latest code, currently $commit.

This is Steam Mutator, the Unofficial NamelessNanashi Fork of [icedream/steamos-permanent-mods](https://github.com/icedream/steamos-permanent-mods). The original developer does not support it. See [NanashiTheNameless/SteamMutator](https://github.com/NanashiTheNameless/SteamMutator#install) for how to install it."

if ! gh release view "$tag" >/dev/null 2>&1; then
    gh release create "$tag" --target "$branch" --title "$tag" --notes "$notes"
fi
previous="$(gh release download "$tag" -p latest -O - 2>/dev/null | sed 's/.* [ *]//' || true)"

# the manifest goes last, everything it refers to has to exist by then
gh release upload "$tag" --clobber "$dist/$archive"
gh release upload "$tag" --clobber "$dist/install.sh"
gh release upload "$tag" --clobber "$dist/latest"

# keep the previous archive for downloads that are currently running
gh release view "$tag" --json assets --jq '.assets[].name' | while IFS= read -r name; do
    case "$name" in
    "$archive"|"$previous"|install.sh|latest) ;;
    *) gh release delete-asset "$tag" "$name" --yes </dev/null ;;
    esac
done

gh api --silent -X PATCH "repos/{owner}/{repo}/git/refs/tags/$tag" -f "sha=$commit" -F force=true
# GitHub shows the target as the branch to count newer commits on
gh release edit "$tag" --target "$branch" --notes "$notes" >/dev/null
