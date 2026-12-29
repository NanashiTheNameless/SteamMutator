#!/bin/bash

#
# Description: Copy your GRUB settings to the updated system and run
#   update-grub again.
# Category: System
# Architectures: x86_64
# Requires: none
# Conflicts: none
# Settings: GRUB_NO_COPY_CONFIG
# Network: no
# Tested: SteamOS 3.8.14
# Notes:
#   - Only copies /etc/default/grub. This replaces any changes that Valve made
#     to that file in the update.
# Author: Carl Kittelberger <icedream@icedream.pw>
# Modified by: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

: "${GRUB_NO_COPY_CONFIG:=0}"

if [ "${GRUB_NO_COPY_CONFIG}" -eq 0 ]
then
    echo "Copying GRUB config values from current install…" >&2
    run --write tee /etc/default/grub >/dev/null </etc/default/grub
else
    echo "Skipping copying GRUB config values from current install." >&2
fi

run --write update-grub
