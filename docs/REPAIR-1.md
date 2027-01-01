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
