#!/bin/bash

#
# Fails if the description of a pull request is empty or still the unchanged
# template. Reads the description from the environment variable PR_BODY.
#
# Author: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

set -euo pipefail

# without comments, carriage returns and surrounding space
body="$(tr -d '\r' <<<"${PR_BODY:-}" | perl -0pe 's/<!--.*?-->//gs')"
failed=0
problem() { echo "::error::$*"; failed=1; }

section() {
    awk -v title="## $1" '$0 == title { found = 1; next } /^## / { found = 0 } found' <<<"$body" |
        tr -d '[:space:]'
}

for title in "What does this change?" "How was it tested?"; do
    if [ -z "$(section "$title")" ]; then
        problem "Fill in the section \"$title\" of the pull request template."
    fi
done
for item in "I read [CONTRIBUTING.md]" "I am allowed to share this code"; do
    if ! grep -qiF -- "- [x] $item" <<<"$body"; then
        problem "Confirm \"$item\" in the checklist of the pull request template."
    fi
done
exit "$failed"
