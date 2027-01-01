# Repair 1: plan and bars

Written before the runs it describes. The numbers of the version [`9f3f9d8`](FINAL-SERIES.md) stay as they are. What is measured here belongs to the repaired version on the branch `repair-1` and gets its own table. The faults are in [KNOWN-FAULTS.md](KNOWN-FAULTS.md).

Every run that ends is counted, good or bad. No run is made again because its result is bad. If GitHub's machine itself stops a job, the run is made again and both are named.

## Part 1: power cuts right after `prepare`

**The question.** `prepare` said that it ended well, and then the power went. Is all that it wrote still there?

**What is compared.** The old version `9f3f9d8` and the repaired one, in one run, each on fresh machines that never had the tool. The first cut of a machine was the bad one before, so the number of fresh machines counts and not only the number of cuts.

| Version | First cut | Machines |
|---|---|---|
| old | 8 s after `prepare` | 2 |
| old | at once | 1 |
| old | at once, after a second `prepare` | 1 |
| repaired | 8 s after `prepare` | 4 |
| repaired | at once | 4 |
| repaired | at once, after a second `prepare` | 2 |

Each machine is cut 12 times, and the three kinds follow in turn. That makes 48 cuts of the old version and 120 of the repaired one.

- **At once:** the machine is killed as soon as its word that `prepare` ended well has arrived outside, within a second.
- **At once, after a second `prepare`:** the first `prepare` cannot run `sync`, so it is like one that was stopped just before it. The second one finds all in place. It has to make it safe too, and not return at once.

Before each cut the tool is taken away, and the machine rests until it has been up for two minutes. A machine that has just started writes a lot by itself, and that can make the tool's files safe by chance. The lab copies the program to `/usr/local/bin` and runs `sync` **before** `prepare` starts.

**What is looked at.** The program lists every folder, file, link and content in the places where `prepare` writes, and asks systemd whether both units are enabled. What belongs to the tool is the difference between a machine that never had it and one after `prepare` and a full `sync`. A cut is a loss if one line of that is missing afterwards. The lab's own copy is told apart. [prepcut.sh](../lab/k3s/prepcut.sh) cuts, [prepjudge.py](../lab/k3s/prepjudge.py) judges.

**The bar.**

- **The repair holds** only if the repaired version has 0 losses in all 120 cuts, no failed `prepare`, and an answer for at least 10 first cuts.
- **If the old version loses nothing either,** the test shows nothing, and then that is what will be written. The advice to run `sync` stays in that case.
- **One loss of the repaired version** ends the work on everything else until its cause is known.

**A machine that does not come back.** After 3 of 612 earlier cuts the machine stayed silent. Two of them had a console: btrfs could not replay its own log and refused the root disk ([findings](FINDINGS.md#after-a-power-cut-btrfs-may-refuse-the-root-disk)). That gives no answer to the question. Such a machine is started once more. If it comes back, its files are judged as usual and the table says "silent once". If not, it ends there, the cut counts as "no answer", and its console is kept. If fewer than 10 first cuts of the repaired version have an answer, one more machine is added for each that is missing.

**What this cannot show.** Killing QEMU loses what the kernel had not yet given to the disk. It does not lose what a real disk holds in its own memory.

**A try of the script goes first:** one machine with the old version and one with the repaired one, 12 cuts each. It shows whether the script works. Its cuts are listed apart and do not count for the bar, in either direction, but a loss of the repaired version stops the work there too.

**What the try gave** ([run](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53131726901), [raw](../results/raw/prepare-cut-repaired/try), version `b24eb63`): the script worked and was not changed after it. The old version lost its units in 12 of 12 cuts, the repaired one nothing in 12. Written here before the series began. The series runs on a later commit, which has the repairs of other faults too. `prepare` itself is the same in both. One thing that it uses changed: a command that cannot be killed is now left behind after 30 s.

## Part 2: nothing else got worse

Written before any of these runs was started. They start when all repairs are in, on one commit that is named here before the start. Same workflow, runner and memory pod as in the [final series](FINAL-SERIES.md), same judges. This is a small series. It can show that something got much worse, not that a rare fault did not get more frequent.

1. `swap swap reboot swap swap reboot swap`
2. `busy busy-reboot busy swap busy busy-reboot busy`
3. `reboot swap busy busy-reboot swap busy reboot busy`
4. cut at `check note weights images load begin-work stop-k3s hold reread facts save seal jump early-hold boot-hold`
5. cut at `read-plan mark-used modules settings state flannel mounts tmpfs binds network forwarding iptables conntrack sandboxes`
6. cut at `pod-settings containers cgroups wake compare end-work wait-address open nudge mark-done delete record close-pipes discard`
7. `kill:save:0.3 kill:hold fail:save full:facts full:seal`

That is 8 swaps and 4 reboots without load, 7 swaps and 3 reboots with load, each of the 43 steps cut once, and 5 ends before the jump, because the repairs changed that way back. Machine 4 starts with a cut right after the lab has put the tool there, and nothing in between makes the machine's files safe. In the final series exactly that took the tool away.

**The bar.** All 15 swaps are good: every pod, every held connection, every checksum as the judge wants it. No row that Postgres had confirmed is missing after any cut. All 43 cuts and all 5 ends before the jump are good.

- A swap that loses a pod or a connection, or a cut that loses a row, stops the work, and the table says so.
- **Times** are written down beside those of `9f3f9d8`. With so few runs they are compared by their range only: if the slowest swap of this series is slower than the slowest of the 20 and 12 before it, without and with load, that is written as "slower", with its cause if it can be found.
- A run that is bad for another reason is counted as bad and explained.

The numbers get a table of their own in [RESULTS.md](RESULTS.md) and are not added to those of `9f3f9d8`.
