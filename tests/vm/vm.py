#!/usr/bin/env python3
"""Tests the toolkit on the real SteamOS with its graphical desktop in a VM.

Needs KVM, qemu-system-x86_64, qemu-img, OVMF, debugfs, bzip2 and ssh, but no root
permissions. SteamOS gets downloaded from Valve and installed by their own script.
The download is faster if axel is installed, and unpacking if 7zz is.

Author: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
"""

import argparse
import contextlib
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import time
import urllib.request

sys.dont_write_bytecode = True
from clipboard import Clipboard, host_commands  # noqa: E402
from qemu import VM, VMError  # noqa: E402

HERE = os.path.dirname(os.path.abspath(__file__))
SOURCE = os.path.dirname(os.path.dirname(HERE))
CACHE = os.path.join(
    os.environ.get("XDG_CACHE_HOME") or os.path.expanduser("~/.cache"), "steammutator-vm")
IMAGE_URL = "https://steamdeck-images.steamos.cloud/recovery/steamdeck-repair-latest.img.bz2"
DISK_SIZE = 40 * 1024 ** 3

RECOVERY = os.path.join(CACHE, "recovery.img")
DISK = os.path.join(CACHE, "steamos.qcow2")
KEY = os.path.join(CACHE, "ssh-key")


def log(message):
    print(f"==> {message}", flush=True)


class Progress:
    """A status line that updates in place, or now and then without a terminal."""

    def __init__(self, label):
        self.label = label
        self.start = time.time()
        self.terminal = sys.stdout.isatty()
        self.shown = 0 if self.terminal else self.start

    def __enter__(self):
        return self

    def __exit__(self, *_):
        if self.terminal:
            print("\r\033[K", end="", flush=True)

    def show(self, status):
        now = time.time()
        if now - self.shown < (0.5 if self.terminal else 30):
            return
        self.shown = now
        text = f"    {self.label}: {status}, {duration(now - self.start)} elapsed"
        if self.terminal:
            width = shutil.get_terminal_size().columns - 1
            print("\r\033[K" + text[:width], end="", flush=True)
        else:
            print(text, flush=True)

    def show_part(self, done, total):
        if not total:
            self.show(f"{done / 1024 ** 3:.1f} GB")
            return
        status = f"{100 * done // total}% of {total / 1024 ** 3:.1f} GB"
        elapsed = time.time() - self.start
        if done and elapsed > 5:
            status += f", about {duration(elapsed * (total - done) / done)} left"
        self.show(status)


def duration(seconds):
    return f"{int(seconds) // 60}:{int(seconds) % 60:02}"


def nvme(path, options=""):
    return ["-drive", f"if=none,id=disk,format=qcow2,file={path},discard=unmap{options}",
            "-device", "nvme,drive=disk,serial=steammutator,bootindex=1"]


# Setup

def fetch(url, path):
    with urllib.request.urlopen(url) as source, open(path, "wb") as target, \
            Progress("Downloading") as progress:
        size = int(source.headers["Content-Length"] or 0)
        while chunk := source.read(1024 ** 2):
            target.write(chunk)
            progress.show_part(target.tell(), size)
    if size and os.path.getsize(path) != size:
        raise VMError("Download is incomplete")


def fetch_with_axel(url, path):
    """Uses several connections at once and continues interrupted downloads.

    Returns whether that worked, which it does not if axel is missing."""
    if not shutil.which("axel"):
        return False
    state = path + ".st"
    # axel can only continue its own downloads
    if os.path.exists(path) and not os.path.exists(state):
        os.unlink(path)
    progress = "--alternate" if sys.stdout.isatty() else "--quiet"
    if subprocess.run(["axel", progress, "--num-connections=8", f"--output={path}", url]).returncode == 0:
        return True
    log("axel failed, downloading without it")
    if os.path.exists(state):
        os.unlink(state)
    return False


