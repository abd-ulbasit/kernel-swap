# The final series

Written before the first of these runs was started. The version is the commit that holds this file. Nothing in the tool, the lab or the judge changes until all runs are in.

Every run that ends goes into the main tables of [RESULTS.md](RESULTS.md) and into the [README](../README.md), good or bad. A run that a fault of GitHub's machine stops is named there too. No run is repeated because its result is bad.

All on x86, on GitHub's free runners, [this workflow](../.github/workflows/k3s.yml), 500 MiB in the memory pod, eight machines:

1. `swap*10`
2. `reboot kexec swap reboot kexec swap reboot kexec swap`
3. `reboot kexec swap reboot kexec swap use odd odd:talk odd:lock`
4. `busy busy busy busy busy kill:save kill:hold fail:save full:facts full:seal`
5. cut at `check note weights images load begin-work stop-k3s hold reread facts save seal jump`
6. cut at `early-hold boot-hold read-plan mark-used modules settings state flannel mounts tmpfs binds network forwarding`
7. cut at `iptables conntrack sandboxes pod-settings containers cgroups wake compare end-work wait-address open nudge mark-done`
8. cut at `delete record close-pipes discard after wrote-mark-done wrote-mark-done wrote-nudge killed-mounts killed-containers killed-wake killed-compare failed-containers`

So 15 swaps, 5 reboots, 5 kexecs, 5 swaps under load, 5 runs that fail on purpose before the jump, 47 cuts of the power at every step of the tool and after the end, and 5 kills during the restore. What each word does is written at the top of [series.sh](../lab/k3s/series.sh).

Not in it: ARM. Its numbers are of earlier versions and stay in a table of their own.
