#!/bin/bash

#
# Gets installed as steammutator and starts the build for this processor. Linux
# has no executables for more than one architecture, so there is one for each.
#
# Author: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

set -euo pipefail

arch="$(uname -m)"
self="$(realpath -- "${BASH_SOURCE[0]}")"
program="${self%/*}/../lib/steammutator/$arch/steammutator"
if [ ! -x "$program" ]; then
    echo "steammutator: there is no build for $arch at $program" >&2
    exit 1
fi
exec "$program" "$@"
