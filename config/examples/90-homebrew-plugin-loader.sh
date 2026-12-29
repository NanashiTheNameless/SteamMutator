#!/bin/bash

#
# Description: Install the stable version of Decky Loader with its official
#   install script from GitHub.
# Category: Apps
# Homepage: https://decky.xyz
# Architectures: x86_64 aarch64
# Requires: none
# Conflicts: none
# Network: yes
# Tested: SteamOS 3.8.14
# Notes:
#   - Decky Loader usually survives SteamOS updates by itself, but sometimes
#     it disappears. This installs it again on every update, which also brings
#     it up to date.
#   - Restarts Decky Loader on the running system during the update.
#   - If the installation fails, the update continues without it.
# Author: Carl Kittelberger <icedream@icedream.pw>
# Modified by: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
# Credits: Steam Deck Homebrew for Decky Loader
#

set -o pipefail

service=/etc/systemd/system/plugin_loader.service

# Decky Loader lives in the home directory, which both system copies share but
# which is not available inside of the updated one. So this runs the installer on
# the current system and then only transfers the service.
if [ "$DRY_RUN" -ne 0 ]
then
    echo "* Would install Decky Loader, skipping due to --dry-run" >&2
elif curl -fsSL https://github.com/SteamDeckHomebrew/decky-installer/releases/latest/download/install_release.sh |
    SUDO_USER="$(id -un 1000)" bash && [ -e "$service" ]
then
    copy "$service"
    run --write systemctl enable plugin_loader.service
else
    echo "WARNING: Could not install Decky Loader, continuing without it." >&2
fi
