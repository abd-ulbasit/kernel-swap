#!/bin/bash
# runs inside the throwaway machine: tools, the second kernel, and settings the swap needs
set -eux
setenforce 0 || true; sed -i 's/^SELINUX=.*/SELINUX=permissive/' /etc/selinux/config
printf 'max_parallel_downloads=10\nfastestmirror=True\n' >> /etc/dnf/dnf.conf
systemctl disable --now firewalld 2>/dev/null || true
A=$(uname -m); OLD=7.2.11-300.fc45.$A; NEW=7.3.11-300.fc45.$A
dnf -y -q install criu kexec-tools nftables python3 jq bc tcpdump tar "kernel-core-7.3.11-300.fc45" "kernel-modules-core-7.3.11-300.fc45" "kernel-modules-7.3.11-300.fc45"
dnf -y -q upgrade --allowerasing criu   # one mirror still offered 4.2.1 next to 4.3.1
touch /etc/cloud/cloud-init.disabled    # its work is done, and it only adds boot time that a real node would not have on every start
grubby --set-default "/boot/vmlinuz-$OLD"
# Few messages: printing thousands of lines to a slow serial port would be counted as pause. To debug a jump, pass
# EXTRA="ignore_loglevel earlycon=pl011,0x9000000" (ARM) or EXTRA="ignore_loglevel earlyprintk=serial,ttyS0,115200" (x86) to once.sh.
case $A in aarch64) con='console=ttyAMA0';; *) con='console=ttyS0';; esac
grubby --update-kernel=ALL --remove-args="quiet rhgb" --args="$con loglevel=4 audit=0"
rpm -q kernel-core criu kexec-tools; ls /boot/vmlinuz-*; grep -E 'KEXEC_HANDOVER|LIVEUPDATE|MEM_SOFT_DIRTY|KEXEC_FILE' "/boot/config-$OLD" "/boot/config-$NEW"; df -h / | tail -1
echo PROVISIONED
