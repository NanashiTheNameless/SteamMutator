# Steam Mutator: Unofficial NamelessNanashi Fork

**https://github.com/NanashiTheNameless/SteamMutator**

> [!WARNING]
> **This is the UNOFFICIAL [NamelessNanashi Fork](https://github.com/NanashiTheNameless/SteamMutator).
> It is not made, endorsed or supported by the original developer.**
>
> - **Looking for the official version?** Go to
>   **[icedream/steamos-permanent-mods](https://github.com/icedream/steamos-permanent-mods)**.
> - **Do not contact the original developer about this fork.** Report problems
>   with it [here](https://github.com/NanashiTheNameless/SteamMutator/issues) instead.
> - The terminal interface, the installer and automatic updates only exist in this
>   fork.
>
> It is not affiliated with or supported by Valve either.

**Disclaimer:** This is an experiment and not stable in any shape or form. It
changes your operating system and runs the latest code of this fork as `root`.
Only use it if you feel adventurous and can deal with a broken OS.

This tool lets you use SteamOS with persistent system modifications and AUR
packages.

## Features

- Terminal interface to pick modifications, change settings, check for problems
  and apply everything
- Modifications are reapplied and the toolkit carries itself over on every
  SteamOS update
- Works with your own scripts next to the shipped ones

These scripts are included:

| Script | Purpose |
| --- | --- |
| `00-pacman.sh` | Make pacman and yay work, needed by most other scripts |
| `10-pacman-unstrip.sh` | Restore development files to compile software |
| `20-locale.sh` | Keep locale settings |
| `50-alien.sh` | Support non-Deck hardware |
| `50-golang.sh` | Install Go |
| `50-kdeconnect.sh` | Keep KDE Connect installed |
| `60-lsp-plugins.sh` | Install [LSP Plugins](https://lsp-plug.in) or keep them installed |
| `60-rakarrack-plus.sh` | Build and install [rakarrack-plus](https://github.com/Stazed/rakarrack-plus) |
| `90-grub.sh` | Keep GRUB settings |
| `90-homebrew-plugin-loader.sh` | Install Decky Loader |
| `90-ssh.sh` | Keep the SSH server enabled |
| `99-disable-readonly.sh` | Make the root file system writable after every update |

**Did you make a useful script yourself? Please [share it](#contributing)!**

## How does it work?

SteamOS has two copies of itself. Updates replace the one that is not running, and
you switch to it with the next restart. That is why everything you installed on the
system disappears.

These updates are installed by [RAUC](https://rauc.io). The toolkit hooks
into it with its own post-install script, which first calls the previously
configured hook and then runs all enabled scripts against the updated system.

## Install

Open a terminal in Desktop mode. If you never set a password for your user, set one
first:

```sh
passwd
```

Then run:

```sh
curl -fsSL https://github.com/NanashiTheNameless/SteamMutator/releases/download/Nightly-Rolling/install.sh | bash
```

There are no stable releases. This always installs the latest code from the
[Nightly-Rolling](https://github.com/NanashiTheNameless/SteamMutator/releases/tag/Nightly-Rolling)
release. `steammutator`
updates itself whenever you start it, apart from `status` and `list`, which do not
need root permissions. Without a network connection it continues with the
installed version, and `--no-update` skips the update once. Changes to the code
can take a few minutes to arrive since they are tested and built first.

Versions consist of the build date in UTC and the commit, for example
`2026.01.31-0123abc`. Show yours with:

```sh
steammutator --version
```

The installer verifies the checksum of the download, installs to `/usr/local`
and only disables the read-only mode of SteamOS while it is doing so.

The first installation also enables the update hook, unless the official version is
active. It does nothing to your system until you enable scripts, apart from keeping
the toolkit installed. Installing again or updating keeps your choice. To leave the
hook off, add `-s -- --no-hook` after `bash`.

### ARM

The Steam Deck has an `x86_64` processor. The download also contains a build for
`aarch64`, but **nobody tested it on an ARM device with SteamOS yet**, and it could
break the system. That is why the installer refuses to continue there unless you add
`-s -- --experimental-arm` after `bash`.

Scripts list the architectures that they support, and all others are hidden. These
are not available on ARM, since they are about hardware and a boot loader that the
Steam Frame does not have: `50-alien.sh` and `90-grub.sh`.

## Usage

```sh
steammutator
```

1. **Scripts**: Select what you want with the arrow keys and Enter. Press `v` to
   read a script first, since they include a lot of commentary. Page Down
   or the mouse wheel scroll through the details. You get a warning
   if a script needs another one that is not enabled, or conflicts with an enabled
   one.
2. **Settings**: Change how some of the scripts behave.
3. **Actions**: The update hook is already on after the first installation.
   **Nothing is kept on updates without it.** Either wait for the next SteamOS
   update, or choose one of the two ways to apply scripts right away, which are
   explained below. *Dry run* shows what would happen during an update.
4. **Status**: Check for problems, for example scripts that would make an update
   fail.

When you quit with scripts enabled, you are asked how to apply them, and only
again after you changed scripts or settings. If the pacman keyring is missing, you are asked whether to repair it.

### Ways to apply scripts

| | Update and apply now | Apply now without updating |
| --- | --- | --- |
| Changes | A new SteamOS next to the running one | The running system |
| Download | Several GB, plus what scripts need | Only what scripts need |
| Restart | Always needed | Only for some changes, such as GRUB settings |
| If a script breaks something | The previous system is still there | **There is no previous version to go back to** |

Use the update if you are unsure. Either way, changes are only kept on the next
SteamOS update if the update hook is enabled.

### Command line

Everything is also available for use in scripts:

```sh
# Check for problems
steammutator status

# List scripts, enable and disable them
steammutator list
steammutator enable 00-pacman.sh
steammutator disable 00-pacman.sh

# Turn the update hook on or off
steammutator hook on
steammutator hook off

# Show what enabled scripts would do
steammutator dry-run
steammutator dry-run --now

# Force a SteamOS update to apply scripts, restart afterwards. This also enables
# the update hook if it is off
steammutator apply

# Apply scripts to the running system instead, without an update
steammutator apply --now

# Fix pacman signature errors if you updated without 00-pacman.sh
steammutator repair-keyring

# Restore development files on the running system
steammutator prepare
```

### Your own scripts

Put scripts that end with `.sh` into `/etc/steammutator/`. They show up
in the interface as well. The `README.md` in that directory explains the commands
that are available to them, and how to describe your scripts, including what they
require and conflict with.

Note that if a script fails, the SteamOS update fails too.

### Coming from the official version

The installer leaves the update hook off if the official version is active, because
enabling it replaces the one of the official version. Its
configuration is not touched, so enable the scripts you want again and copy your
own ones and your settings:

| Official version | This fork |
| --- | --- |
| `/etc/steamos-permanent-mods/` | `/etc/steammutator/` |
| `/etc/default/steamos-permanent-mods` | `/etc/default/steammutator` |

## Uninstall

```sh
curl -fsSL https://github.com/NanashiTheNameless/SteamMutator/releases/download/Nightly-Rolling/install.sh | bash -s -- --uninstall
```

This restores the previous update hook. Your scripts and settings in `/etc` are
kept, and modifications that were already applied stay until the next update.

## Contributing

**Please submit useful scripts that you made!** If a script helped you, it most
likely helps others too, and it does not have to be perfect.

- Open a [pull request](https://github.com/NanashiTheNameless/SteamMutator/pulls)
  that adds it to `config/examples/`.
- Or paste it into an
  [issue](https://github.com/NanashiTheNameless/SteamMutator/issues/new?template=script_submission.yml),
  no Git knowledge needed.

Scripts that are obfuscated, uncommented or hard to follow are not welcome, and
neither are scripts that use untrusted or unknown sources.

You are credited as the author. [CONTRIBUTING.md](CONTRIBUTING.md) explains how to
write and test scripts, and how to work on the toolkit itself.

## Development

Building needs Go, autoconf, automake and make.

```sh
# Try the interface on a scratch directory
go run ./cmd/steammutator --root "$(mktemp -d)"

# Test the toolkit, and the update hook with stubbed system commands
go test ./...
tests/hook.sh

# Test the scanner for submitted scripts
tests/scan.py

# Test process cleanup in a real chroot, needs Docker
tests/chroot.sh

# Build the installable archive, then test installing, uninstalling and updating
tools/package.sh
tests/install.sh dist/*.tar.gz
tests/update.sh

# Install it on this system
tools/install.sh --archive dist/*.tar.gz
```

### Testing on the real SteamOS

`tests/vm/vm.py` runs SteamOS with its graphical desktop in a virtual machine. It
downloads Valve's recovery image and installs it with Valve's own script. This
needs KVM, QEMU, OVMF, `debugfs`, `bzip2`, `ssh`, about 25 GB of disk space, and no root
permissions. The download is faster if `axel` is installed,
and unpacking if `7zz` is.

```sh
# Download and install SteamOS, only needed once
tests/vm/vm.py setup

# Open SteamOS in a window with the interface running on its desktop
# Text can be copied and pasted between both if xclip or wl-clipboard is installed
tests/vm/vm.py start --show

# Run the automated tests
tests/vm/vm.py test

# Also run a real SteamOS update and check that everything survives it
tests/vm/vm.py test --update

# Check that a script does not brick SteamOS
tests/vm/vm.py script config/examples/70-example.sh

# Delete only logs and screenshots
tests/vm/vm.py clean --results

# Delete all files of the virtual machine, about 20 GB
tests/vm/vm.py clean
```

`start` installs your current code, `--plain` leaves that out. All changes are discarded
when it stops unless you add `--keep`. To open the interface again, run `steammutator`
in Konsole.

Tests save screenshots to `~/.cache/steammutator-vm/results`.

### Publishing

Every push to the default branch is tested, built and then published to the
`Nightly-Rolling` release, where all installations update themselves from. Builds are tied to
the repository they were published in, so this works in forks as well. Archives
that you build yourself do not update themselves.

The scripts and the hook can also be installed without the interface:

```sh
./autogen.sh
./configure --prefix=/usr/local --sysconfdir=/etc
make
sudo make install
```

## Security

Do not report vulnerabilities in public issues. [SECURITY.md](SECURITY.md) explains
how to report them privately.

## To icedream

Thank you for creating the original project! If you have an issue with this fork,
please ask me politely to remove it, for example by
[opening an issue](https://github.com/NanashiTheNameless/SteamMutator/issues), and
I will.

The original project does not have a license yet. However, based on
[your issue about licensing](https://github.com/icedream/steamos-permanent-mods/issues/10),
where you consider the GPL 2+ to guarantee that it stays open source, I assume that
you are okay with it. If you choose a license, I will follow it.

## Credits

This fork is made by NamelessNanashi:
[NanashiTheNameless/SteamMutator](https://github.com/NanashiTheNameless/SteamMutator).

The original project, including the update hook and most of the scripts, was
created by Carl Kittelberger (icedream):
[icedream/steamos-permanent-mods](https://github.com/icedream/steamos-permanent-mods).
