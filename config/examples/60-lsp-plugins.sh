#!/bin/bash

#
# Description: Install LSP Plugins as system packages, since SteamOS updates
#   remove them.
# Category: Audio
# Homepage: https://lsp-plug.in
# Architectures: x86_64 aarch64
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
#   - There are no packages for ARM, so it installs the official download from
#     GitHub there. That does not look at what is already installed, set the
#     formats like above if you want others than LV2.
#   - If that download cannot be installed, the update continues without it.
# Author: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
# Credits: Vladimir Sadovnikov and contributors for LSP Plugins
#

# The checksum belongs to the ARM download of exactly this version
lsp_version=1.2.38
lsp_sha256=97800ade9fa893e831eee2a50d8c34aac447d8649c3432fe12108297b77f0173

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

if [ "$(uname -m)" = aarch64 ]
then
    if ! run --write bash -s -- "$lsp_version" "$lsp_sha256" "${lsp_packages[@]}" <<'EOF'
set -e
name="lsp-plugins-$1-Linux-aarch64"
sha256="$2"
url="https://github.com/lsp-plugins/lsp-plugins/releases/download/$1/$name.7z"
shift 2
# /tmp is limited to 128 MB in here
work="$(mktemp -d -p /var/tmp)"
trap 'rm -rf -- "$work"' EXIT
cd "$work"
# get the plugins and make sure that they are the expected ones
curl -fsSL --retry 3 -o plugins.7z "$url"
echo "$sha256  plugins.7z" | sha256sum -c
bsdtar --no-same-owner -xf plugins.7z
cd "$name"

# Replaces the directory $2 with a copy of $1
replace() {
    rm -rf -- "$2"
    mkdir -p "$2"
    cp -r --no-preserve=ownership "$1/." "$2"
}
# the formats have the same names as the packages for x86_64
for package in "$@"
do
    echo "Installing $package"
    case "$package" in
    lsp-plugins-clap) replace CLAP /usr/lib/clap/lsp-plugins ;;
    lsp-plugins-ladspa) install -D -m 755 -t /usr/lib/ladspa LADSPA/*.so ;;
    lsp-plugins-lv2) replace LV2/lsp-plugins.lv2 /usr/lib/lv2/lsp-plugins.lv2 ;;
    lsp-plugins-vst) replace VST2/lsp-plugins.vst /usr/lib/vst/lsp-plugins.vst ;;
    lsp-plugins-vst3) replace VST3/lsp-plugins.vst3 /usr/lib/vst3/lsp-plugins.vst3 ;;
    *) echo "WARNING: $package is not available on ARM." >&2 ;;
    esac
done
EOF
    then
        echo "WARNING: Could not install LSP Plugins, continuing without them." >&2
    fi
    return
fi

# The plugins depend on any LV2 host. If there is none, pacman would choose the
# first one by itself which is Ardour, so install a tiny one instead. Newer
# SteamOS versions do not need this as PipeWire counts as a host there.
if ! run pacman -T lv2-host >/dev/null
then
    run --write pacman -S --noconfirm --needed --asdeps jalv
fi

run --write pacman -S --noconfirm --needed "${lsp_packages[@]}"
