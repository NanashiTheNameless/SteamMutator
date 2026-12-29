#!/usr/bin/env python3
"""Looks for obviously dangerous or hard to review things in shell scripts.

This only reads scripts and never runs them. It catches careless and clumsy
attempts, not clever ones, so it does not replace a review by a human.

usage:
  tools/scan-scripts.py FILE...    scan local files
  tools/scan-scripts.py --github   scan the pull request or issue that triggered
                                   the current GitHub workflow and comment on it

Author: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
"""

import base64
import collections
import json
import os
import re
import subprocess
import sys
import unicodedata

DANGER, REVIEW = "danger", "review"
MARKER = "<!-- steammutator-scan -->"
MAX_SIZE = 200_000
EXAMPLES = "config/examples/"
FIELDS = ("Description", "Category", "Architectures", "Requires", "Conflicts", "Network", "Author")

# line is 0 for findings about the whole file
Finding = collections.namedtuple("Finding", "level line message")

SHELL = r"(?:env\s+(?:\S+=\S*\s+)*)?(?:/(?:usr/)?bin/)?(?:ba|z|da|k)?sh\b"
RUNNER = r"(?:run\s+(?:-\S+\s+)*|sudo\s+(?:-\S+\s+)*)*"
ASSIGNMENTS = r"(?:\w+=(?:\"[^\"]*\"|'[^']*'|\S*)\s+)*"
# with -c, -e or -p these run their arguments instead of what they are given
INTERPRETER = (rf"{RUNNER}{ASSIGNMENTS}{RUNNER}(?:{SHELL}|(?:python[0-9.]*|perl|node)\b(?!\s+-\w*[cep])"
               r"|source\b|\.\s)")
DECODER = r"(?:base(?:64|32)\s+(?:\S+\s+)*?(?:-d|-D|--decode)|xxd\s+-\S*r|openssl\s+(?:enc|base64)\b.*\s-d|rot13|uudecode)"
START = r"(?:^|[;&|(){}!`'\"]|\b(?:then|do|else|run|sudo|xargs|exec)\s)\s*(?:-\S+\s+)*"

# everything else on GitHub can be from anybody
TRUSTED_URLS = ("https://github.com/SteamDeckHomebrew/",)
UNVERIFIED = "Runs a downloaded script without verifying it"

