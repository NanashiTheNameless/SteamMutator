# Contributing

Thank you for helping with Steam Mutator, the Unofficial NamelessNanashi Fork!

This is not the official version. Do not contact the original developer about this
fork, and send contributions for the official version to
[icedream/steamos-permanent-mods](https://github.com/icedream/steamos-permanent-mods).

## Share your scripts

**Did you make a script that is useful for others? Please submit it!** It does
not have to be perfect.

- **Pull request**: Add it to `config/examples/`, see below.
- **Issue**: Not used to Git? Paste it into the
  [script form](https://github.com/NanashiTheNameless/SteamMutator/issues/new?template=script_submission.yml).

You stay named as its author.

### Scripts that are not welcome

Scripts run as `root` on other people's devices, so everyone has to be able to
understand and trust them. These will be rejected:

- **Obfuscated scripts**, for example with encoded, encrypted, compressed or
  minified code, or with binaries inside of them.
- **Scripts that are uncommented or hard to follow.** Explain what each step does
  and why it is needed. Prefer simple commands over clever ones.
- **Scripts that use untrusted or unknown sources.** Only download from the SteamOS
  repositories or the official source of a well-known project. Link shorteners,
  file hosts, pastes and personal mirrors are not acceptable.

Submissions in issues and pull requests are scanned automatically for obvious
problems. A result without findings **does not mean that a script is safe**, a human
still reviews it. Scan yours before you submit it:

```sh
tools/scan-scripts.py config/examples/70-example.sh
```

### Writing a script

Scripts run as `root` at the end of every SteamOS update, on the current system.
SteamOS has two copies of itself, and updates replace the one that is not running.
Use these commands to change the updated copy:

- `run` runs a command in the updated copy.
- `run --write` does the same with a writable file system.
- `copy` copies files from the current to the updated copy.

[config/README.md.in](config/README.md.in) explains them in detail. Start with
this template:

```sh
#!/bin/bash

#
# Description: Install Example, which does something useful.
# Category: Apps
# Homepage: https://example.com
# Architectures: x86_64
# Requires: 00-pacman.sh
# Conflicts: none
# Network: yes
# Tested: SteamOS 3.8.14
# Notes:
#   - Anything users should know before they enable this.
# Author: Your name <https://github.com/your-name>
# Credits: Everyone whose work this builds on
#

run --write pacman -S --noconfirm --needed example
```

`Description`, `Category`, `Architectures`, `Requires`, `Conflicts`, `Network` and
`Author` are required for shipped scripts. Only add `aarch64` to `Architectures` if
everything the script needs exists on ARM, and say in the pull request whether you
tested it there. If you change someone else's script, keep `Author` and
add yourself to `Modified by`.

Keep in mind:

- **A failing script makes the whole SteamOS update fail.** Handle errors of
  anything that is not essential, and print a warning instead.
- The number at the start of the file name decides the order. Use one after the
  scripts that yours requires.
- Do not change the running system. Commands without `run` do so, and they are also
  executed during a dry run.
- Verify the checksum of files you download, unless pacman does it for you.
- `/home` is not available inside of the updated copy.
- Add your script to the table in `README.md`.

### Testing a script

Put it into `/etc/steammutator/` and run:

```sh
steammutator status
steammutator dry-run
```

This finds syntax errors and shows what would run.

Then make sure that your script does not brick SteamOS. This applies it in a
virtual machine like an update does, restarts into the changed system, and checks
that it still starts:

```sh
tests/vm/vm.py setup
tests/vm/vm.py script config/examples/70-example.sh
```

[README.md](README.md#testing-on-the-real-steamos) lists what this needs. The virtual
machine is not a Steam Deck, so it can not test hardware or the gaming mode. If you
can, also try it on your own device:

```sh
steammutator apply
```

Only write versions into `Tested` that you really tested it on.

## Change the toolkit

Install Go, autoconf, automake, make and ShellCheck. Then run the checks before you
open a pull request:

```sh
gofmt -l cmd internal
go vet ./...
go test ./...
tests/hook.sh
tests/scan.py
shellcheck -s bash -S error config/examples/*.sh scripts/*.in tools/*.sh
```

[README.md](README.md#development) lists more tests, including the ones with a
real SteamOS.

New scripts and source files should name their author. Update the documentation if
you change how something works.

## Pull requests

- Keep each one about a single topic.
- Fill in the template. A check fails if it is empty.
- Everything merged into the default branch is installed on all devices with this
  toolkit the next time they run it, as `root`. Expect careful reviews.

## Report problems

Use the [bug report form](https://github.com/NanashiTheNameless/SteamMutator/issues/new?template=bug_report.yml).
Include the output of `steammutator status` and the logs.

Report vulnerabilities privately instead, see [SECURITY.md](SECURITY.md).