def download():
    if os.path.exists(RECOVERY):
        return
    archive = RECOVERY + ".bz2"
    if not os.path.exists(archive):
        log("Downloading SteamOS (more than 3 GB)")
        if not fetch_with_axel(IMAGE_URL, archive + ".part"):
            fetch(IMAGE_URL, archive + ".part")
        os.rename(archive + ".part", archive)
    log("Unpacking, this takes several minutes")
    unpack(archive, RECOVERY + ".part")
    os.rename(RECOVERY + ".part", RECOVERY)
    os.unlink(archive)


def unpack(archive, path):
    size = os.path.getsize(archive)
    command = ["bzip2", "-dc"]
    if shutil.which("7zz"):  # uses all processor cores
        command = ["7zz", "x", "-tbzip2", "-si", "-so", "-bso0", "-bsp0"]
    with open(archive, "rb") as source, open(path, "wb") as target, \
            Progress("Unpacking") as progress, \
            subprocess.Popen(command, stdin=source, stdout=target) as process:
        try:
            while process.poll() is None:
                # shared with the process, so this is how far it has read
                progress.show_part(os.lseek(source.fileno(), 0, os.SEEK_CUR), size)
                time.sleep(0.5)
        except BaseException:
            process.kill()
            raise
    if process.returncode != 0:
        raise VMError("Unpacking failed, the download may be damaged. Use clean to start over")


def inject_provisioning():
    """Adds a service to the /etc overlay of the recovery system."""
    table = json.loads(subprocess.check_output(["sfdisk", "-J", RECOVERY]))["partitiontable"]
    var = next(p for p in table["partitions"] if p.get("name") == "var-A")
    with open(KEY + ".pub") as f:
        key = f.read().strip()
    with open(os.path.join(HERE, "provision.sh")) as f:
        script = f.read().replace("@SSH_KEY@", key).replace("@DISK_SIZE@", str(DISK_SIZE))
    unit = "\n".join([
        "[Unit]", "RequiresMountsFor=/home", "After=steamos-offload.target systemd-user-sessions.service",
        "[Service]", "Type=exec", "ExecStart=/bin/bash /etc/steammutator-setup.sh", ""])

    etc = "/lib/overlays/etc/upper"
    wants = f"{etc}/systemd/system/multi-user.target.wants"
    commands = [f"mkdir {etc}/systemd", f"mkdir {etc}/systemd/system", f"mkdir {wants}"]
    with tempfile.TemporaryDirectory() as tmp:
        for path, content in {
            f"{etc}/steammutator-setup.sh": script,
            f"{etc}/systemd/system/steammutator-setup.service": unit,
        }.items():
            local = os.path.join(tmp, os.path.basename(path))
            with open(local, "w") as f:
                f.write(content)
            commands += [f"rm {path}", f"write {local} {path}", f"sif {path} mode 0100644",
                         f"sif {path} uid 0", f"sif {path} gid 0"]
        link = f"{wants}/steammutator-setup.service"
        commands += [f"rm {link}", f"symlink {link} ../steammutator-setup.service"]
        command_file = os.path.join(tmp, "commands")
        with open(command_file, "w") as f:
            f.write("\n".join(commands) + "\n")
        offset = var["start"] * table.get("sectorsize", 512)
        # errors for existing directories and missing files are expected
        subprocess.run(["debugfs", "-w", "-f", command_file, f"{RECOVERY}?offset={offset}"],
                       stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=True)


def setup(_):
    if os.path.exists(DISK):
        log(f"Already set up, use clean to start over: {DISK}")
        return
    os.makedirs(CACHE, exist_ok=True)
    download()
    if not os.path.exists(KEY):
        subprocess.run(["ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "steammutator-test",
                        "-f", KEY], check=True)
    inject_provisioning()

    partial = DISK + ".part"
    subprocess.run(["qemu-img", "create", "-q", "-f", "qcow2", partial, str(DISK_SIZE)], check=True)
    log("Installing SteamOS, this takes several minutes")
    serial = os.path.join(CACHE, "setup-serial.log")

    def status():
        with open(serial, "rb") as f:
            output = f.read()
        step = "starting the recovery system"
        for marker, name in ((b"installing", "copying SteamOS"), (b"configuring", "preparing it for tests"),
                             (b"DONE", "turning off")):
            if b"steammutator-setup: " + marker in output:
                step = name
        # the total depends on the version, so there is no percentage
        return f"{step}, {os.stat(partial).st_blocks * 512 / 1024 ** 3:.1f} GB written"

    recovery = ["-drive", f"if=none,id=recovery,format=raw,file={RECOVERY},snapshot=on",
                "-device", "virtio-blk-pci,drive=recovery,bootindex=0"]
    with VM(CACHE, "setup", recovery + nvme(partial, ",cache=unsafe")) as vm, \
            Progress("Installing") as progress:
        vm.start()
        try:
            vm.wait_until_off(1800, lambda: progress.show(status()))
        except VMError:
            vm.screenshot(os.path.join(CACHE, "setup-failed.png"))
            raise
    with open(serial, errors="replace") as f:
        if "steammutator-setup: DONE" not in f.read():
            raise VMError(f"Installation failed, see {serial}")
    os.rename(partial, DISK)
    log("Done")


