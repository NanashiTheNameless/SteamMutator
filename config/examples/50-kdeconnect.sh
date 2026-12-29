#!/bin/bash

#
# Description: Keep KDE Connect installed as a system package, since there is
#   no Flatpak for it on Flathub.
# Category: Apps
# Homepage: https://kdeconnect.kde.org
# Architectures: x86_64 aarch64
# Requires: 00-pacman.sh
# Conflicts: none
# Network: yes
# Tested: SteamOS 3.8.14
# Notes:
#   - Recent SteamOS versions already include it, so you most likely do not
#     need this.
#   - Does nothing if KDE Connect is not installed at the moment.
# Author: Carl Kittelberger <icedream@icedream.pw>
# Modified by: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

# Check if user already installed KDE Connect as a system package
if run --slot=self pacman -Qq kdeconnect >/dev/null 2>/dev/null
then
    # Do the same on the new install
    echo "Reinstalling KDE Connect as it is currently installed…" >&2
    run --write pacman -S --noconfirm kdeconnect
else
    echo "KDE Connect is currently not installed, skipping." >&2
fi
