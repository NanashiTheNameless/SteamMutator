"""Minimal QEMU wrapper: boot, keyboard, screenshots and SSH.

Author: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
"""

import json
import os
import shutil
import socket
import subprocess
import tempfile
import time

FIRMWARE = [
    ("/usr/share/OVMF/OVMF_CODE_4M.fd", "/usr/share/OVMF/OVMF_VARS_4M.fd"),
    ("/usr/share/edk2/x64/OVMF_CODE.4m.fd", "/usr/share/edk2/x64/OVMF_VARS.4m.fd"),
    ("/usr/share/edk2/ovmf/OVMF_CODE.fd", "/usr/share/edk2/ovmf/OVMF_VARS.fd"),
]

SHIFTED = dict(zip('~!@#$%^&*()_+{}|:"<>?', "`1234567890-=[]\\;',./"))
KEY_NAMES = {
    "`": "grave_accent", "-": "minus", "=": "equal", "[": "bracket_left",
    "]": "bracket_right", "\\": "backslash", ";": "semicolon", "'": "apostrophe",
    ",": "comma", ".": "dot", "/": "slash", " ": "spc", "\n": "ret",
}


class VMError(Exception):
    pass


class VM:
    def __init__(self, directory, name, disks, show=False, ssh_key=None):
        self.directory = directory
        self.name = name
        self.disks = disks
        self.show = show
        self.ssh_key = ssh_key
        self.process = None
        self.qmp_file = None
        with socket.socket() as s:
            s.bind(("127.0.0.1", 0))
            self.ssh_port = s.getsockname()[1]

    def __enter__(self):
        return self

    def __exit__(self, *_):
        self.kill()

    def start(self):
        code, variables = next(
            (pair for pair in FIRMWARE if os.path.exists(pair[0])), (None, None))
        if code is None:
            raise VMError("UEFI firmware not found, install OVMF")
        # not in our directory, since socket paths have a low length limit
        self.runtime = tempfile.TemporaryDirectory(prefix="steammutator-")
        qmp_path = os.path.join(self.runtime.name, "qmp")
        # always start fresh, leftover boot entries prevent finding the disk
        own_variables = os.path.join(self.runtime.name, "efivars.fd")
        shutil.copy(variables, own_variables)
        command = [
            "qemu-system-x86_64", "-name", f"steammutator-{self.name}",
            "-enable-kvm", "-machine", "q35", "-cpu", "host",
            "-smp", str(min(4, os.cpu_count() or 1)), "-m", "4096",
            "-drive", f"if=pflash,format=raw,readonly=on,file={code}",
            "-drive", f"if=pflash,format=raw,file={own_variables}",
            # the desktop does not start with virtio-vga
            "-device", "VGA,xres=1280,yres=800",
            "-display", "gtk" if self.show else "none",
            "-device", "virtio-rng-pci", "-device", "qemu-xhci", "-device", "usb-tablet",
            "-netdev", f"user,id=net,hostfwd=tcp:127.0.0.1:{self.ssh_port}-:22",
            "-device", "virtio-net-pci,netdev=net,romfile=",
            "-qmp", f"unix:{qmp_path},server=on,wait=off",
            "-serial", f"file:{os.path.join(self.directory, self.name + '-serial.log')}",
        ]
        command += self.disks
        self.process = subprocess.Popen(command, stdin=subprocess.DEVNULL)
        qmp = socket.socket(socket.AF_UNIX)
        for _ in range(100):
            if self.process.poll() is not None:
                raise VMError("QEMU did not start")
            try:
                qmp.connect(qmp_path)
                break
            except OSError:
                time.sleep(0.1)
        else:
            raise VMError("QEMU does not respond")
        self.qmp_file = qmp.makefile("rw")
        self.qmp_file.readline()
        self.qmp("qmp_capabilities")

    def qmp(self, command, **arguments):
        self.qmp_file.write(json.dumps({"execute": command, "arguments": arguments}) + "\n")
        self.qmp_file.flush()
        while True:
            line = self.qmp_file.readline()
            if not line:
                raise VMError("QEMU is gone")
            answer = json.loads(line)
            if "error" in answer:
                raise VMError(f"{command}: {answer['error']['desc']}")
            if "return" in answer:
                return answer["return"]

    def key(self, combination):
        """Presses keys like "ret" or "ctrl-alt-t", named like in QEMU."""
        keys = [{"type": "qcode", "data": k} for k in combination.split("-")]
        self.qmp("send-key", keys=keys)
        time.sleep(0.12)

    def type(self, text):
        for char in text:
            shift = char.isupper() or char in SHIFTED
            char = SHIFTED.get(char, char.lower())
            self.key(("shift-" if shift else "") + KEY_NAMES.get(char, char))

    def screenshot(self, path):
        self.qmp("screendump", filename=os.path.abspath(path), format="png")

    def ssh_command(self, user="deck"):
        return [
            "ssh", "-i", self.ssh_key, "-p", str(self.ssh_port),
            "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null",
            "-o", "IdentitiesOnly=yes", "-o", "LogLevel=ERROR", "-o", "BatchMode=yes",
            "-o", "ConnectTimeout=5", f"{user}@127.0.0.1",
        ]

    def run(self, script, check=True, timeout=300, **kwargs):
        """Runs a shell script as the deck user and returns its output."""
        result = subprocess.run(
            self.ssh_command() + [script], stdout=subprocess.PIPE,
            stderr=subprocess.STDOUT, timeout=timeout, **kwargs)
        output = result.stdout.decode(errors="replace")
        if check and result.returncode != 0:
            raise VMError(f"failed with {result.returncode}: {script}\n{output}")
        return output

    def wait_for_ssh(self, timeout=240):
        end = time.time() + timeout
        while time.time() < end:
            if self.process.poll() is not None:
                raise VMError("VM stopped while booting")
            try:
                self.run("true", timeout=15)
                return
            except (VMError, subprocess.TimeoutExpired):
                time.sleep(2)
        raise VMError("VM does not answer through SSH")

    def wait_until_off(self, timeout, tick=lambda: None):
        """Calls tick about every second while waiting."""
        end = time.time() + timeout
        while True:
            try:
                self.process.wait(1)
                return
            except subprocess.TimeoutExpired:
                if time.time() > end:
                    raise VMError("VM did not turn off in time") from None
                tick()

    def kill(self):
        if self.process and self.process.poll() is None:
            self.process.terminate()
            self.process.wait(20)