# Usage

def boot(show=False, keep=False):
    if not os.path.exists(DISK):
        raise VMError("SteamOS is not installed yet, run setup first")
    vm = VM(CACHE, "steamos", nvme(DISK, "" if keep else ",snapshot=on"), show, KEY)
    vm.start()
    return vm


def build(directory):
    log("Building")
    subprocess.run([os.path.join(SOURCE, "tools/package.sh"), directory],
                   env={**os.environ, "STEAMMUTATOR_REPO": ""}, check=True)


def install(vm, archive_directory):
    log("Installing")
    tar = subprocess.run(["tar", "-c", "-C", archive_directory, "."],
                         stdout=subprocess.PIPE, check=True).stdout
    vm.run("mkdir -p /tmp/toolkit && tar -x -C /tmp/toolkit", input=tar)
    vm.run("bash /tmp/toolkit/install.sh --archive /tmp/toolkit/steammutator-*.tar.gz")


def wait_for_desktop(vm):
    wait_for(vm, "pgrep -x plasmashell && systemctl --user show-environment | grep -q DISPLAY="
             " && ! pgrep ksplash", "the desktop")


def start(args):
    with tempfile.TemporaryDirectory() as tmp:
        if not args.plain:
            build(tmp)
        with boot(args.show, args.keep) as vm:
            log("Booting" + ("" if args.keep else ", all changes are discarded when it stops"))
            vm.wait_for_ssh()
            if not args.plain:
                install(vm, tmp)
                wait_for_desktop(vm)
                vm.run("systemd-run --user --collect --quiet konsole -e bash -c 'steammutator; exec bash'")
                log("The interface is open on the desktop. To open it again, run steammutator in Konsole.")
            log("Connect from here with: " + " ".join(vm.ssh_command()))
            with share_clipboard(vm) if args.show and not args.no_clipboard else contextlib.nullcontext():
                log("Turn SteamOS off or press Ctrl+C to stop.")
                vm.process.wait()


def share_clipboard(vm):
    commands = host_commands()
    if commands is None:
        log("Install xclip (X11) or wl-clipboard (Wayland) to copy and paste between here and SteamOS.")
        return contextlib.nullcontext()
    log("Text that you copy here can be pasted in SteamOS, and the other way around. "
        "Konsole uses Ctrl+Shift+C and Ctrl+Shift+V.")
    return Clipboard(vm.ssh_command(), commands)


def wait_for(vm, script, what, timeout=120):
    end = time.time() + timeout
    while time.time() < end:
        try:
            return vm.run(script, timeout=30)
        except (VMError, subprocess.TimeoutExpired):
            time.sleep(1)
    raise VMError(f"Timed out waiting for {what}")


