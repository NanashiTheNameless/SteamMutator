#!/bin/bash

#
# Installs, updates or removes the Steam Mutator toolkit.
#
# Author: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

set -euo pipefail

usage() {
    cat <<'EOF'
Steam Mutator, the Unofficial NamelessNanashi Fork
https://github.com/NanashiTheNameless/SteamMutator

usage: install.sh [options]

  --enable-hook    always enable the SteamOS update hook. Without this, only the
                   first installation enables it, unless the official version is
                   active
  --no-hook        do not enable the update hook
  --update         only install the latest version without further hints
  --uninstall      restore the original update hook and remove the toolkit
  --archive FILE   install this archive instead of downloading one
  --experimental-arm
                   allow installing on ARM, which nobody tested on a device yet
  --root DIR       install below DIR instead of the running system
  --help           show this text

Environment variables:
  STEAMMUTATOR_REPO      GitHub repository to download from
  STEAMMUTATOR_URL       download from this location instead
EOF
}

log() { echo "==> $*" >&2; }
die() { echo "ERROR: $*" >&2; exit 1; }

as_root() {
    if [ "$ROOT" != / ] || [ "$(id -u)" -eq 0 ]; then
        "$@"
    else
        sudo -- "$@"
    fi
}

cleanup() {
    if [ "$RELOCK" -eq 1 ]; then
        log "Enabling read-only mode again"
        as_root steamos-readonly enable || true
    fi
    if [ -n "$WORK_DIR" ]; then
        command rm -rf -- "$WORK_DIR"
    fi
}

unlock() {
    if [ "$ROOT" = / ] && command -v steamos-readonly >/dev/null; then
        if [[ "$(as_root steamos-readonly status 2>/dev/null || true)" != disabled* ]]; then
            log "Disabling read-only mode temporarily"
            RELOCK=1
            as_root steamos-readonly disable
        fi
    fi
}

uninstall() {
    local bin="${ROOT%/}/usr/local/bin/steammutator"
    unlock
    # updates would fail if rauc kept pointing to a missing hook
    if [ -x "$bin" ]; then
        as_root "$bin" --root "$ROOT" hook off
    elif grep -qs "^post-install=/usr/local/lib/$NAME/" "${ROOT%/}/etc/rauc/system.conf"; then
        die "The update hook is still enabled but steammutator is missing. Reinstall it first."
    fi
    as_root rm -rf -- "$bin" \
        "${ROOT%/}/usr/local/lib/$NAME" \
        "${ROOT%/}/usr/local/share/$NAME" \
        "${ROOT%/}/usr/local/share/doc/$NAME"
    log "Removed. Your scripts and settings were kept in /etc/$NAME and /etc/default/$NAME."
}

download() {
    local url="${STEAMMUTATOR_URL:-https://github.com/$REPO/releases/download/Nightly-Rolling}"
    local asset
    log "Downloading latest version from $REPO"
    curl -fsSL --retry 3 -o "$WORK_DIR/latest" "$url/latest"
    asset="$(grep -oEm1 'steammutator-[0-9a-f]{40}\.tar\.gz$' "$WORK_DIR/latest")" || die "Unexpected response."
    curl -fsSL --retry 3 -o "$WORK_DIR/$asset" "$url/$asset"
    (cd "$WORK_DIR" && sha256sum --quiet -c latest) || die "Checksum mismatch."
    ARCHIVE="$WORK_DIR/$asset"
}

# Everything runs from here, so that a partial download does nothing.
main() {
    NAME=steammutator
    REPO="${STEAMMUTATOR_REPO:-NanashiTheNameless/SteamMutator}"
    ROOT=/
    ARCHIVE=
    WORK_DIR=
    RELOCK=0
    local enable_hook=auto remove=0 update=0 arm=0

    while [ "$#" -gt 0 ]; do
        case "$1" in
        --enable-hook) enable_hook=1 ;;
        --no-hook) enable_hook=0 ;;
        --update) update=1 ;;
        --uninstall) remove=1 ;;
        --experimental-arm) arm=1 ;;
        --archive) ARCHIVE="${2:?--archive needs a file}"; shift ;;
        --root) ROOT="$(realpath -e -- "${2:?--root needs a directory}")"; shift ;;
        --help|-h) usage; return ;;
        *) usage >&2; die "Unknown option: $1" ;;
        esac
        shift
    done

    if [ "$ROOT" = / ]; then
        case "$(uname -m)" in
        x86_64) ;;
        aarch64)
            # whoever updates or uninstalls already agreed to this
            if [ "$arm$update$remove" = 000 ]; then
                die "ARM support is untested and could break SteamOS. Use --experimental-arm to install anyway."
            fi
            ;;
        *) die "Only x86_64 and aarch64 are supported." ;;
        esac
        if ! grep -qs '^ID="\?steamos"\?$' /etc/os-release; then
            die "This is not SteamOS. Use --root to install somewhere else."
        fi
        if [ "$(id -u)" -ne 0 ]; then
            log "Root permissions are required. If you never set a password, run 'passwd' first."
            sudo -- true || die "Could not get root permissions."
        fi
    fi

    trap cleanup EXIT
    if [ "$remove" -eq 1 ]; then
        uninstall
        return
    fi

    WORK_DIR="$(mktemp -d)"
    if [ -z "$ARCHIVE" ]; then
        download
    fi
    tar -tzf "$ARCHIVE" >/dev/null || die "Archive is damaged."
    if [ "$enable_hook" = auto ]; then
        enable_hook=1
        if [ "$update" -eq 1 ] || [ -e "${ROOT%/}/usr/local/lib/$NAME/post-install.sh" ]; then
            enable_hook=0 # keep what the user chose
        elif [ ! -e "${ROOT%/}/etc/rauc/system.conf" ]; then
            enable_hook=0 # nothing to hook into
        elif grep -qs '^post-install=.*/lib/steamos-permanent-mods/post-install.sh' "${ROOT%/}/etc/rauc/system.conf"; then
            enable_hook=0
            log "The official version is active. Its scripts stop running once you enable our update hook, so this leaves it off."
        fi
    fi
    unlock
    log "Installing Steam Mutator, the Unofficial NamelessNanashi Fork"
    log "Not supported by the original developer, see https://github.com/NanashiTheNameless/SteamMutator"
    as_root tar -xzf "$ARCHIVE" --no-same-owner --no-overwrite-dir -C "$ROOT"
    if [ "$enable_hook" -eq 1 ]; then
        as_root "${ROOT%/}/usr/local/bin/steammutator" --root "$ROOT" hook on
    fi
    if [ "$update" -eq 1 ]; then
        return
    fi
    log "Done. Run 'steammutator' to choose your modifications."
    if ! grep -qs "^post-install=/usr/local/lib/$NAME/" "${ROOT%/}/etc/rauc/system.conf"; then
        log "The update hook is off. Nothing survives an update until you enable it under Actions."
    fi
}

main "$@"
