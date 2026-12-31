#!/bin/bash
# Boot units: block the test port before the network comes up, then restore.
set -e
cat > /root/hold.nft <<'N'
table inet hold {
 chain i { type filter hook prerouting priority -400; policy accept; tcp dport { 7300 } drop; }
 chain o { type filter hook postrouting priority 400; policy accept; tcp sport { 7300 } drop; }
}
N
cat > /etc/systemd/system/swap-hold.service <<'U'
[Unit]
DefaultDependencies=no
Before=network-pre.target
Wants=network-pre.target
ConditionPathExists=/root/swap.pending
[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/usr/sbin/nft -f /root/hold.nft
[Install]
WantedBy=sysinit.target
U
# Restore as soon as the disk is there. The network manager waits for it, so nobody else touches the address meanwhile.
cat > /etc/systemd/system/swap-back.service <<'U'
[Unit]
DefaultDependencies=no
After=local-fs.target systemd-tmpfiles-setup.service swap-hold.service systemd-udev-trigger.service
Before=NetworkManager.service
RequiresMountsFor=/img
ConditionPathExists=/root/swap.pending
[Service]
Type=oneshot
KillMode=none
TimeoutStartSec=600
ExecStart=/bin/bash /root/back.sh
[Install]
WantedBy=sysinit.target
U
nft -c -f /root/hold.nft; systemctl daemon-reload; rm -f /etc/systemd/system/multi-user.target.wants/swap-back.service; systemctl enable -q swap-hold swap-back; echo units-ok