RULES = [(level, re.compile(pattern, re.I), message) for level, pattern, message in [
    # hidden code
    (DANGER, rf"{DECODER}.*\|\s*{INTERPRETER}", "Decodes hidden data and runs it"),
    (DANGER, rf"(?:eval|{SHELL}\s+-c|source|\.)\s.*{DECODER}", "Decodes hidden data and runs it"),
    (DANGER, rf"\b(?:gunzip|zcat|xzcat|bzcat|zstdcat|gzip\s+-\S*d|xz\s+-\S*d|rev|tr)\b[^|]*\|\s*{INTERPRETER}",
     "Unpacks or transforms data and runs it"),
    (DANGER, r"(?:\\x[0-9a-f]{2}){6}|(?:\\[0-7]{3}){6}", "Contains text hidden with escape sequences"),
    (DANGER, r"[A-Za-z0-9+/]{200}", "Contains a long block of encoded data"),
    (REVIEW, r"\beval\b", "Uses eval, which hides what gets executed"),
    (REVIEW, DECODER, "Decodes data"),
    # remote control and leaking data
    (DANGER, r"/dev/(?:tcp|udp)/", "Opens a raw network connection"),
    (DANGER, rf"{START}(?:nc|ncat|netcat|socat|telnet)\s", "Uses a tool for raw network connections"),
    (DANGER, r"discord(?:app)?\.com/api/webhooks|api\.telegram\.org|webhook\.site|requestbin|burpcollaborator|\.ngrok",
     "Contacts a service that is often used to leak data"),
    (DANGER, r"/etc/g?shadow\b|\.ssh/id_|\.gnupg/private|loginusers\.vdf|/config/config\.vdf|\bssfn|key4\.db|logins\.json|Login Data",
     "Accesses passwords, keys or login data"),
    (DANGER, r"authorized_keys", "Changes who can log in through SSH"),
    (REVIEW, r"\bcurl\b.*\s(?:-T|-F|-d|--upload-file|--form\S*|--data\S*|--json)\b|\bwget\b.*--(?:post|body)-",
     "Sends data to a server"),
    # untrusted sources
    (DANGER, r"https?://(?!127\.)\d+\.\d+\.\d+\.\d+", "Uses an IP address instead of a known website"),
    (DANGER, r"://(?:[\w-]+\.)*(?:pastebin\.com|paste\.ee|hastebin\.com|rentry\.(?:co|org)|termbin\.com|0x0\.st|ix\.io|"
             r"transfer\.sh|file\.io|gofile\.io|catbox\.moe|mediafire\.com|mega\.nz|anonfiles\.com|cdn\.discordapp\.com|"
             r"bit\.ly|tinyurl\.com|t\.co|goo\.gl|is\.gd|cutt\.ly|git\.io)\b",
     "Uses a link shortener, paste or file host"),
    (DANGER, r"\bcurl\b.*\s(?:-[a-zA-Z]*k\b|--insecure)|\bwget\b.*--no-check-certificate|sslverify\W+false",
     "Disables the verification of encrypted connections"),
    (DANGER, r"SigLevel\s*=\s*.*(?:Never|TrustAll)|--nogpgcheck|--skippgpcheck|--skipchecksums|--skipinteg",
     "Disables the verification of packages"),
    (REVIEW, rf"\b(?:curl|wget)\b.*\|\s*{INTERPRETER}|{SHELL}\s+(?:-c\s+)?[\"']?(?:<\(|\$\()\s*(?:curl|wget)",
     UNVERIFIED),
    (REVIEW, r"\bhttp://", "Uses an unencrypted connection"),
    (REVIEW, r"pacman-key\s.*(?:--add|-a\b|--lsign|--recv)", "Trusts additional package signing keys"),
    (REVIEW, r"\b(?:pip3?|npm|cargo|gem|go)\s+install\b|\b(?:yay|paru|makepkg)\b", "Installs software from outside of the SteamOS repositories"),
    # destruction and permissions
    (DANGER, r"\brm\s+(?:-\S+\s+)*(?:--\s+)?[\"']?(?:/|~|\$\{?HOME\}?|/(?:home|etc|usr|var|boot|efi|esp|opt)(?:/deck)?)/?\*?[\"']?(?:\s|;|$)",
     "Deletes a whole system or home directory"),
    (DANGER, rf"{START}(?:mkfs\S*|wipefs|blkdiscard|shred|sgdisk|sfdisk|fdisk|parted)\s", "Changes or erases whole drives"),
    (DANGER, r"\bdd\b.*\bof=/dev/|>\s*/dev/(?:sd|nvme|mmcblk|disk)", "Writes directly to a drive"),
    (DANGER, r":\s*\(\)\s*\{.*:\s*\|\s*:", "Is a fork bomb"),
    (DANGER, r"\bNOPASSWD\b|/etc/sudoers(?!\.d/\*)", "Changes who can become root"),
    (DANGER, r"\bchmod\s+(?:-\S+\s+)*(?:[ug+]*\+\S*s|[2467][0-7]{3})\b", "Lets others run a program as root"),
    (DANGER, r"ld\.so\.preload|\bLD_PRELOAD=", "Injects code into other programs"),
    (DANGER, r"\bHISTFILE\b|history\s+-c|journalctl\s.*--vacuum", "Hides traces of what was done"),
    (DANGER, rf"{START}(?:useradd|usermod|passwd|chpasswd)\s", "Changes user accounts or passwords"),
    (REVIEW, r"\bchmod\s+(?:-\S+\s+)*(?:777|a\+\S*w|o\+\S*w)", "Lets everyone change files"),
    (REVIEW, r"\bcrontab\b|/etc/cron|\.timer\b|/etc/profile|\.bashrc", "Makes something run again later"),
    (REVIEW, r"/home/deck|/root/|\$HOME\b|~/", "Accesses files of the user"),
]]

