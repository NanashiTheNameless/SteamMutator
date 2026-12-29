#!/bin/bash

#
# Description: Install the Go programming language.
# Category: Development
# Homepage: https://go.dev
# Architectures: x86_64 aarch64
# Requires: 00-pacman.sh
# Conflicts: none
# Network: yes
# Tested: SteamOS 3.8.14
# Author: Carl Kittelberger <icedream@icedream.pw>
# Modified by: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

# Install go package
run --write pacman -S --noconfirm --needed go
