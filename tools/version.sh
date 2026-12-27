#!/bin/sh -e

#
# Prints the version: the build date (UTC) and the first 7 characters of the
# commit, for example 2026.01.31-0123abc.
#
# Author: Carl Kittelberger <icedream@icedream.pw>
# Modified by: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

if commit="$(git rev-parse HEAD 2>/dev/null)"; then
    printf '%s-%.7s' "$(date -u +%Y.%m.%d)" "$commit"
elif [ -s VERSION ]; then
    # source archives come without Git metadata
    tr -d '\n' <VERSION
else
    printf '%s-unknown' "$(date -u +%Y.%m.%d)"
fi
