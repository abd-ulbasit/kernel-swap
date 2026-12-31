#!/bin/bash
# The full comparison: unpatched and patched CRIU from the same source, client window scaling off and on.
cd /root; exec > window-all.txt 2>/dev/null
for i in 1 2 3; do for c in plain fixed; do for w in 0 1; do CR=/root/criu-$c bash window.sh $w; done; done; done; echo "^EXIT 0"
