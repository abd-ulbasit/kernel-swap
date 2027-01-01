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

**What the series gave** ([run](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53135190495), version `fbc37bb`, table in [RESULTS.md](RESULTS.md#a-power-cut-right-after-prepare-old-against-repaired)): **the bar is met.** All 14 machines ended, and every cut has an answer. The repaired version lost nothing in 120 cuts, the old one its units in all 48. No `prepare` failed, and no machine stayed silent.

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

**What the series gave** ([run](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53151505263), version `790d4f6`, tables in [RESULTS.md](RESULTS.md#swaps-reboots-and-ends-before-the-jump)): **the bar is not fully met.**

- *Swaps: met.* All 15 are good.
- *Ends before the jump: not fully met, 4 of 5.* `fail:save` is bad. The lab killed CRIU inside a pod, and an open connection and a container of that pod were lost. That happened in 2 of 5 such runs of earlier versions too. The repairs do not touch that part. The judge and the bar were not changed for it, and the run was not made again.
- *Cuts: not met, 30 of 43.* No cut lost a row. 13 have no good run, because the lab could not start its machine again. They were made later, [see below](#thirteen-cuts-of-part-2-that-have-to-be-made-or-made-again).
- *Times:* under load "slower", 75.7 s against 74.5 s. The cause is the wait for the disk in `seal` that is known from before. Without load not slower.

## Part 3: a disk that really stops answering

Written before any of these runs was started. The repairs of the faults 1, 2 and 3 were tested with pretended disks only. Here a real kernel has a disk that stops answering.

**How.** The folder of the images and the folder of the log lie on a disk of their own: btrfs on a device mapper device, which can be stopped with `dmsetup suspend`. Requests then wait, without an error, and a program that waits for it cannot be killed. It is stopped when the tool begins the step `seal` or the step `jump`. The pods stand still already at both. Five clients outside hold connections, and four more open new ones all the time. [dead.sh](../lab/k3s/dead.sh) does it, [deadjudge.py](../lab/k3s/deadjudge.py) judges.

- **dead:** the disk comes back 30 s after the pods answered again, and after 6 minutes at the latest. So both are seen: whether the pods go on without the disk, and whether what the tool gave up does harm when the disk is back.
- **slow:** at `seal` the disk answers for 0.3 s every 90 s, three times, and then always. The tool has to wait for it and begin the jump. There it is killed, because the next kernel would not know this disk.

| Version | Machines | Each does |
|---|---|---|
| old, `9f3f9d8` | 2 | `dead` at `seal`, at `jump`, at `seal`, at `jump`, then `slow` |
| repaired | 3 | the same |

**The bar.**

- **Number 1 is repaired** only if the pods go on by themselves in all 12 `dead` runs of the repaired version, within 180 s, with the same containers and the same connections (weaker since the third try, see below), and if nothing of the swap is left after the disk came back. 180 s is what the code allows, about 155 s, and some room.
- **A slow disk is not taken for a dead one** only if all 3 `slow` runs of the repaired version reach the jump. One that gives up means that the normal way got worse, and then the repair does not stay as it is.
- **After a dead disk at `jump`** the next swap has to refuse, because a write was not answered.
- If the old version's pods go on by themselves as well, this test shows nothing about number 1, and that is what will be written.

**What it cannot show.** A disk that dies while CRIU writes to it, which is not repaired. A disk that answers with errors. And what the kernel does with a root disk that is gone: here the root disk lives on.

**Not in the bar, but written down:** whether k3s starts while the disk is still dead. Before k3s starts, the tool looks for an old plan on that disk.

A try with one machine of each version goes first, one run of each kind, to see whether the script works. It is listed apart and does not count.

**What the tries gave.**

- **The [first](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53138525280)** made no run: `dead.sh` could not be started, its executable bit was missing.
- **The [second](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53139246902)** (version `abb7dbb`, [raw](../results/raw/dead-try)) made only the runs at `jump`. Before those at `seal` the script stopped, because it asked `findmnt` for two folders at once. At `jump` the pods of the repaired version went on by themselves after 155.6 s, with the disk still dead. Those of the old one stood still until it came back, 363.5 s. **Both runs count as bad:** all held connections were lost, and one container was a new one. The cause is the lab. Its clients give up after 150 s without an answer. The container `neighbor` ends itself after 60 s without one, and `podinfo` closes a silent connection after 60 s.
- **Changed after it, before any run that counts:** in these runs the clients and both programs wait for 15 minutes. The bar stays. What it means is now: *programs without a shorter time limit of their own* keep their containers and connections. One that has one gives up in such a pause, whatever this tool does.
- The second try showed a fault of the repair: on the way back the healthy root disk got no time and was called dead too. That is repaired, with a test.
- **The [third](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53142885762)** (version `a6fd724`, [raw](../results/raw/dead-try-3)) made all six runs, and all six count as bad.
  - *What it shows all the same:* the pods of the repaired version went on by themselves after 140.7 s and 150.7 s, with the disk still dead. Those of the old one stood still until the disk came back, 402.0 s and 362.3 s. Both versions waited for the slow disk, about 290 s, and began the jump.
  - *One connection broke in each dead run of the repaired version,* once that of `podinfo`, once the one through Traefik. Both are Go programs. Go asks a silent client after 15 s and then every 15 s, and ends the connection when nine questions had no answer: after 150 s. While the pods stand still the network is closed, for 144 s and 157 s here. Other connections to the same pods lived on, because there an answer was still on its way and Linux then counts differently. That is how it fits together. It was not proven in this try.
  - *The slow runs began too early.* After a normal reboot the API repeats the old status for a while, so the pods looked ready and were not.
- **Changed after it, before any run that counts:**
  - Before a run every container must be a new one if there was a reboot, and the name service and Traefik must answer.
  - **The bar for connections is weaker now.** A broken connection of `podinfo` or through Traefik is allowed if three things are true: the kernel's own counter of connections ended for lack of an answer (`TCPAbortOnTimeout`) went up in that pod, the network was closed for 135 s or more, and the container is the same. Linux sends the ninth question after about 135 s, so the connection cannot be saved after that. The connections to `memory`, `valkey` and Postgres have to live on in every run, as before. The table shows how many were ended that way.
  - Why not a shorter pause instead: after the 120 s until a disk counts as dead, the tool waits 10 s each for the log and the plan on the same disk. Without these it would be about 125 to 140 s here, which is not safely below 135 s, and more on a node with more to save. Shorter than 120 s would take slow disks for dead ones.
- A fourth try of the same kind goes before the runs that count, because the counter and the new wait never ran on a machine.
- **The [fourth](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53147492035)** (version `e93377b`, [raw](../results/raw/dead-try-4)): the lab works.
  - *Both dead runs of the repaired version are good.* The pods went on after 141.8 s and 150.9 s, with the disk still dead. Those of the old version stood still until the disk came back, 402.1 s and 361.4 s.
  - *The reason for the broken connections is proven.* In every run that stayed on its kernel, the counter went up in the pod whose connection broke, `podinfo` or Traefik. In both dead runs of the repaired version it went up in no other pod.
  - *In the slow runs of both versions one more connection broke,* the one to Postgres, and there the counter did not move. The pods stood still for about 274 s, and the client asks again only after about 335 s. Linux forgets a connection with an open question after 300 s, so that is the likely reason. Not proven. It is the slow disk and not the repair, because the old version has it too.
- **Changed after it, before any run that counts:** the bar for slow runs asks whether the tool waits and begins the jump, as it is written above. The judge was stricter than that. Now it shows connections that broke in a slow run in a column of their own and does not call the run bad for them. In `dead` runs they still make a run bad.

**What the series gave** ([run](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53151488110), table in [RESULTS.md](RESULTS.md#a-disk-that-stops-answering)): **the bar is met.** In all 12 `dead` runs the pods of the repaired version went on by themselves, after 140.8 to 152.4 s. All 3 `slow` runs reached the jump. After each dead disk at `jump` the next swap refused. The old version's pods stood still until the disk was back in all 8 runs, so the test does tell the two apart. In no run did k3s start while the disk was still dead.

## The version that is measured in part 2 and in the runs of part 3 that count

Written before both were started. It is `790d4f6`. The commits after it change texts and the lab only: `git diff 790d4f6 -- cmd internal go.mod go.sum` has to be empty when the runs start. A third reviewer looked at the code before this. One finding is repaired in `790d4f6`, three stay and go into the [list of faults](KNOWN-FAULTS.md) with the reason.

## Thirteen cuts of part 2 that have to be made, or made again

Written on 1 January 2027, after the series of part 2 ([run](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53151505263)) and before this one was started.

**What happened.** On the fifth machine the power was cut at `mark-used`, and then the lab could not start QEMU again. QEMU ended without a word, and no new console was written. So nobody knows whether this machine would have come back. It stayed off, and at the 12 steps after it, `modules` to `sandboxes`, no power was ever cut. The lab had tried to start QEMU once, about 30 ms after it had killed the old one. Most likely the old one still held the disk or the network card. Against that speaks that QEMU normally says so, and here it said nothing. The same was seen in [two probes before](FINDINGS.md#a-power-cut-right-after-prepare), and the script for cuts after `prepare` tries again since. `cut.sh` did not. Now it does, and it writes down each try.

**What is done about it.** One more machine cuts at `mark-used modules settings state flannel mounts tmpfs binds network forwarding iptables conntrack sandboxes`, with the same version of the tool, `790d4f6`.

- The rows of the first series stay and count as bad. The bar "all 43 cuts are good" was **not met by it**, whatever comes now.
- The new runs are listed as made later. Each of them is counted, good or bad, and none is made a third time.
- If a machine does not come back although QEMU runs, or a row is missing, that is a fault of the tool or the system, and the work stops there.

**What it gave** ([run](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53160883614)): all 13 are good. QEMU started at the first try each time, so this run does not show that trying again helps on a real machine. Only the test with a pretended one shows that.

## After the runs

A fourth reviewer read the whole change, recounted the numbers and planted 16 mistakes. No number in the tables was wrong, and 15 mistakes were caught. The one that was not has a test now, `TestAMarkThatCannotBeReadStopsTheSwap`. Two gaps that it found by reading are in the [list](KNOWN-FAULTS.md#not-repaired): the step `save` with a dead disk, and the state files of `runc`. Several sentences said too much or left something out and were corrected. The same reviewer then read the corrections, and ten places were made more exact after that. Those last ones nobody has reviewed. The code of the tool is still that of `790d4f6`.
