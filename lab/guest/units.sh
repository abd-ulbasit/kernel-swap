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
cat > /etc/systemd/system/swap-back.service <<'U'
[Unit]
Wants=network.target
After=network.target NetworkManager.service
ConditionPathExists=/root/swap.pending
[Service]
Type=oneshot
KillMode=none
TimeoutStartSec=600
ExecStart=/bin/bash /root/back.sh
[Install]
WantedBy=multi-user.target
U
nft -c -f /root/hold.nft; systemctl daemon-reload; systemctl enable -q swap-hold swap-back; echo units-ok
