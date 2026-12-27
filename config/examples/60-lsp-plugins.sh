#!/bin/bash

#
# Description: Install LSP Plugins as system packages, since SteamOS updates
#   remove them.
# Category: Audio
# Homepage: https://lsp-plug.in
# Requires: 00-pacman.sh
# Conflicts: none
# Settings: LSP_PLUGINS_PACKAGES
# Network: yes
# Tested: SteamOS 3.8.14
# Notes:
#   - Keeps the plugin formats that you already have installed. If there are
#     none, it installs the LV2 version. To choose others, set them in
#     /etc/default/steammutator, for example:
#     LSP_PLUGINS_PACKAGES="lsp-plugins-vst3 lsp-plugins-clap"
# Author: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
# Credits: Vladimir Sadovnikov and contributors for LSP Plugins
#

lsp_packages=()
if [ -n "${LSP_PLUGINS_PACKAGES:-}" ]
then
    read -ra lsp_packages <<<"$LSP_PLUGINS_PACKAGES"
else
    mapfile -t lsp_packages < <(run --slot=self pacman -Qq | grep '^lsp-plugins' || true)
fi
if [ "${#lsp_packages[@]}" -eq 0 ]
then
    lsp_packages=(lsp-plugins-lv2)
fi

# The plugins depend on any LV2 host. If there is none, pacman would choose the
# first one by itself which is Ardour, so install a tiny one instead. Newer
# SteamOS versions do not need this as PipeWire counts as a host there.
if ! run pacman -T lv2-host >/dev/null
then
    run --write pacman -S --noconfirm --needed --asdeps jalv
fi

run --write pacman -S --noconfirm --needed "${lsp_packages[@]}"
