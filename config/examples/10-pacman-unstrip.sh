#!/bin/bash

#
# Description: Restore the development files needed to compile software, for
#   example to install AUR packages.
# Category: Development
# Architectures: x86_64 aarch64
# Requires: 00-pacman.sh
# Conflicts: none
# Network: yes
# Tested: SteamOS 3.8.14
# Notes:
#   - Valve strips a lot of files from SteamOS to save space, including header
#     files and others that are critical for compiling software. This script
#     reinstalls all affected packages, which downloads about 1 GB.
#   - Does not restore documentation, manuals and translations, since there is
#     not enough space for them.
#   - Leaves out packages that are not available in the installed version
#     anymore, since newer ones could break the system.
#   - Keep an eye on the free space: the root file system only has 5 GB in
#     total, and SteamOS itself already uses most of it.
#   - If this fails, the update continues without the development files.
# Author: Carl Kittelberger <icedream@icedream.pw>
# Modified by: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

# The repositories can already have newer versions than this SteamOS version came
# with. Reinstalling only some packages in newer versions breaks dependencies, so
# only consider the ones that are available in exactly the installed version.
mapfile -t available < <(run env LC_ALL=C pacman -Sl --color never |
    awk '!seen[$2]++ && $4 == "[installed]" { print $2 }' | LC_ALL=C sort)

# Documentation and translations are not needed to compile anything, and there is
# not enough space on the root file system to restore them as well.
unneeded=(doc gtk-doc help info locale man)

# pacman -Qqk:
#   -Q => query
#   -q => only print package names and paths
#   -k => check each package for missing files
# awk '{print $1}':
#   extract only package name from each line
mapfile -t stripped < <(run pacman -Qqk --color never |
    grep -vE " /usr/share/($(IFS='|'; echo "${unneeded[*]}"))/" |
    awk '{print $1}' | LC_ALL=C sort -u)

mapfile -t packages < <(LC_ALL=C comm -12 \
    <(printf '%s\n' "${stripped[@]}") <(printf '%s\n' "${available[@]}"))
if [ "${#packages[@]}" -lt "${#stripped[@]}" ]
then
    echo "Leaving out packages that are only available in other versions:" >&2
    LC_ALL=C comm -23 <(printf '%s\n' "${stripped[@]}") <(printf '%s\n' "${available[@]}") >&2
fi

# We take these package names and feed them right back into `pacman -S --noconfirm`,
# forcing a reinstall of these packages. The first argument is an additional line
# for the pacman configuration that keeps it from extracting unneeded files.
if [ "${#packages[@]}" -gt 0 ] && ! run --write bash -c '
    pacman --config <(sed "/^\[options\]/a $1" /etc/pacman.conf) -S --noconfirm "${@:2}"
' -- "NoExtract = $(printf 'usr/share/%s/* ' "${unneeded[@]}")" "${packages[@]}"
then
    echo "WARNING: Could not restore the development files, continuing without them." >&2
fi