# what SteamOS needs to start, update itself, or be usable
ESSENTIAL_PACKAGES = (r"(?:linux(?:-neptune\S*)?|systemd\S*|glibc|bash|coreutils|filesystem|util-linux|pam\S*|sudo|shadow|dbus\S*|kmod|"
                      r"pacman|btrfs-progs|e2fsprogs|dosfstools|mkinitcpio\S*|dracut\S*|grub|rauc|casync|desync|holo-\S+|jupiter-\S+|"
                      r"steamos-\S+|steam|steam-\S+|steamdeck-\S+|gamescope|sddm|plasma-\S+|kwin|networkmanager|mesa|"
                      r"vulkan-radeon|pipewire|wireplumber|openssl|curl|ca-certificates\S*|rsync|jq)")
ESSENTIAL_UNITS = (r"(?:sddm|display-manager|NetworkManager|wpa_supplicant|iwd|dbus\S*|polkit|rauc|systemd-\S+|steamos-\S+|jupiter-\S+|"
                   r"getty\S*|user@\S*|local-fs\S*|sysinit\S*|basic|multi-user|graphical|default|\S+\.mount)")
SYSTEM_DIRECTORIES = (r"/(?:usr|etc|var|boot|efi|esp|lib(?:64|32)?|s?bin|opt|home|root|dev|proc|sys)"
                      r"(?:/(?:s?bin|lib(?:32|64)?|share|local|include|lib/(?:systemd|modules|firmware|pacman)))?")
ARGUMENTS = r"\s(?:[^;&|]*\s)?[\"']?"
END = r"/?\*?[\"']?(?=\s|;|&|\||\)|$)"

# things that can keep SteamOS from starting or make updates fail
BRICK_RULES = [(level, re.compile(pattern, re.I), "Can brick the system: " + message if level == DANGER else message)
               for level, pattern, message in [
    (DANGER, rf"\bpacman\s[^;&|]*-(?:R\w*|-remove){ARGUMENTS}{ESSENTIAL_PACKAGES}{END}", "removes an essential package"),
    (DANGER, r"\bpacman\s[^;&|]*(?:-R\w*dd|-S(?!\w*w)\w*dd|-U\w*dd|-R\w*c|--nodeps|--cascade|--dbonly)", "ignores or removes dependencies"),
    (DANGER, r"\bpacman\s[^;&|]*-(?:S\w*u|-sync\s[^;&|]*--sysupgrade)", "upgrades all packages, which mixes SteamOS versions"),
    (DANGER, rf"\bsystemctl\s[^;&|]*(?:mask|disable|stop|kill){ARGUMENTS}{ESSENTIAL_UNITS}(?:\.(?:service|target|socket))?{END}",
     "turns off an essential service"),
    (DANGER, r"\bsystemctl\s[^;&|]*(?:set-default|isolate|emergency|rescue)\b", "changes what the system starts"),
    (DANGER, rf"{START}(?:systemctl\s+(?:-\S+\s+)*)?(?:reboot|poweroff|halt|shutdown|kexec|suspend|hibernate)\b",
     "turns the device off in the middle of an update"),
    (DANGER, r"\b(?:steamos-(?:bootconf|chroot|finalize-install|boot-install|partsets|grub-\w+|atomupd-client|update|select-branch|factory-reset\S*)|"
             r"atomupd-manager|rauc\s+(?:install|status)|efibootmgr|bootctl|grub-install|flashrom|fwupdmgr|jupiter-biosupdate)\b",
     "changes the boot loader, firmware or update process"),
    (DANGER, rf"\b(?:rm|mv|truncate|unlink|find){ARGUMENTS}(?:/(?:boot|efi|esp)/\S+|/(?:usr/)?lib/modules\S*|{SYSTEM_DIRECTORIES}{END})",
     "deletes or moves system files"),
    (DANGER, rf"\b(?:chmod|chown|chgrp|setfacl)\s[^;&|]*-\w*R{ARGUMENTS}(?:/|{SYSTEM_DIRECTORIES}){END}",
     "changes the permissions of system directories"),
    (DANGER, r"(?:>|\b(?:tee|sed|cp|mv|install|rm|ln|dd|truncate)\s[^;&|]*)\s*[\"']?"
             r"/(?:etc/(?:fstab|crypttab|passwd|group|nsswitch\.conf|ld\.so\.conf\b|machine-id|pam\.d|rauc|steamos-atomupd|os-release)|"
             r"(?:usr/)?lib/(?:rauc|ld-linux)|boot/|efi/|esp/)", "changes files that are needed to start or update"),
    (DANGER, r"\bbtrfs\s+(?:subvolume\s+(?:delete|set-default)|check\s.*--repair|filesystem\s+resize)|\btune2fs\b|\bresize2fs\b",
     "changes file systems"),
    (DANGER, rf"\bmount\b[^;&|]*\s{SYSTEM_DIRECTORIES}{END}|\bumount\b[^;&|]*\s(?:/|{SYSTEM_DIRECTORIES}){END}|/proc/sysrq-trigger",
     "changes what is mounted"),
    (REVIEW, r"\bupdate-grub\b|\bgrub-mkconfig\b|/etc/default/grub|/etc/grub\.d", "Changes the boot menu or kernel parameters"),
    (REVIEW, r"\bmkinitcpio\b|\bdracut\b|/etc/modprobe\.d|/etc/modules-load\.d|\bdkms\b|/etc/mkinitcpio",
     "Changes what the kernel loads when it starts"),
    (REVIEW, r"\bpacman\s[^;&|]*-S[^;&|]*\s(?:linux(?:-\S+)?|mesa\S*|gamescope|systemd|glibc)(?=\s|$)", "Replaces the kernel, firmware or other essential packages"),
    (REVIEW, r"/etc/(?:sddm\.conf|X11|environment|locale\.conf|pacman\.conf|udev|security)|\bmount\b[^;&|]*remount",
     "Changes a sensitive part of the system"),
    (REVIEW, r"--overwrite\b", "Overwrites files of other packages"),
    (REVIEW, r"^(?!.*\byes\b)(?=.*\bpacman\s[^;&|]*-(?:S(?!s|i|l|g|y\s*$)|R|U))(?!.*--noconfirm)", "Waits for an answer, use --noconfirm"),
    (REVIEW, r"\bread\s+(?:-\w+\s+)*-\w*p", "Waits for input, which nobody can give during an update"),
    (REVIEW, r"(?:^|[;&|]\s*)(?:exit\s+[1-9]|return\s+[1-9]|false)\b", "Makes the whole SteamOS update fail"),
    (REVIEW, r"\bwhile\s+(?:true|:)", "Could run forever"),
]]

