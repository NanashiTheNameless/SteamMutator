#!/bin/bash

#
# Description: Make the root file system writable after every SteamOS update.
#   Changes you make by hand are still lost on the next update.
# Category: System
# Architectures: x86_64 aarch64
# Requires: none
# Conflicts: none
# Network: no
# Tested: SteamOS 3.8.14
# Notes:
#   - Only use this if you want to modify the system by hand. Other scripts do
#     not need it, since they lift the protection temporarily through `run
#     --write`.
# Author: NamelessNanashi <https://github.com/NanashiTheNameless/SteamMutator>
#

set_readonly disable
