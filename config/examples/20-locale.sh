#!/bin/bash

#
# Description: Copy your locale settings to the updated system. This is useful
#   in Desktop mode, since quite a few apps depend on them for the time
#   format, currencies, and even the language of websites.
# Category: System
# Architectures: x86_64 aarch64
# Requires: 00-pacman.sh
# Conflicts: none
# Network: yes
# Tested: SteamOS 3.8.14
# Notes:
#   - To set up the system locale, first uncomment the one you want in
#     /etc/locale.gen. Then reinstall glibc to restore the locale-gen command,
#     or run locale-gen if you have already done so. Finally, set the
#     variables with: localectl set-locale LANG=<yourlocale>
# Author: Carl Kittelberger <icedream@icedream.pw>
# Modified by: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

# Copy locale.gen from current install
run --write tee /etc/locale.gen </etc/locale.gen >/dev/null

# Or modify SteamOS' preinstalled locale.gen with this
#run --write sed -i 's,#\(de_DE.UTF-8\),\1,' /etc/locale.gen

# Reinstall glibc if locale-gen is stripped out
# NOTE - pacman automatically runs locale-gen for us
(run test -f /usr/bin/locale-gen && run --write locale-gen) ||\
    run --write pacman -S --noconfirm glibc

# Copy over locale configuration from current install
run --write localectl set-locale $(cat /etc/locale.conf)

# Or fixate locales independently from current configuration like this:
#run --write localectl set-locale LANG=de_DE.UTF-8 LC_MESSAGES=en_US.UTF-8
