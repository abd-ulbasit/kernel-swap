#!/bin/bash
# Prepares a GitHub runner: lets this user open /dev/kvm, installs QEMU, and prints what the machine has.
set -eu
echo 'KERNEL=="kvm", GROUP="kvm", MODE="0666", OPTIONS+="static_node=kvm"' | sudo tee /etc/udev/rules.d/99-kvm.rules >/dev/null
sudo udevadm control --reload-rules; sudo udevadm trigger --name-match=kvm; sleep 1
test -w /dev/kvm || { echo "no KVM on this runner"; exit 1; }
sudo apt-get update -q >/dev/null; sudo apt-get install -y -q qemu-system-x86 qemu-utils genisoimage >/dev/null
qemu-system-x86_64 --version | head -1; lscpu | grep -E 'Model name|^CPU\(s\)|Virtual'; free -m; df -h .
