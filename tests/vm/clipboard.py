"""Shares the text clipboard between this computer and SteamOS in the VM.

Talks to the clipboard manager of the KDE desktop through SSH, so SteamOS needs no
additional software.

Author: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
"""

import base64
import os
import shlex
import shutil
import subprocess
import threading

# Text is passed as a command argument inside of the VM, which has a size limit.
LIMIT = 100_000

# Runs in the VM. Every line in both directions is one text, encoded as base64.
AGENT = r'''
import base64, json, select, subprocess, sys

def call(*args):
    return subprocess.run(["busctl", "--user", "--json=short", "--", "call", "org.kde.klipper", "/klipper",
                           "org.kde.klipper.klipper", *args], capture_output=True, text=True)

def read():
    result = call("getClipboardContents")
    return json.loads(result.stdout)["data"][0] if result.returncode == 0 else None

known = read()
pending = None
while True:
    if select.select([sys.stdin], [], [], 1)[0]:
        line = sys.stdin.readline()
        if not line:
            break
        pending = base64.b64decode(line).decode()
    if pending is not None:
        # fails until the desktop is ready
        if call("setClipboardContents", "s", pending).returncode != 0:
            continue
        known, pending = pending, None
    text = read()
    if known is None:
        known = text # from before we were connected
    elif text and text != known:
        known = text
        print(base64.b64encode(text.encode()).decode(), flush=True)
'''


def host_commands():
    """Returns the commands to read and write the clipboard of this computer."""
    if os.environ.get("WAYLAND_DISPLAY") and shutil.which("wl-copy") and shutil.which("wl-paste"):
        return ["wl-paste", "--no-newline", "--type", "text"], ["wl-copy", "--type", "text/plain"]
    if os.environ.get("DISPLAY") and shutil.which("xclip"):
        xclip = ["xclip", "-selection", "clipboard"]
        return [*xclip, "-o", "-t", "UTF8_STRING"], [*xclip, "-i"]
    return None


class Clipboard:
    """Copies whatever changes to the other side until it is closed."""

    def __init__(self, ssh_command, commands):
        self.read_command, self.write_command = commands
        self.lock = threading.Lock()
        self.known = None  # what both sides have
        self.closed = threading.Event()
        self.ssh_command = ssh_command
        self.connect()
        for target in (self.send, self.receive):
            threading.Thread(target=target, daemon=True).start()

    def connect(self):
        # unbuffered, since a buffer would hold back single lines
        self.agent = subprocess.Popen(
            [*self.ssh_command, "exec python3 -u -c " + shlex.quote(AGENT)],
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, bufsize=0)

    def __enter__(self):
        return self

    def __exit__(self, *_):
        with self.lock:
            self.closed.set()
            self.agent.kill()
            self.agent.wait()

    def read(self):
        try:
            result = subprocess.run(self.read_command, stdout=subprocess.PIPE,
                                    stderr=subprocess.DEVNULL, timeout=5)
            # fails if the clipboard is empty or has something else, like a picture
            return result.stdout.decode() if result.returncode == 0 else None
        except (subprocess.TimeoutExpired, UnicodeDecodeError):
            return None

    def write(self, text):
        # xclip stays in the background to provide the text
        subprocess.run(self.write_command, input=text.encode(), stdout=subprocess.DEVNULL,
                       stderr=subprocess.DEVNULL, timeout=5)

    def send(self):
        while not self.closed.wait(1):
            with self.lock:
                text = self.read()
                if not text or text == self.known or "\0" in text or len(text.encode()) > LIMIT:
                    continue
                try:
                    self.agent.stdin.write(base64.b64encode(text.encode()) + b"\n")
                    self.known = text
                except OSError:
                    pass  # try again once connected

    def receive(self):
        while not self.closed.is_set():
            self.receive_until_disconnected()
            # SteamOS restarts, or turns off
            if self.closed.wait(3):
                return
            with self.lock:
                if self.closed.is_set():
                    return
                self.connect()
                self.known = None

    def receive_until_disconnected(self):
        for line in self.agent.stdout:
            text = base64.b64decode(line).decode()
            with self.lock:
                if text == self.known or self.closed.is_set():
                    continue
                self.known = text
                try:
                    self.write(text)
                except subprocess.TimeoutExpired:
                    pass
