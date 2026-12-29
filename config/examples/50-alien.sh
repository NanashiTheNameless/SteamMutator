#!/bin/bash

#
# Description: Adapt SteamOS to hardware other than the Steam Deck.
# Category: Hardware
# Architectures: x86_64
# Requires: 00-pacman.sh
# Conflicts: none
# Settings: GRUB_REMOVE_FBCON_ROTATE
# Network: yes
# Tested: SteamOS 3.8.14
# Notes:
#   - Replaces the firmware package with the generic one, removes kernel
#     parameters meant for the Deck, and installs guest tools in virtual
#     machines. It leaves a Steam Deck unchanged.
#   - Has to run after any script that reinstalls gamescope.
#   - 90-grub.sh runs later and replaces the changes to /etc/default/grub with
#     your current settings.
# Author: Carl Kittelberger <icedream@icedream.pw>
# Modified by: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

##############################################################################
# Variables you can set in /etc/default/steammutator

# Whether to remove the kernel command line parameter to rotate the screen
# 0=no (default), 1=yes
: "${GRUB_REMOVE_FBCON_ROTATE:=0}"

##############################################################################
# Variables set by PCI hardware detection code below

# Whether we got the GPU of a Deck, which is Van Gogh (LCD) or Sephiroth (OLED).
# This is important for graphics to initialize properly on boot on anything else.
# 0=install linux-firmware, 1=keep linux-firmware-neptune
deck_gpu=1

# Whether we got a VirtIO GPU.
# 0=do nothing, 1=install qemu-guest-agent and spice-vdagent
# TODO - make a separate flag variable for detecting guest agent socket
virtio_gpu=0

# Whether we got a VMware GPU.
# 0=do nothing, 1=install open-vm-tools
vmware=0

# Whether we got a Virtualbox GPU.
# 0=do nothing, 1=install virtualbox-guest-utils
virtualbox=0

# This code detects hardware based on PCI IDs and sets respective variables.
#
# To get an overview of PCI devices line by line, use `lspci` and then add `-n` flag to get the hex values.
#
# For example, if we run `lspci` on the LCD Deck we can see this:
#
#   04:00.0 VGA compatible controller: Advanced Micro Devices, Inc. [AMD/ATI] VanGogh (rev ae)
#
# That is the Deck's GPU! Running `lspci -n | grep 04:00.0` then gives us:
#
#   04:00.0 0300: 1002:163f (rev ae)
#
# 1002 is the vendor ID and 163f is the device ID. We put this together to 1002:163f for this script's filtering mechanism.
while read -ra dev
do
    dev=("${dev[@]//\"/}")
    slot="${dev[0]}"
    class="${dev[1]}"
    vendor="${dev[2]}"
    device="${dev[3]}"
    case "$class:$vendor:$device" in
    0300:*)
        case "$vendor:$device" in
        1002:163f|1002:1435)
            # Deck's AMD Van Gogh (LCD) or Sephiroth (OLED) GPU
            deck_gpu=1
            ;;
        15ad:0405)
            # VMware GPU
            deck_gpu=0
            vmware=1
            ;;
        1af4:1050)
            # QEMU/VirtIO GPU
            deck_gpu=0
            virtio_gpu=1
            ;;
        # ????:????)
        #     # TODO - VirtualBox GPU. Leaving this as an exercise to whoever wants to do this. :-)
        #     deck_gpu=0
        #     virtualbox=1
        #     ;;
        *)
            # some other GPU, definitely install linux-firmware
            deck_gpu=0
            ;;
        esac
        ;;
    esac
done < <(lspci -nmm)

# For non-Decks, replace linux-firmware-neptune with linux-firmware
# (`yes y` confirms the conflict replacement prompt to nuke linux-firmware-neptune)
if [ "$deck_gpu" -eq 0 ]
then
    echo "This is a non-Deck GPU, replacing linux-firmware-neptune with linux-firmware…" >&2

    yes y | run --write pacman -S linux-firmware

    # Remove specific Linux kernel parameters that older SteamOS versions set for
    # the Deck hardware
    # (sed pattern \?\+ just gets rid of extra space character if one exists)
    run --write sed -i \
        -e 's,amdgpu.gttsize=8128 \?\+,,g' \
        -e 's,spi_amd.speed_dev=1 \?\+,,g' \
        /etc/default/grub \
        /etc/default/grub-legacy \
        /etc/default/grub-steamos

    if [ "${GRUB_REMOVE_FBCON_ROTATE}" -ne 0 ]
    then
        echo "Removing fbcon=rotate:1 as configured" >&2
        run --write sed -i \
            -e 's,fbcon=rotate:1 \?\+,,g' \
            /etc/default/grub \
            /etc/default/grub-legacy \
            /etc/default/grub-steamos
    fi

    run --write update-grub

    # Fix Steam's Deck UI not stretching to whole resolution on external HDMI
    # NOTE - this has to be after reinstalling gamescope, otherwise this gets overwritten
    # Newer SteamOS versions do not have this flag anymore.
    if run grep -qs '"-steamos3" ' /usr/bin/gamescope-session
    then
        run --write sed -i 's,"-steamos3" ,,' /usr/bin/gamescope-session
    fi
else
    echo "Skipping linux-firmware-neptune package replacement, we seem to have a Deck GPU." >&2
fi

if [ "$vmware" -ne 0 ]
then
    # Install open-vm-tools for VMware
    echo "We are running in VMware, installing open-vm-tools…" >&2
    run --write pacman -S --noconfirm open-vm-tools

elif [ "$virtio_gpu" -ne 0 ]
then
    # Install qemu-guest-agent and spice-vdagent
    echo "We are running on a VirtIO GPU, assuming QEMU, installing qemu-guest-agent and spice-vdagent…" >&2
    run --write pacman -S --noconfirm qemu-guest-agent spice-vdagent

    run --write systemctl enable qemu-guest-agent.service

elif [ "$virtualbox" -ne 0 ]
then
    # Install virtualbox-guest-utils for VirtualBox
    # TODO - this is untested so far
    echo "We are running in VirtualBox, installing virtualbox-guest-utils…" >&2
    run --write pacman -S --noconfirm virtualbox-guest-utils
    run --write systemctl enable vboxservice.service

    # replicate the Deck's original screen resolution
    run --write VBoxManage setextradata "Arch Linux" "CustomVideoMode1" "1280x800x24"
else
    echo "Skipping specific hardware package installation." >&2
fi
