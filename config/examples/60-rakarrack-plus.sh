#!/bin/bash

#
# Description: Build and install the guitar effects processor rakarrack-plus,
#   including its LV2 plugins.
# Category: Audio
# Homepage: https://github.com/Stazed/rakarrack-plus
# Architectures: x86_64 aarch64
# Requires: 00-pacman.sh 10-pacman-unstrip.sh
# Conflicts: none
# Network: yes
# Tested: SteamOS 3.8.14
# Notes:
#   - There is no package for it in the SteamOS repositories, so this compiles
#     it on the updated system. Updates take a few minutes longer because of
#     that.
#   - Everything that is only needed to compile it is removed afterwards.
#   - Some of the libraries it uses have no packages for ARM. There it also
#     compiles FLTK, and leaves out NSM sessions and the LV2 plugin that has all
#     effects in one. Every effect is still available as a separate LV2 plugin.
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
cmake_options=()
fltk_version=
fltk_sha256=
if [ "$(uname -m)" = aarch64 ]
then
    # There are no packages for fltk, liblo, ntk and zita-resampler. FLTK becomes a
    # part of the program, and everything else is optional.
    rakarrack_packages=(alsa-utils hicolor-icon-theme libsamplerate libsndfile libxcursor libxft libxinerama libxpm)
    cmake_options=(-DBUILD_RPLUS_LV2=OFF -DENABLE_NSM=OFF -DENABLE_ZITA=OFF)
    fltk_version=1.4.5
    fltk_sha256=eede1fb2b8e9c2e581e77082e15252145855c79aad30070ee3b24aabe2f926f1
fi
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
    run --write bash -s -- "$rakarrack_version" "$rakarrack_sha256" \
        "$fltk_version" "$fltk_sha256" "${cmake_options[@]}" <<'EOF'
set -e
cmake_options=("${@:5}")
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
    # the LV2 plugin does not ask pkg-config where the headers are
    export CPATH="$work/jack/usr/include"
fi

# compile FLTK first if there is no package for it, without installing it
if [ -n "$3" ]
then
    curl -fsSL --retry 3 -o fltk.tar.gz "https://github.com/fltk/fltk/releases/download/release-$3/fltk-$3-source.tar.gz"
    echo "$4  fltk.tar.gz" | sha256sum -c
    tar -xzf fltk.tar.gz
    cmake -S "fltk-$3" -B fltk-build -Wno-dev \
        -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX="$work/fltk" \
        -DFLTK_BACKEND_WAYLAND=OFF -DFLTK_BUILD_GL=OFF -DFLTK_BUILD_TEST=OFF \
        -DFLTK_BUILD_FLUID=OFF -DFLTK_BUILD_FLTK_OPTIONS=OFF
    cmake --build fltk-build -j"$(nproc)"
    cmake --install fltk-build
    # with a static FLTK, it neither recognizes the version nor links the libraries
    # that FLTK itself needs
    cmake_options+=(-DCMAKE_PREFIX_PATH="$work/fltk" -DCMAKE_CXX_FLAGS=-DFLTK_VERSION_1_4=1
        -DCMAKE_CXX_STANDARD_LIBRARIES="-Wl,--as-needed $(fltk/bin/fltk-config --use-images --ldstaticflags)")
fi

# compile and install it
cmake -S "rakarrack-plus-$1" -B build -Wno-dev \
    -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX=/usr -DENABLE_PFFFT=ON \
    "${cmake_options[@]}"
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
