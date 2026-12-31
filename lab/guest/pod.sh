#!/bin/bash
# Start a fresh pod stand-in. usage: pod.sh <port> <MiB> <private|shared>
# Finds the old one by who owns the port, not by command text: "pkill -f holder.py" once killed the shell that ran it.
set -u
old=$(ss -ltnpH "sport = :$1" | grep -o 'pid=[0-9]*' | cut -d= -f2 | sort -u)
for p in $old $(pgrep -x -f "python3 -I holder.py $1 .*"); do kill -9 "$p" 2>/dev/null; done
for i in $(seq 1 50); do ss -ltnH "sport = :$1" | grep -q . || break; sleep .1; done
cd /root || exit 1; : > holder.log
setsid python3 -I holder.py "$1" "$2" "$3" </dev/null >holder.log 2>&1 &
for i in $(seq 1 900); do grep -q ready /root/holder.log && break; sleep .2; done
cat /root/holder.log; grep -q ready /root/holder.log
