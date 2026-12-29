#!/bin/bash

#
# Description: Keep the SSH server enabled, so that you can connect to this
#   device remotely.
# Category: System
# Architectures: x86_64 aarch64
# Requires: 00-pacman.sh
# Conflicts: none
# Network: yes
# Tested: SteamOS 3.8.14
# Notes:
#   - Does nothing if the SSH server is disabled at the moment. To enable it,
#     run: sudo systemctl enable --now sshd
#   - Also installs the openssh package in case Valve ever removes it.
# Author: Carl Kittelberger <icedream@icedream.pw>
# Modified by: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

if systemctl is-enabled sshd >/dev/null 2>/dev/null
then
    echo "Reenabling SSH as it is currently enabled…" >&2

    # Install openssh package (-S openssh) but only if not installed yet (--needed)
    run --write pacman -S --noconfirm --needed openssh

    # Enable the service
    run --write systemctl enable sshd.service
else
    echo "SSH currently disabled, leaving as-is." >&2
fi
