#!/bin/bash
# Can runc save a paused container and leave it paused? The rollback in docs/DESIGN.md depends on it.
# Then: does it go on after a resume (rollback), and can the image still be restored (the other way out)?
set -u
k3s crictl --version >/dev/null 2>&1; B=$(ls -d /var/lib/rancher/k3s/data/*/bin | head -1); R="$B/runc --root /run/pausetest"; W=/root/pausetest
$R delete -f pt 2>/dev/null; rm -rf $W; mkdir -p $W/rootfs/bin $W/rootfs/tmp $W/img; cd $W || exit 1
cp "$B/busybox" rootfs/bin/ && for a in sh sleep; do ln -s busybox rootfs/bin/$a; done
$R spec; jq '.process.terminal=false | .root.readonly=false | .process.args=["/bin/sh","-c","i=0; while :; do i=$((i+1)); echo $i > /tmp/n; sleep .05; done"]' config.json > c && mv c config.json
setsid $R run -d pt </dev/null >${OUT:-/dev/null} 2>&1 || { echo 'RESULT container did not start'; exit 1; }; sleep 1
st() { $R state pt | jq -r '"\(.status) pid \(.pid)"'; }; n() { cat rootfs/tmp/n; }
echo "$($B/runc --version | head -1), $(criu --version | head -1), kernel $(uname -r)"; echo "running:           $(st), counter $(n)"
$R pause pt; a=$(n); echo "paused:            $(st), counter $a"
$R checkpoint --leave-running --image-path $W/img --work-path $W/work pt 2>ck.log; ck=$?; echo "checkpoint exit $ck, image $(du -sk img | cut -f1) kB"
sleep 1; b=$(n); echo "after checkpoint:  $(st), counter $b"
$R resume pt; sleep 1; c=$(n); echo "after resume:      $(st), counter $c"
$R delete -f pt; $R restore -d --image-path $W/img --work-path $W/work2 pt </dev/null >r.log 2>&1; rs=$?; echo "restore exit $rs"; sleep .3; d=$(n); echo "restored:          $(st), counter $d"; [ "$(st | cut -d' ' -f1)" = paused ] && { $R resume pt; sleep .5; echo "resumed:           $(st), counter $(n)"; }
e=$(n)
# The restored counter must go on from the saved value. If it started again it is below, if it is the old process it is above.
if [ $ck = 0 ] && [ "$a" = "$b" ] && [ "$c" -gt "$b" ] && [ $rs = 0 ] && [ "$e" -ge "$a" ] && [ "$e" -lt $((a + 60)) ] && [ "$e" != "$c" ]
then echo "RESULT ok: saved while paused, stayed paused, went on after resume, and the image restores"
else echo "RESULT NOT AS PLANNED: checkpoint $ck, restore $rs, counters $a $b $c $e"; grep -h Error work*/*.log | head -4; fi
$R delete -f pt
