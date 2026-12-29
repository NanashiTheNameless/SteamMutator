#!/bin/bash

#
# Description: Set up pacman so that it can install packages on the updated
#   system.
# Category: System
# Architectures: x86_64 aarch64
# Requires: none
# Conflicts: none
# Network: yes
# Tested: SteamOS 3.8.14
# Notes:
#   - You most likely want this, since every script that installs packages
#     needs it.
#   - It also corrects the names of package repositories and reinstalls
#     fakeroot, which makepkg needs.
# Author: Carl Kittelberger <icedream@icedream.pw>
# Modified by: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

# Preinitialize some files from factory for pacman commands to work
# The running system already did this when it started, and it is only safe to do
# at that point.
if [ "$IN_PLACE" -eq 0 ]
then
    run systemd-tmpfiles --create --boot -E \
        /usr/lib/tmpfiles.d/var.conf \
        /usr/lib/tmpfiles.d/steamos.conf
fi

# Initialize pacman keyring
run --write pacman-key --init
# TODO - transfer existing pacman keyring from self to other
keyrings=()
for name in archlinux holo
do
    # there is no holo keyring on ARM
    if run test -e "/usr/share/pacman/keyrings/$name.gpg"
    then
        keyrings+=("$name")
    fi
done
run --write pacman-key --populate "${keyrings[@]}"

# Fix up pacman repo configurations
steamdeck_packages_base_url="https://steamdeck-packages.steamos.cloud/archlinux-mirror"
patch_repo() {
    local name
    name="$1"
    if ! run grep -qE '^\['"$name"'.*\]' /etc/pacman.conf; then
        #echo "Skipping fixup of unused repository $name" >&2
        return
    fi
    echo "Checking correct repository name for $name..." >&2
    local version
    version="${2:-auto}"
    if [ "$version" = "auto" ]; then
        version="rel"
        VERSION_ID=
        eval "$(run cat /etc/os-release | grep '^VERSION_ID=')"
        if [ "$VERSION_ID" != "" ]; then
            for v in "${VERSION_ID}" "${VERSION_ID%.*}"; do
                if curl --fail -sLIo /dev/null "$steamdeck_packages_base_url/$name-$v/os/$(uname -m)/$name-$v.db"; then
                    version="$v"
                    break
                fi
            done
        fi
    fi
    echo "Fixing up repository $name to $name-$version" >&2
    run sed -i 's/^\['"$name"'.*\]/['"$name"'-'"$version"']/' /etc/pacman.conf
}
# On ARM, repositories come from another server and have no version in their name
if [ "$(uname -m)" = x86_64 ]
then
    for name in core community extra holo jupiter kde-unstable multilib testing; do
        for suffix in "" -debug -staging -testing -testing-debug -testing-staging -testing-debug-staging; do
            patch_repo "$name$suffix"
        done
    done
fi

# Reinstall fakeroot for makepkg to work
run --write pacman -Sy --noconfirm fakeroot
