#!/bin/bash
# Build Fedora's own CRIU source twice in the machine: as it is, and with the window option always set.
# Ends with "CRIU BUILT". Needs the network once.
set -eu
cd /root; exec > build-criu.log 2>&1; trap 'echo "^EXIT $?"' EXIT
dnf -y install rpm-build 'dnf-command(builddep)' >/dev/null; rm -rf srpm; mkdir srpm; cd srpm
dnf download --source criu; dnf -y builddep --allowerasing ./criu-*.src.rpm >/dev/null
rpm -i --define "_topdir /root/srpm" ./criu-*.src.rpm; tar xf SOURCES/v*.tar.gz -C . 2>/dev/null || tar xf SOURCES/criu*.tar.gz -C .
d=$(find . -maxdepth 1 -type d -name 'criu-*' | head -1); cp "$d/soccr/soccr.c" soccr.orig
python3 -I - "$d/soccr/soccr.c" <<'P'
import sys
p = sys.argv[1]; s = open(p).read(); a = s.index("Restoring TCP options"); i = s.index("\tif (data->opt_mask & TCPI_OPT_WSCALE) {\n", a); j = s.index("\t}\n", i)
body = s[i:j].split("\n", 1)[1].replace("\n\t\t", "\n\t"); body = body[1:]
note = "\t/*\n\t * Also when the peer does not scale its window: a socket in repair mode keeps\n\t * the scale it chose in connect() and would announce a tiny window to that peer.\n\t */\n"
open(p, "w").write(s[:i] + note + body + s[j + 3:])
P
diff -u --label a/soccr/soccr.c --label b/soccr/soccr.c soccr.orig "$d/soccr/soccr.c" > /root/criu-window.patch || true
cd "$d"; make -j"$(nproc)" criu; cp criu/criu /root/criu-fixed; echo "CRIU BUILT"
