#!/bin/bash

#
# Description: Build and install the guitar effects processor rakarrack-plus,
#   including its LV2 plugins.
# Category: Audio
# Homepage: https://github.com/Stazed/rakarrack-plus
# Requires: 00-pacman.sh 10-pacman-unstrip.sh
# Conflicts: none
# Network: yes
# Tested: SteamOS 3.8.14
# Notes:
#   - There is no package for it in the SteamOS repositories, so this compiles
#     it on the updated system. Updates take a few minutes longer because of
#     that.
#   - Everything that is only needed to compile it is removed afterwards.
#   - If it cannot be installed, the update continues without it.
# Author: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
# Credits: Stazed and contributors for rakarrack-plus, and the authors of the
#   original Rakarrack
#

# The checksum belongs to the source code of exactly this version
rakarrack_version=1.4.1
rakarrack_sha256=10ce3c4b86edcc36ca616580526f8dd12335c76671127ffda39caf364ca1e301

# Everything that rakarrack-plus needs to run
rakarrack_packages=(alsa-utils fltk hicolor-icon-theme liblo libsndfile libxft libxpm ntk zita-resampler)
# do not replace another JACK implementation
if ! run pacman -T jack >/dev/null
then
    rakarrack_packages+=(pipewire-jack)
fi

# Remember which packages are installed to find out later which ones were only
# needed for compiling
packages_before="$(run pacman -Qq | LC_ALL=C sort)"
installed=0

# Install what it needs to run, then the build tools, then compile it
if run --write pacman -S --noconfirm --needed "${rakarrack_packages[@]}" &&
    packages_before="$(run pacman -Qq | LC_ALL=C sort)" &&
    run --write pacman -S --noconfirm --needed --asdeps cmake gcc lv2 make pkgconf &&
    run --write bash -s -- "$rakarrack_version" "$rakarrack_sha256" <<'EOF'
set -e
# /tmp is limited to 128 MB in here
work="$(mktemp -d -p /var/tmp)"
trap 'rm -rf -- "$work"' EXIT
cd "$work"
# get the source code and make sure that it is the expected one
curl -fsSL --retry 3 -o source.tar.gz "https://github.com/Stazed/rakarrack-plus/archive/refs/tags/$1.tar.gz"
echo "$2  source.tar.gz" | sha256sum -c
tar -xzf source.tar.gz
# SteamOS strips the development files of JACK. They can not be restored if only a
# newer version of the package is available, so use them from there just to compile
# without installing it. pacman verifies the signature of the download.
if ! pkg-config --exists jack
then
    chmod 755 "$work" # pacman downloads as another user
    mkdir packages jack
    pacman -Swdd --noconfirm --cachedir "$work/packages" pipewire-jack
    tar -xf packages/pipewire-jack-*.pkg.tar.zst -C jack usr/include usr/lib/pkgconfig
    sed -i "s|^includedir=.*|includedir=$work/jack/usr/include|" jack/usr/lib/pkgconfig/jack.pc
    export PKG_CONFIG_PATH="$work/jack/usr/lib/pkgconfig"
fi

# compile and install it
cmake -S "rakarrack-plus-$1" -B build -Wno-dev \
    -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX=/usr -DENABLE_PFFFT=ON
cmake --build build -j"$(nproc)"
cmake --install build
EOF
then
    installed=1
fi
if [ "$installed" -eq 0 ]
then
    echo "WARNING: Could not install rakarrack-plus, continuing without it." >&2
fi

# Remove everything that got installed just for compiling
mapfile -t build_packages < <(
    LC_ALL=C comm -13 <(echo "$packages_before") <(run pacman -Qq | LC_ALL=C sort)
)
if [ "${#build_packages[@]}" -gt 0 ]
then
    run --write pacman -R --noconfirm "${build_packages[@]}"
fi