class Test:
    def __init__(self, vm, output):
        self.vm = vm
        self.output = output

    def step(self, name):
        log(name)

    def expect(self, script, message):
        try:
            self.vm.run(script)
        except VMError as err:
            raise VMError(f"{message}\n{err}") from None

    def screenshot(self, name):
        path = os.path.join(self.output, name + ".png")
        self.vm.screenshot(path)
        return path

    def press_until(self, key, script, what):
        """Keys can get lost while windows still open, so try again."""
        for attempt in range(3):
            self.vm.key(key)
            try:
                return wait_for(self.vm, script, what, 15)
            except VMError:
                if attempt == 2:
                    raise

    def install(self, archive_directory):
        install(self.vm, archive_directory)
        self.expect("[ $(steamos-readonly status) = enabled ]", "read-only mode not restored")
        self.expect("steammutator list | grep -q 00-pacman.sh", "scripts not installed")

    def interface(self):
        self.step("Using the interface on the desktop")
        wait_for_desktop(self.vm)
        for _ in range(60):
            # blank or still loading screens compress to almost nothing
            if os.path.getsize(self.screenshot("1-desktop")) > 200_000:
                break
            time.sleep(2)
        time.sleep(5)
        self.screenshot("1-desktop")
        self.vm.run("systemd-run --user --collect --quiet konsole --fullscreen -e steammutator")
        wait_for(self.vm, "pgrep -x steammutator", "the interface")
        time.sleep(4)
        self.screenshot("2-scripts")
        self.press_until("ret", "[ -L /etc/steammutator/00-pacman.sh ]", "the script to be enabled")
        self.screenshot("3-enabled")
        self.vm.key("3")
        # the installer already enabled it
        hook = "grep -qx post-install=/usr/local/lib/steammutator/post-install.sh /etc/rauc/system.conf"
        self.expect(hook, "the installer did not enable the hook")
        for script, what in (f"! {hook}", "disabled"), (hook, "enabled"):
            self.press_until("ret", script, f"the hook to be {what}")
            time.sleep(4)  # restarts RAUC and then waits for a key
            self.vm.key("ret")
            time.sleep(2)
        self.vm.key("4")
        time.sleep(1)
        self.screenshot("4-status")
        # does not ask how to apply scripts, unlike q
        self.press_until("ctrl-c", "! pgrep -x steammutator", "the interface to close")

    def dry_run(self):
        self.step("Dry run")
        output = self.vm.run("sudo steammutator dry-run")
        other = {"A": "B", "B": "A"}[self.vm.run("sudo steamos-bootconf this-image").strip()]
        if f"Would run on slot {other}" not in output or f"Running on slot {other}" in output:
            raise VMError(f"Unexpected dry run output:\n{output}")

    def update(self):
        self.step("Running a real SteamOS update, this downloads several GB")
        self.vm.run("printf '%s\\n' 'run --write touch /usr/steammutator-test' 'copy /etc/hostname' "
                    "| sudo tee /etc/steammutator/99-test.sh")
        with open(os.path.join(self.output, "update.log"), "w") as f:
            f.write(self.vm.run("sudo steammutator apply 2>&1", timeout=7200))
        self.screenshot("5-updated")
        slot = self.vm.run("sudo steamos-bootconf this-image").strip()
        boot_id = self.vm.run("cat /proc/sys/kernel/random/boot_id").strip()
        self.vm.run("sudo systemctl reboot", check=False)
        wait_for(self.vm, f"[ $(cat /proc/sys/kernel/random/boot_id) != {boot_id} ]", "the reboot", 400)
        self.expect(f"[ $(sudo steamos-bootconf this-image) != {slot} ]", "still on the old system")
        self.expect("[ -e /usr/steammutator-test ]", "user script did not run")
        self.expect("[ $(steamos-readonly status) = enabled ]", "read-only mode not restored")
        status = self.vm.run("sudo steammutator status")
        log("Status after the update:\n" + status)

    def uninstall(self):
        self.step("Uninstalling")
        self.vm.run("bash /tmp/toolkit/install.sh --uninstall")
        self.expect("grep -qx post-install=/usr/lib/rauc/post-install.sh /etc/rauc/system.conf",
                    "original hook not restored")
        self.expect("[ ! -e /usr/local/bin/steammutator ]", "still installed")


