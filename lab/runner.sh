#!/bin/bash
# Prepares a GitHub runner: lets this user open /dev/kvm, installs QEMU, and prints what the machine has.
set -eu
echo 'KERNEL=="kvm", GROUP="kvm", MODE="0666", OPTIONS+="static_node=kvm"' | sudo tee /etc/udev/rules.d/99-kvm.rules >/dev/null
sudo udevadm control --reload-rules; sudo udevadm trigger --name-match=kvm; sleep 1
test -w /dev/kvm || { echo "no KVM on this runner"; exit 1; }
sudo apt-get update -q >/dev/null; sudo apt-get install -y -q qemu-system-x86 qemu-utils genisoimage dnsmasq-base >/dev/null
# A network card for the machine, with the runner's own TCP as the client. Used with NET=tap.
sudo ip tuntap add dev lab0 mode tap user "$USER"; sudo ip addr add 192.168.127.1/24 dev lab0; sudo ip link set lab0 up; sudo sysctl -qw net.ipv4.ip_forward=1
sudo iptables -t nat -A POSTROUTING -s 192.168.127.0/24 ! -o lab0 -j MASQUERADE; sudo iptables -I FORWARD -i lab0 -j ACCEPT; sudo iptables -I FORWARD -o lab0 -j ACCEPT
sudo dnsmasq --interface=lab0 --bind-interfaces --except-interface=lo --dhcp-range=192.168.127.2,192.168.127.2,12h
# FASTDISK=<bytes per second>: a disk in this runner's memory with a fixed speed. The runner's own disk is fast for a moment and
# then slows down, so it cannot answer "how long would it take on a disk that does 1 GB/s".
if [ -n "${FASTDISK:-}" ]; then sudo mkdir -p /mnt/ram; sudo mount -t tmpfs -o "size=6500M,uid=$(id -u)" tmpfs /mnt/ram; truncate -s 6200M /mnt/ram/img.raw
  echo "VMARGS=-drive if=virtio,file=/mnt/ram/img.raw,format=raw,cache=writeback,throttling.bps-read=$FASTDISK,throttling.bps-write=$FASTDISK" >> "$GITHUB_ENV"; echo IMGDIR=/img >> "$GITHUB_ENV"; fi
qemu-system-x86_64 --version | head -1; lscpu | grep -E 'Model name|^CPU\(s\)|Virtual'; free -m; df -h .
