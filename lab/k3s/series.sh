#!/bin/bash
# Runs a series on one node, in order, and goes on after a bad run. Exit 1 if one was bad.
# usage: series.sh <run>...   a run is: reboot | kexec | swap | swap*10 | busy | busy-reboot | busy-kexec | use | odd | odd:<name> | plain | kill:<step> | kill:<step>:<delay s> | fail:<step> | full:<step> | cut:<step> | cut:<step>:<delay s> | cut:wrote-<nudge|mark-done>
# busy: a swap while other programs keep the disk of the node busy. busy-reboot, busy-kexec: the same load, for comparison. plain: a bare "kexec -e" on a busy disk, see plain.sh.
# use: no swap, but people use the pods that the swap before restored, see lab/guest/use.sh. It restarts two of them.
# odd: a swap with pods that keep something unusual, see odd.sh.
# kill: the program is killed before the jump, see run.sh. cut: the power goes, or with cut:killed-<step> the program is killed after the jump, see cut.sh.
# cut:wrote-<step>: the tool stands still at the step, the database moves on while the images are still on disk, then the power goes.
# prepcut:<version>:<now|later|again>: no swap, but power cuts right after "prepare", on a machine that never had the tool, see prepcut.sh. Alone in its series. The version is "this" or the name of a branch.
# dead:<version>:<seal|jump> | slow:<version>:<seal|jump>: a swap whose own disk stops answering at that step, or nearly does, see dead.sh. Like prepcut, the version also says which tool the machine gets, so all runs of a series need the same one.
# fail:<step> and cut:failed-<step>: CRIU is killed in that step, so one pod cannot be saved or restored. full:<step>: the disk is full, and CRIU fails by itself.
# Rows go to out/k3s.csv and out/cuts.csv, raw files to out/raw-k3s and out/raw-cuts. For cuts see ARGS in cut.sh.
set -u; H=$(cd "$(dirname "$0")" && pwd); O=${OUT:-$PWD/out}; mkdir -p "$O"; bad=0; todo=()
for x in "$@"; do
  case $x in
    reboot|kexec|swap|busy|busy-reboot|busy-kexec|use|odd|plain) todo+=("$x");;
    swap\*[1-9]|swap\*[1-9][0-9]) for ((n=${x#*\*}; n>0; n--)); do todo+=(swap); done;;
    cut:wrote-nudge|cut:wrote-nudge:*|cut:wrote-mark-done|cut:wrote-mark-done:*) todo+=("$x");;
    cut:wrote*) echo "unknown run '$x': only nudge or mark-done lie between open and delete" >&2; exit 2;;
    prepcut:[a-z]*:now|prepcut:[a-z]*:later|prepcut:[a-z]*:again) todo+=("$x");;
    dead:[a-z]*:seal|dead:[a-z]*:jump|slow:[a-z]*:seal|slow:[a-z]*:jump) todo+=("$x");;
    kill:[a-z]*|fail:[a-z]*|full:[a-z]*|odd:[a-z]*|cut:[a-z]*) todo+=("$x");;
    *) echo "unknown run '$x'" >&2; exit 2;;
  esac
done
# The workflow builds the tool of the version that the first run names. Another one later would be written down with the wrong name.
v=$(printf '%s\n' "${todo[@]}" | awk -F: '/^(prepcut|dead|slow):/ { print "version", $2; next } { print "none" }' | sort -u)
[[ $v != *version* || $(wc -l <<< "$v") -eq 1 ]] || { echo "runs of several versions in one series: $*" >&2; exit 2; }
for x in "${todo[@]}"; do
  case $x in
    cut:*) IFS=: read -r _ step delay <<< "$x"; RAW=$O/raw-cuts CSV=$O/cuts.csv "${CUT:-$H/cut.sh}" "$step" "${delay:-0}" || bad=1;;
    prepcut:*) IFS=: read -r _ version first <<< "$x"; "${PREPCUT:-$H/prepcut.sh}" "$version" "$first" || bad=1;;
    dead:*|slow:*) IFS=: read -r what version step <<< "$x"; RAW=$O/raw-dead CSV=$O/dead.csv "${DEAD:-$H/dead.sh}" "$version" "$step" "$what" || bad=1;;
    use) mkdir -p "$O/raw-use"; f=$O/raw-use/$(find "$O/raw-use" -type f | wc -l | tr -d " ").txt; "${VM:-$H/../vm.sh}" ssh "bash /root/use.sh" 2>&1 | tee "$f"; [ "${PIPESTATUS[0]}" = 0 ] || bad=1;;
    odd*) mkdir -p "$O/raw-odd"; f=$O/raw-odd/$(find "$O/raw-odd" -type f | wc -l | tr -d " ").txt; name=${x#odd}; "${ODD:-$H/odd.sh}" "${name#:}" 2>&1 | tee "$f"; [ "${PIPESTATUS[0]}" = 0 ] || bad=1;;
    plain) RAW=$O/raw-plain CSV=$O/plain.csv "$H/plain.sh" || bad=1;;
    *) RAW=$O/raw-k3s CSV=$O/k3s.csv "${RUN:-$H/run.sh}" "$x" || bad=1;;
  esac
done
for f in "$O"/k3s.csv "$O"/cuts.csv "$O"/plain.csv "$O"/dead.csv; do [ -f "$f" ] && cat "$f"; done; exit $bad