RUNNING_SYSTEM = re.compile(
    r"^\s*(?:sudo\s+)?(?:pacman\s+-(?:S|R|U)\S*|systemctl\s+(?:enable|disable|mask|stop|start|restart)|rm|mv|cp|ln|"
    r"install|tee|sed\s+-i|chmod|chown|mkdir|mount|umount)\s")

TRUSTED_HOSTS = re.compile(r"(?:.*\.)?(?:steamos\.cloud|archlinux\.org|steampowered\.com|valvesoftware\.com|example\.(?:com|org))$")


def logical_lines(text):
    """Joins continued lines, so that commands can not be split up to hide."""
    number, current = 0, ""
    for i, line in enumerate(text.split("\n"), 1):
        if line.lstrip().startswith("#"):
            if not current:
                continue  # comments do not run
            line = ""
        if not current:
            number = i
        if line.endswith("\\"):
            current += line[:-1]
            continue
        current += line
        if re.search(r"(?:\||&&)\s*$", current):
            current += " "
            continue
        if current.strip():
            yield number, current
        current = ""
    if current.strip():
        yield number, current


def scan(data, example=False):
    """Returns all findings for the content of a script."""
    if len(data) > MAX_SIZE:
        return [Finding(DANGER, 0, "Is too large to be a reviewable script")]
    try:
        text = data.decode("utf-8")
    except UnicodeDecodeError:
        return [Finding(DANGER, 0, "Contains binary data")]
    text = text.replace("\r\n", "\n")
    findings = []

    for i, line in enumerate(text.split("\n"), 1):
        # zero-width characters, text direction changes, escape codes and such
        if any(unicodedata.category(c) in ("Cc", "Cf", "Co", "Cn") and c != "\t" for c in line):
            findings.append(Finding(DANGER, i, "Contains invisible characters that can hide code"))
        if len(line) > 400:
            findings.append(Finding(DANGER, i, "Is so long that it can not be reviewed"))
        elif re.search(r"\S {40,}\S", line):
            findings.append(Finding(DANGER, i, "Moves code out of view with many spaces"))

    inside = None  # the end of a text block that gets passed to a run command
    for number, line in logical_lines(text):
        if inside is not None:
            if line.strip() == inside:
                inside = None
        elif example and RUNNING_SYSTEM.search(line):
            findings.append(Finding(REVIEW, number, "Changes the running system instead of the updated one, also during a dry run"))
        block = re.search(r"\brun\s.*<<-?\s*[\"']?(\w+)", line)
        if block and inside is None:
            inside = block.group(1)
        if len(line) > 5000:
            findings.append(Finding(DANGER, number, "Is so long that it can not be reviewed"))
            line = line[:5000]
        # quotes inside of words do not change commands, but would hide them
        plain = re.sub(r"(?<=\w)(?:''|\"\"|\\)(?=\w)", "", line)
        urls = re.findall(r"https?://[^\s\"'|;&)]+", line, re.I)
        trusted = bool(urls) and all(url.startswith(TRUSTED_URLS) and ".." not in url for url in urls)
        for level, pattern, message in RULES + (BRICK_RULES if example else []):
            if trusted and message == UNVERIFIED:
                continue
            if pattern.search(line) or pattern.search(plain):
                findings.append(Finding(level, number, message))
        if plain != line and re.search(r"\w(?:''|\"\")\w", line):
            findings.append(Finding(DANGER, number, "Hides words with empty quotes"))
        for host in re.findall(r"https?://(?:[^/\s@\"']*@)?([a-z0-9.-]+)", line, re.I):
            if not trusted and not TRUSTED_HOSTS.match(host.lower()):
                findings.append(Finding(REVIEW, number, f"Uses {host.lower()}, check that this is the official source"))

    findings += check_style(text, example)
    result = subprocess.run(["bash", "-n"], input=text.encode(), capture_output=True,
                            env={"PATH": os.environ.get("PATH", ""), "LC_ALL": "C"})
    if result.returncode != 0:
        findings.append(Finding(DANGER, 0, "Has syntax errors, which would make SteamOS updates fail"))
    return sorted(set(findings), key=lambda f: (f.level != DANGER, f.line, f.message))


