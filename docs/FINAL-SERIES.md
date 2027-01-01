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

## Added while the runs were going, before any result was read

1 January 2027, 10:56 (05:56 UTC). All eight jobs of [run 53095835727](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53095835727) were still running, and only their state had been looked at. Nothing above this line was changed.

**Why.** A review of the stored runs found a pattern that the list above leaves out. Of the 13 good x86 swaps under load before this series, 8 came right after a change *without* load, and all 8 were slow: an open connection waited 44 to 88 s. The other 5 were the first run on a fresh machine or came after another swap under load, and all 5 were fast: 20 to 30 s. In the list above, no swap under load follows a change without load. So the series could show the swap better than it is. The cause is not known. All 8 slow ones also started from kernel 7.3.11, so that is a second possible cause.

**A second group, on the same commit.** The branch `final-9f3f9d8` points to the measured version, so the code is exactly the same. Three machines:

9. `reboot kexec swap busy busy-reboot busy-kexec swap busy busy-reboot busy-kexec`
10. `kexec busy busy-reboot busy-kexec swap swap busy busy-reboot busy-kexec`
11. `swap busy reboot busy reboot kexec busy busy-reboot`

That is 7 swaps under load right after a change without load, 3 of them from kernel 7.2.11 and 4 from 7.3.11, with 5 reboots and 4 `kexec` under load on the same machines. Also 5 swaps, 3 reboots and 3 `kexec` without load, in another order than above.

All rows of both groups go into the main tables. Swaps under load get two rows there: those right after a change without load, and the others.

**What the sentences may say.** The rules above left choices open. These hold for both groups together:

- **Which number:** the time for which a new client was refused, the longest single one of a run. It is taken from every run, good or bad. A run that never came back counts as slower than all others.
- **Which runs are compared:** loaded with loaded, unloaded with unloaded.
- **"Quicker than a reboot"** only if the slowest swap is below the quickest reboot. **"Often quicker"** if more than half of the swaps are below the quickest reboot. Otherwise **"not quicker"**. The same for `kexec`.
- **Under load** each of the two rows gets its own word. Where there is room for one sentence only, it is the word of the slower row.
- **"The pods live on"** now counts all 32 swaps. A swap that is bad only because a client waited longer than 90 s is named apart from one that lost a pod. That limit holds for swaps only, so it can make a swap bad and never a reboot.
- **A failed swap** is not "about as much as a reboot" in general. Its cost is given case by case, with the times: after a power cut, after a kill during the restore, after a container that could not be restored, and after an end before the jump. The clock of these runs starts at the failure, so the swap before it comes on top. After a kill before the jump the lab starts k3s again, as a person would have to.
- **A job that ends early** because of this lab's own time limit, or because a machine hangs, counts as a bad run with its cause.

**One correction.** "They end with the old kernel in all three ways" is too short. A reboot and `systemctl kexec` stop the eight programs at the start of the shutdown, as any shutdown does. A swap does not stop them, so they write until the machine is frozen. This comes from reading the scripts and systemd's manual, it was not measured.

## A third group: ten power cuts that never started

1 January 2027, 12:00 (07:00 UTC). Written **after** the results of both groups above had been read, and before any of these runs was started.

**What happened.** Machine 6, with the power cuts before the jump, was ended by our own limit of 75 minutes. By then one cut was good (`check`), six were bad, a seventh was under way (`hold`), and ten had never started. Nothing hung. The first cut came 8 s after the tool had been put on the machine. After it all nine pods were there and ready, and Postgres took thousands of writes. But `kernel-swap swap` did not start any more: its first line, `step check`, is in none of the later consoles. And the two units that `kernel-swap prepare` enables did not start at the next boot. So each later "cut" waited in vain for a swap, for about 11 minutes.

**What we think is behind it,** and have not shown yet: the cut took away what was not safe on the disk. That would be a fault of the lab, which copies the program without a `sync`, and a fault of the tool, whose `prepare` makes its files safe but not the links that enable the units.

**The seven runs stay in the tables as bad,** the one under way too. The cuts below do not replace them, they stand beside them.

**The runs,** on the same commit, branch `final-9f3f9d8`:

12. `reboot` and then cut at `reread facts save seal jump early-hold boot-hold read-plan mark-used modules`. These are the ten that never started.
13. `reboot` and then cut at `note weights images load begin-work stop-k3s hold`. These are the seven once more.

The reboot in front shuts the machine down in order, so the program and the units are safe on the disk. Both reboots count in the main table like all others, whatever they show. The rules above stay as they are.

**A probe for the cause,** not part of the series: the branch `probe-prepare` has the same tool and one more script, [prepcut.sh](https://github.com/abd-ulbasit/kernel-swap/blob/probe-prepare/lab/k3s/prepcut.sh). It installs the tool as the lab does and cuts the power 8 s later, five times as it is and three times with a `sync` after it. If nothing is lost in the first five, the cause stays a guess, and will be called so.

## Afterwards

Added on 1 January 2027 after all runs were in. Nothing above was changed.

- **The third group:** both reboots and all 17 cuts are good. They are in the tables. So are the seven bad rows, which stay bad.
- **Something did change before all runs were in,** against the second sentence of this page: the script that makes the tables ([table.py](../lab/table.py)) and the one that takes over the raw files ([import.py](../lab/k3s/import.py)). The first now shows the seconds of bad runs too, gives swaps under load two rows and forms the words by the rules above. The second refuses a run without a row. The tool, the scripts that measure and the judges are those of `9f3f9d8`.
- **The probe:** the cause is no guess any more, something was lost in the first try. But from its second try on the machine could not be reached, so the three tries with a `sync` say nothing. More probes followed. They show [how often the tool is lost](FINDINGS.md#a-power-cut-right-after-prepare) and [why a machine did not start again](FINDINGS.md#after-a-power-cut-btrfs-may-refuse-the-root-disk).