def test(args):
    output = os.path.abspath(args.output)
    os.makedirs(output, exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:
        build(tmp)
        log("Booting SteamOS")
        with boot(args.show) as vm:
            run = Test(vm, output)
            try:
                vm.wait_for_ssh()
                run.install(tmp)
                run.interface()
                run.dry_run()
                if args.update:
                    run.update()
                    run.install(tmp)  # /tmp is gone after the reboot
                run.uninstall()
            except VMError:
                if vm.process.poll() is None:
                    run.screenshot("failed")
                raise
    log(f"All good. Screenshots are in {output}")


def requirements(path, seen=()):
    """Returns the shipped scripts that a script needs, in the right order."""
    with open(path, encoding="utf-8") as f:
        match = re.search(r"(?m)^# Requires: *(.*)$", f.read())
    names = []
    for name in re.split(r"[ ,]+", match.group(1).strip()) if match else []:
        shipped = os.path.join(SOURCE, "config/examples", os.path.basename(name))
        if name not in seen and os.path.exists(shipped):
            names += requirements(shipped, (*seen, name)) + [name]
    return names


def apply_and_restart(vm, args, names, enabled, archive_directory):
    vm.wait_for_ssh()
    install(vm, archive_directory)
    wait_for_desktop(vm)
    if enabled:
        log("Also enabling what it requires: " + " ".join(enabled))
        vm.run("sudo steammutator enable " + " ".join(enabled))
    for path, name in zip(args.files, names):
        with open(path, "rb") as f:
            vm.run(f"sudo tee /etc/steammutator/{name} >/dev/null", input=f.read())
    vm.run("sudo steammutator hook on")
    state = "systemctl --failed --no-legend --plain | cut -d' ' -f1 | sort"
    failed_before = set(vm.run(state).split())
    slot = vm.run("sudo steamos-bootconf this-image").strip()
    boot_id = vm.run("cat /proc/sys/kernel/random/boot_id").strip()

    log("Applying " + " ".join(names))
    # RAUC calls the hook with these and without a terminal. Valve's part of
    # it only warns about the missing bundle.
    output = vm.run(
        "sudo systemd-run --quiet --wait --pipe -E RAUC_UPDATE_SOURCE=/nonexistent "
        "-E RAUC_BUNDLE_MOUNT_POINT=/nonexistent /usr/local/lib/steammutator/post-install.sh 2>&1; echo \"exit=$?\"",
        timeout=args.timeout * 60)
    path = os.path.join(args.output, "script.log")
    with open(path, "w", encoding="utf-8") as f:
        f.write(output)
    log(f"The output is in {path}")
    if not output.rstrip().endswith("exit=0"):
        raise VMError("A SteamOS update would FAIL with this:\n" + "\n".join(output.split("\n")[-15:]))

    log("Restarting into the changed system")
    vm.run("sudo systemctl reboot", check=False)
    wait_for(vm, f"[ $(cat /proc/sys/kernel/random/boot_id) != {boot_id} ]", "SteamOS to start. It is probably BRICKED", 400)
    if vm.run("sudo steamos-bootconf this-image").strip() == slot:
        raise VMError("SteamOS fell back to the old system, the changed one is BRICKED")
    wait_for(vm, "pgrep -x plasmashell", "the desktop. It is probably BROKEN", 180)
    wait_for(vm, "curl -sSI https://steamdeck-packages.steamos.cloud", "the network. It is probably BROKEN", 60)
    wait_for(vm, "[ $(systemctl is-system-running) != starting ]", "all services to start", 180)
    time.sleep(5)
    vm.screenshot(os.path.join(args.output, "script.png"))
    problems = [f"Service failed: {unit}" for unit in sorted(set(vm.run(state).split()) - failed_before)]
    for command, message in (
            ("systemctl is-active NetworkManager sddm rauc dbus", "An essential service does not run"),
            ("sudo rauc status", "Further updates are impossible"),
            # SteamOS always deletes the keyring, which only matters for 00-pacman.sh
            ("! sudo steammutator status 2>&1 | grep ^FAIL | grep -v 'keyring missing'", "The toolkit reports problems")):
        result = vm.run(f"{command} 2>&1 || echo COMMAND-FAILED")
        if "COMMAND-FAILED" in result:
            problems.append(message + ":\n" + result.replace("COMMAND-FAILED", "").strip())
    if problems:
        raise VMError("SteamOS starts, but has problems:\n" + "\n".join(problems))
    log("Free space: " + vm.run("df -h --output=avail / | tail -n 1").strip())


def script(args):
    """Applies scripts to the updated system copy like an update does, without
    downloading one, and then checks that SteamOS still starts from it."""
    os.makedirs(args.output, exist_ok=True)
    names = [os.path.basename(path) for path in args.files]
    if any(not re.fullmatch(r"[\w.-]+\.sh", name) for name in names):
        raise VMError("Names of scripts have to end with .sh and must not have special characters")
    enabled = sorted({name for path in args.files for name in requirements(path)} - set(names))

    with tempfile.TemporaryDirectory() as tmp:
        build(tmp)
        log("Booting SteamOS, all changes are discarded afterwards")
        with boot(args.show) as vm:
            try:
                apply_and_restart(vm, args, names, enabled, tmp)
            except VMError:
                if vm.process.poll() is None:
                    vm.screenshot(os.path.join(args.output, "script-failed.png"))
                raise
    log("SteamOS still starts, with its desktop, network and update service.")
    log("This does not test Steam Deck hardware, the gaming mode, or whether the script does what it should.")


def running_vms():
    """Returns the process IDs of virtual machines that use our files."""
    pids = []
    for pid in filter(str.isdigit, os.listdir("/proc")):
        try:
            with open(f"/proc/{pid}/cmdline", "rb") as f:
                arguments = f.read().decode(errors="replace").split("\0")
        except OSError:
            continue  # stopped in the meantime
        if "qemu-system" in arguments[0] and any(CACHE + "/" in a for a in arguments):
            pids.append(pid)
    return pids


def clean(args):
    pids = running_vms()
    if pids:
        raise VMError("A virtual machine is still running, turn it off first. Process: " + " ".join(pids))
    path = os.path.join(CACHE, "results") if args.results else CACHE
    if not os.path.isdir(path):
        log(f"Nothing to delete, {path} does not exist")
        return
    size = sum(os.lstat(os.path.join(directory, name)).st_blocks * 512
               for directory, _, names in os.walk(path) for name in names)
    shutil.rmtree(path)
    log(f"Deleted {path} and freed {size / 1024 ** 3:.1f} GB")


def main():
    parser = argparse.ArgumentParser(description=__doc__,
                                     formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(dest="command", required=True)
    commands.add_parser("setup", help="download and install SteamOS").set_defaults(run=setup)
    p = commands.add_parser("start", help="boot SteamOS with the toolkit to use it by hand")
    p.add_argument("--show", action="store_true", help="open a window")
    p.add_argument("--keep", action="store_true", help="keep changes, also for later tests")
    p.add_argument("--plain", action="store_true", help="do not install the toolkit")
    p.add_argument("--no-clipboard", action="store_true",
                   help="do not share the clipboard, which --show does otherwise")
    p.set_defaults(run=start)
    p = commands.add_parser("test", help="run the automated tests")
    p.add_argument("--show", action="store_true", help="open a window")
    p.add_argument("--update", action="store_true",
                   help="also test a real system update, downloads several GB")
    p.add_argument("--output", default=os.path.join(CACHE, "results"), help="where to put screenshots")
    p.set_defaults(run=test)
    p = commands.add_parser("script", help="test that SteamOS still starts with a script")
    p.add_argument("files", nargs="+", metavar="FILE", help="script to test")
    p.add_argument("--show", action="store_true", help="open a window")
    p.add_argument("--timeout", type=int, default=40, help="minutes that the scripts can take")
    p.add_argument("--output", default=os.path.join(CACHE, "results"), help="where to put the log and a screenshot")
    p.set_defaults(run=script)
    p = commands.add_parser("clean", help="delete all VM files, including SteamOS and the results")
    p.add_argument("--results", action="store_true", help="only delete logs and screenshots")
    p.set_defaults(run=clean)
    args = parser.parse_args()
    try:
        args.run(args)
    except VMError as err:
        sys.exit(f"ERROR: {err}")
    except KeyboardInterrupt:
        sys.exit(130)


if __name__ == "__main__":
    main()