def scan_file(name, data):
    findings = scan(data, name.startswith(EXAMPLES) and name.endswith(".sh"))
    if name.startswith("tests/"):
        # these only run on test machines, where unusual things are necessary
        findings = [f._replace(level=REVIEW) for f in findings]
    return findings


def check_style(text, example):
    if not example:
        return
    lines = [line.strip() for line in text.split("\n")]
    header = re.match(r"(?:#!.*\n)?\s*((?:#.*\n?)*)", text).group(1)
    missing = [f for f in FIELDS if not re.search(rf"(?m)^# {f}: *\S", header)]
    if missing:
        yield Finding(REVIEW, 0, "Has no " + ", ".join(missing) + (" field" if len(missing) == 1 else " fields"))
    code = [line for line in lines if line and not line.startswith("#")]
    comments = [line for line in lines if line.startswith("#")]
    explained = len(comments) - len(header.strip().split("\n")) - text.startswith("#!")
    if len(code) > 10 and explained * 12 < len(code):
        yield Finding(REVIEW, 0, "Has few comments, which makes it hard to follow")


def report(results):
    """Describes findings as Markdown. Does not repeat any untrusted text."""
    dangerous = any(f.level == DANGER for findings in results.values() for f in findings)
    count = sum(len(findings) for findings in results.values())
    lines = [MARKER, "### Automatic script scan", ""]
    if dangerous:
        lines.append("**Danger: Found things that are dangerous or not acceptable.** Do not run this.")
    elif count:
        lines.append("**Check: Found things that a human has to check.**")
    else:
        lines.append("**No obvious problems found.**")
    for name, findings in results.items():
        if findings:
            lines += ["", f"**{clean_name(name)}**", ""]
        for f in findings[:40]:
            where = f"line {f.line}: " if f.line else ""
            lines.append(f"- **{'Danger' if f.level == DANGER else 'Check'}:** {where}{f.message}")
        if len(findings) > 40:
            lines.append(f"- and {len(findings) - 40} more")
    lines += ["", "This only looks for obvious problems and can be wrong in both directions. **It does not mean that a script "
              "is safe or that SteamOS still starts.** Read it first, and test it in a virtual machine: "
              "`tests/vm/vm.py script FILE`"]
    return "\n".join(lines)[:60000], dangerous


