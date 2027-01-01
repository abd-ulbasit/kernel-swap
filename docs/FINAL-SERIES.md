# The final series

Written before the first of these runs was started. The version is the commit that holds this file. Nothing in the tool, the lab or the judge changes until all runs are in.

**Every run that ends goes into the main tables** of [RESULTS.md](RESULTS.md) and the [README](../README.md), good or bad. No run is repeated because its result is bad. If GitHub's machine itself stops a job, the runs that are missing are made again, and both are named.

## The runs

All on x86, on GitHub's free runners, with [this workflow](../.github/workflows/k3s.yml) and 500 MiB in the memory pod. Eight machines:

1. `swap*10`
2. `reboot kexec swap reboot kexec swap reboot kexec swap`
3. `reboot kexec swap reboot kexec swap use odd odd:talk odd:lock`
4. `busy busy-reboot busy-kexec busy busy-reboot busy-kexec busy busy-reboot busy-kexec`
5. `busy busy-reboot busy-kexec busy busy-reboot busy-kexec kill:save:0.3 kill:hold fail:save full:facts full:seal`
6. cut at `check note weights images load begin-work stop-k3s hold reread facts save seal jump early-hold boot-hold read-plan mark-used modules`
7. cut at `settings state flannel mounts tmpfs binds network forwarding iptables conntrack sandboxes pod-settings containers cgroups wake compare end-work`
8. cut at `wait-address open nudge mark-done delete record close-pipes discard after wrote-mark-done wrote-mark-done wrote-nudge killed-mounts killed-containers killed-wake killed-compare failed-containers`

| Kind | Runs |
|---|---|
| swap | 15 |
| normal reboot | 5 |
| `kexec`, nothing saved | 5 |
| swap, reboot and `kexec` while eight programs write to the disk | 5 each |
| ends before the jump on purpose: the tool is killed, a pod cannot be saved, the disk is full | 5 |
| power cut: once at each of the 43 steps of a good swap, once after it, three times after the database wrote on | 47 |
| the tool or CRIU is killed during the restore | 5 |

What each word does is written at the top of [series.sh](../lab/k3s/series.sh), [run.sh](../lab/k3s/run.sh) and [cut.sh](../lab/k3s/cut.sh). `use`, `odd`, `odd:talk` and `odd:lock` are not in this table. They have raw files and no row.

## What a good series is

A single run is good if [judge.py](../lab/k3s/judge.py) or [cutjudge.py](../lab/k3s/cutjudge.py) says so. For the whole series this was decided before it began:

- **"The pods live on"** may stand without a number beside it only if all 20 swaps are good, with load and without. One bad swap is enough to write "in so many of 20", with its cause.
- **"A failed swap costs about as much as a reboot"** holds only if no cut and no kill loses a row that the database had confirmed, no memory from before the cut comes back, and the node is whole again without help. One such loss makes the sentence false. A run that is bad for another reason is counted and explained.
- **"Quicker than a reboot"** is said only if the slowest swap refused new clients for a shorter time than the quickest reboot of this series. If the two ranges overlap, both are given and the word is "often" or "not".
- **A busy disk:** whatever the README and the report say about it follows from the 15 runs under load, by the same rule, whatever they show. Until now only the swap had been measured under load, and it was held against a reboot without. The eight programs belong to the machine and not to a pod. They end with the old kernel in all three ways, so the disk is free while the pods start. The judge checks that they wrote before and not after.

## Not in it

ARM: its numbers are of earlier versions and stay in a table of their own. Real hardware, more than one node, and a longer time than two minutes after a swap were never tested.
