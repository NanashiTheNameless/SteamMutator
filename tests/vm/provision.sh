#!/bin/bash

#
# Runs as root in Valve's recovery system inside of the VM. Installs SteamOS to
# the virtual NVMe drive with Valve's own script and prepares it for tests.
#
# Author: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

exec >/dev/ttyS0 2>&1
set -euo pipefail
trap 'echo "steammutator-setup: FAILED"; systemctl poweroff' ERR

disk=/dev/nvme0n1
model="$(cat /sys/class/dmi/id/sys_vendor)"
if [ "$model" != QEMU ] || [ "$(blockdev --getsize64 "$disk")" != "@DISK_SIZE@" ]; then
    echo "Refusing to install to anything but the virtual disk."
    false
fi

# The script wants to update firmware and erase the drive, neither is possible
# in here. It also turns the machine off, which has to wait.
mkdir -p /run/stubs /home/deck/jupiter-bios /home/deck/jupiter-controller-fw
printf '#!/bin/bash\nexit 0\n' | tee \
    /home/deck/jupiter-bios/jupiter-biosupdate \
    /home/deck/jupiter-controller-fw/jupiter-controller-update \
    /run/stubs/systemctl >/dev/null
printf '#!/bin/bash\n[ "$1" = format ]\n' >/run/stubs/nvme
chmod +x /home/deck/jupiter-*/* /run/stubs/*

echo "steammutator-setup: installing"
PATH="/run/stubs:$PATH" NOPROMPT=1 POWEROFF=1 bash /home/deck/tools/repair_device.sh all </dev/null

echo "steammutator-setup: configuring"
mkdir -p /run/target
for partition in "${disk}p6" "${disk}p7"; do
    mount "$partition" /run/target
    etc=/run/target/lib/overlays/etc/upper
    mkdir -p "$etc"/{ssh/sshd_config.d,sudoers.d,sddm.conf.d,systemd/system/multi-user.target.wants,atomic-update.conf.d}
    mkdir -p /run/target/lib/overlays/etc/work
    echo '@SSH_KEY@' >"$etc/ssh/steammutator-test.pub"
    echo 'AuthorizedKeysFile /etc/ssh/steammutator-test.pub' >"$etc/ssh/sshd_config.d/00-steammutator-test.conf"
    ln -sf /usr/lib/systemd/system/sshd.service "$etc/systemd/system/multi-user.target.wants/sshd.service"
    echo 'deck ALL=(ALL) NOPASSWD: ALL' >"$etc/sudoers.d/zz-steammutator-test"
    chmod 440 "$etc/sudoers.d/zz-steammutator-test"
    printf '[Autologin]\nUser=deck\nSession=plasma\n' >"$etc/sddm.conf.d/zz-steammutator-test.conf"
    # hides the original file, its login window would take the focus
    mkdir -p "$etc/xdg/autostart"
    mknod "$etc/xdg/autostart/steam.desktop" c 0 0
    # stay accessible after a real update as well
    printf '/etc/%s\n' ssh/steammutator-test.pub ssh/sshd_config.d/00-steammutator-test.conf \
        sudoers.d/zz-steammutator-test sddm.conf.d/zz-steammutator-test.conf \
        xdg/autostart/steam.desktop >"$etc/atomic-update.conf.d/steammutator-test.conf"
    umount /run/target
done
sync
echo "steammutator-setup: DONE"
systemctl poweroff