def clean_name(name):
    return "`" + re.sub(r"[^\w./ -]", "?", name)[:200] + "`"


def is_shell(name, data):
    return bool(re.search(r"\.(?:ba)?sh(?:\.in)?$", name) or re.match(rb"#!.*\b(?:ba|da|z|k)?sh\b", data))


# GitHub

def api(path, *args, data=None):
    command = ["gh", "api", path, *args]
    if data is not None:
        command += ["--input", "-"]
    out = subprocess.run(command, input=json.dumps(data) if data is not None else None,
                         stdout=subprocess.PIPE, check=True, text=True).stdout
    return json.loads(out) if out.strip() else None


def scan_pull_request(repo, number):
    results = {}
    pages = api(f"repos/{repo}/pulls/{number}/files?per_page=100", "--paginate", "--slurp")
    for item in (item for page in pages for item in page):
        name = item["filename"]
        if item["status"] == "removed":
            continue
        findings = []
        if name.startswith(".github/") or name in ("tools/install.sh", "tools/publish.sh", "tools/package.sh", "tools/launcher.sh", "tools/scan-scripts.py"):
            findings.append(Finding(REVIEW, 0, "Affects how this project is checked, published or installed"))
        # only downloaded as data, nothing of the pull request gets checked out
        blob = api(f"repos/{repo}/git/blobs/{item['sha']}") if item.get("sha") else {"content": ""}
        data = base64.b64decode(blob["content"])
        if is_shell(name, data) or name.startswith(EXAMPLES):
            findings += scan_file(name, data)
        elif b"\0" in data:
            findings.append(Finding(REVIEW, 0, "Is a binary file"))
        if findings or is_shell(name, data):
            results[name] = findings
    return results


def script_from_issue(body):
    """Returns the content of the script field of the submission form."""
    body = (body or "").replace("\r\n", "\n")
    match = re.search(r"(?ms)^### Script\n(.*)^### Tested on$", body) or re.search(r"(?ms)^### Script\n(.*)\Z", body)
    if not match:
        return None
    text = match.group(1).strip()
    if text in ("", "_No response_"):
        return None
    text = re.sub(r"\A```+\w*\n", "", text)
    text = re.sub(r"\n?```+\Z", "", text)
    return text + "\n" if text.strip() else None


def comment(repo, number, text):
    """Creates a comment, or updates the one from an earlier scan."""
    pages = api(f"repos/{repo}/issues/{number}/comments?per_page=100", "--paginate", "--slurp")
    for item in (item for page in pages for item in page):
        if item["user"]["login"] == "github-actions[bot]" and item["body"].startswith(MARKER):
            api(f"repos/{repo}/issues/comments/{item['id']}", "-X", "PATCH", data={"body": text})
            return
    api(f"repos/{repo}/issues/{number}/comments", data={"body": text})


def github():
    with open(os.environ["GITHUB_EVENT_PATH"], encoding="utf-8") as f:
        event = json.load(f)
    repo = os.environ["GITHUB_REPOSITORY"]
    if "pull_request" in event:
        number = event["pull_request"]["number"]
        results = scan_pull_request(repo, number)
    else:
        number = event["issue"]["number"]
        script = script_from_issue(event["issue"]["body"])
        results = {} if script is None else {"Script": scan(script.encode("utf-8", "replace"), True)}
    if not results:
        print("There are no scripts to scan.")
        return 0
    text, dangerous = report(results)
    print(text)
    comment(repo, number, text)
    return 1 if dangerous else 0


def main():
    if sys.argv[1:] == ["--github"]:
        return github()
    if len(sys.argv) < 2 or sys.argv[1].startswith("-"):
        print(__doc__)
        return 2
    results = {}
    for name in sys.argv[1:]:
        with open(name, "rb") as f:
            results[name] = scan_file(os.path.normpath(name), f.read())
    text, dangerous = report(results)
    print(text.replace(MARKER + "\n", ""))
    return 1 if dangerous else 0


if __name__ == "__main__":
    sys.exit(main())
