#!/bin/bash
# Put the images on the third disk, and mount it on every start, also in the kernel after the jump.
set -e
mkfs.ext4 -q -F -E lazy_itable_init=0,lazy_journal_init=0 -L img /dev/vdc; mkdir -p /img
grep -q LABEL=img /etc/fstab || echo 'LABEL=img /img ext4 defaults 0 0' >> /etc/fstab
systemctl daemon-reload; mount /img; df -h /img | tail -1; python3 -I /root/probe.py /img
