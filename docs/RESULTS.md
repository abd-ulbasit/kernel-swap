# Results

Every run stays in the tables, also a bad one. A run is good only if the same process is back with the same memory checksum, the same
open connection, all CPUs, and no slow answer afterwards ([the judge](../lab/phases.py)). "Away" is how long nothing ran, by a clock outside the machine.
Lines written by [lab/table.py](../lab/table.py) from [runs.csv](../results/runs.csv) and [runs-1gb.csv](../results/runs-1gb.csv), never by hand.

<!-- table -->
| Processor | CPUs | Pod memory | Images | Good runs | Away (s) | Client waited (s) | Save (s) | Restore (s) | Raw |
|---|---|---|---|---|---|---|---|---|---|
| aarch64 | 1 | 250 MiB | own disk, written, read back at once | 3 of 3 | 34.7 to 98.3 | 51.3 to 102.8 | 1.8 to 11.1 | 3.1 to 7.8 | [raw](../results/raw) |
| aarch64 | 4 | 250 MiB | own disk, written, read back at once | 6 of 6 | 14.0 to 48.5 | 25.6 to 51.4 | 0.8 to 4.7 | 0.8 to 4.9 | [raw](../results/raw) |
| aarch64 | 4 | 500 MiB | own disk, written, read back at once | 3 of 3 | 50.8 to 53.2 | 51.4 to 102.9 | 9.7 to 16.7 | 10.7 to 17.9 | [raw](../results/raw) |
| x86_64 | 1 | 250 MiB | own disk, written, read back at once | 3 of 3 | 6.9 to 8.0 | 12.8 | 0.1 to 0.2 | 0.3 to 0.4 | [raw](../results/raw) |
| x86_64 | 2 | 250 MiB | own disk, written, read back at once | 3 of 3 | 6.8 to 7.0 | 12.8 | 0.1 | 0.2 to 0.3 | [raw](../results/raw) |
| x86_64 | 4 | 250 MiB | own disk, written, read back at once | 3 of 3 | 6.8 to 6.9 | 12.8 | 0.1 | 0.2 to 0.3 | [raw](../results/raw) |
| x86_64 | 4 | 500 MiB | own disk, written, read back at once | 3 of 3 | 9.6 to 9.8 | 12.8 | 0.2 to 0.3 | 1.2 | [raw](../results/raw) |
| x86_64 | 4 | 1,000 MiB | own disk, written, read back at once | 3 of 3 | 12.0 to 12.2 | 12.8 | 1.6 to 1.7 | 2.4 | [raw](../results/raw) |
| x86_64 | 4 | 2,000 MiB | own disk, written, read back at once | 3 of 3 | 19.7 to 27.4 | 25.6 to 51.2 | 5.1 to 9.1 | 5.0 to 5.4 | [raw](../results/raw) |
| x86_64 | 4 | 4,000 MiB | own disk, written, read back at once | 3 of 3 | 35.8 to 45.6 | 51.2 | 14.5 to 22.2 | 10.8 to 12.6 | [raw](../results/raw) |
| x86_64 | 4 | 8,192 MiB | own disk, written, read back at once | 3 of 3 | 61.0 to 61.2 | 102.4 | 34.9 to 35.1 | 16.8 to 17.2 | [raw](../results/raw) |
| x86_64 | 4 | 1,000 MiB | own disk, read back on demand | 3 of 3 | 10.5 to 13.6 | 12.8 to 25.6 | 0.2 to 0.4 | 0.1 | [raw](../results/raw) |
| x86_64 | 4 | 4,000 MiB | own disk, read back on demand | 3 of 3 | 22.3 to 25.6 | 25.6 to 25.7 | 10.6 to 12.3 | 0.1 to 0.2 | [raw](../results/raw) |
| x86_64 | 4 | 8,192 MiB | own disk, read back on demand | 3 of 3 | 39.3 to 42.5 | 51.2 to 51.3 | 30.9 to 33.2 | 0.1 | [raw](../results/raw) |
| x86_64 | 4 | 250 MiB | disk held at 1 GB/s, written, read back at once | 3 of 3 | 7.8 to 8.7 | 7.9 to 8.9 | 0.1 to 0.2 | 0.3 to 0.5 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 500 MiB | disk held at 1 GB/s, written, read back at once | 3 of 3 | 8.6 to 9.6 | 8.7 to 9.7 | 0.2 | 0.6 to 0.8 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 1,000 MiB | disk held at 1 GB/s, written, read back at once | 3 of 3 | 9.0 to 9.4 | 9.0 to 9.7 | 0.4 | 1.1 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 5,000 MiB | disk held at 1 GB/s, written, read back at once | 3 of 3 | 17.5 to 17.8 | 17.6 to 17.9 | 5.6 | 5.3 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 250 MiB | disk held at 1 GB/s, read back on demand | 3 of 3 | 7.1 to 8.9 | 7.2 to 9.1 | 0.1 to 0.2 | 0.1 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 500 MiB | disk held at 1 GB/s, read back on demand | 3 of 3 | 7.5 to 7.6 | 7.6 to 7.7 | 0.2 | 0.1 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 1,000 MiB | disk held at 1 GB/s, read back on demand | 3 of 3 | 8.4 to 10.0 | 8.5 to 10.2 | 0.4 | 0.2 to 0.4 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 5,000 MiB | disk held at 1 GB/s, read back on demand | 3 of 3 | 12.4 to 13.1 | 12.5 to 13.2 | 5.6 | 0.1 to 0.3 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 250 MiB | disk held at 1 GB/s, past the page cache | 3 of 3 | 7.3 to 7.7 | 7.4 to 7.7 | 0.2 to 0.3 | 0.3 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 500 MiB | disk held at 1 GB/s, past the page cache | 3 of 3 | 7.8 to 8.0 | 7.9 to 8.1 | 0.5 | 0.6 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 1,000 MiB | disk held at 1 GB/s, past the page cache | 3 of 3 | 9.0 to 9.2 | 9.1 to 9.2 | 1.0 | 1.1 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 5,000 MiB | disk held at 1 GB/s, past the page cache | 3 of 3 | 17.5 to 17.7 | 17.6 to 17.7 | 5.4 | 5.3 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 250 MiB | disk held at 1 GB/s, past the page cache, on demand | 3 of 3 | 7.0 to 7.7 | 7.1 to 7.8 | 0.2 | 0.1 to 0.2 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 500 MiB | disk held at 1 GB/s, past the page cache, on demand | 3 of 3 | 7.3 to 7.4 | 7.4 to 7.5 | 0.5 | 0.1 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 1,000 MiB | disk held at 1 GB/s, past the page cache, on demand | 3 of 3 | 7.9 to 8.0 | 8.0 to 8.1 | 1.0 | 0.1 to 0.2 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 5,000 MiB | disk held at 1 GB/s, past the page cache, on demand | 3 of 3 | 12.1 to 12.3 | 12.3 to 12.4 | 5.4 | 0.1 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 250 MiB | disk held at 1 GB/s, copied ahead, then only changes | 3 of 3 | 7.3 to 7.4 | 7.4 to 7.5 | 0.1 | 0.3 to 0.4 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 500 MiB | disk held at 1 GB/s, copied ahead, then only changes | 3 of 3 | 7.6 to 8.2 | 7.7 to 8.3 | 0.1 | 0.6 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 1,000 MiB | disk held at 1 GB/s, copied ahead, then only changes | 3 of 3 | 8.2 to 9.2 | 8.2 to 9.3 | 0.1 | 1.1 to 1.2 | [raw-1gb](../results/raw-1gb) |
| x86_64 | 4 | 5,000 MiB | disk held at 1 GB/s, copied ahead, then only changes | 3 of 3 | 12.9 to 13.0 | 12.9 to 13.1 | 0.6 | 5.5 | [raw-1gb](../results/raw-1gb) |
<!-- end -->

**Read the columns with care**

- *aarch64* ran on a Mac that was busy with other work (load 20 to 122 on 8 CPUs, see `host_load` in [runs.csv](../results/runs.csv)). Those rows show that it works, not how fast it is.
- *x86_64* ran on GitHub's hosted runners with KVM.
- *own disk* is the disk of the runner. It is quick for a moment and then falls to 0.1 to 0.3 GB/s, so large pods wait for it.
- *held at 1 GB/s* is a disk in the runner's memory that QEMU slows to 1 GB/s. Short transfers may go faster for about a tenth of a second.
- In the 1 GB/s rows the waiting client was told to try again at once ([nudge.py](../lab/guest/nudge.py)). In the other rows it was not, so its own doubling retry time adds up to as long again.

## What would 8 GB take?

Measured with 8,192 MiB on the runner's slow disk: see the table. On a disk that does 1 GB/s it is an **estimate**: 8 GiB of images and the machine itself do not fit in a runner's 16 GB.
A line through 250, 500 and 1,000 MiB predicts the measured 5,000 MiB; only if it misses by at most 15% is it used for 8,192 MiB ([fit.py](../lab/fit.py)).

| Images | Line | Misses 5,000 MiB by | Estimate for 8,192 MiB |
|---|---|---|---|
| written, read back at once | 7.66 s + 1.83 s per GiB | 7% | 22.3 s |
| past the page cache | 6.89 s + 2.16 s per GiB | 0% | 24.2 s |
| read back on demand | 6.16 s + 3.62 s per GiB | 84% | none, the line misses by too much |
| past the page cache, on demand | 6.79 s + 1.19 s per GiB | 3% | 16.3 s |
| copied ahead, then only changes | 7.12 s + 1.21 s per GiB | 1% | 16.8 s |

## The whole command on a k3s node

Nine pods and a client outside. This table holds every run of one version of the tool, commit `9f3f9d8`, made on 1 January 2027 on GitHub's x86 runners: [run 53095835727](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53095835727), [run 53097437199](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53097437199) and [run 53103972700](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53103972700), 13 machines. Which runs, and what may be said about them, was [written down](FINAL-SERIES.md) before any result was read. The one exception is the third run with two reboots and 17 power cuts: it was announced after the results of the other two had been read, because ten cuts had never started. Runs of other versions are in a [table of their own](#other-versions). A new client is *refused* from the first attempt that failed to the first that worked. *Ready* counts from the command to the moment when Kubernetes calls all nine pods ready.
Written by [lab/table.py](../lab/table.py) from [k3s.csv](../results/k3s.csv), judged by [judge.py](../lab/k3s/judge.py), raw files in [results/raw-k3s](../results/raw-k3s).

<!-- k3s -->
| Processor | Way | Good runs | Pods untouched | Open connections kept | A new client was refused for (s) | An open one waited (s) | All pods ready after (s) |
|---|---|---|---|---|---|---|---|
| x86_64 | normal reboot | 10 of 10 | 0 of 9 | 0 of 5 | 41.7 to 52.2 |  | 43.5 to 57.1 |
| x86_64 | `kexec`, nothing saved | 8 of 8 | 0 of 9 | 0 of 5 | 35.8 to 46.3 |  | 41.6 to 46.2 |
| x86_64 | **swap** | 20 of 20 | 9 of 9 | 5 of 5 | 16.8 to 24.0 | 18.2 to 25.4 | 23.5 to 34.0 |
| x86_64 | reboot while eight programs write to the disk | 10 of 10 | 0 of 9 | 0 of 5 | 37.9 to 48.7 |  | 42.9 to 49.7 |
| x86_64 | `kexec` while eight programs write to the disk | 9 of 9 | 0 of 9 | 0 of 5 | 35.9 to 44.2 |  | 40.1 to 44.8 |
| x86_64 | **swap** while eight programs write to the disk, right after a change without load | 7 of 7 | 9 of 9 | 5 of 5 | 20.5 to 74.5 | 22.9 to 77.2 | 30.5 to 84.3 |
| x86_64 | **swap** while eight programs write to the disk, others: first on the machine, or after a run under load | 5 of 5 | 9 of 9 | 5 of 5 | 16.8 to 20.4 | 19.3 to 22.3 | 25.2 to 27.3 |
| x86_64 | tool killed with `kill -9` before the jump | 2 of 2 | 9 of 9 | 5 of 5 | 2.4 to 3.6 | 3.4 | 10.5 to 11.5 |
| x86_64 | one pod cannot be saved: CRIU is killed | 1 of 1 | 9 of 9 | 5 of 5 | 1.2 |  | 6.9 |
| x86_64 | one pod cannot be saved: the disk is full | 2 of 2 | 9 of 9 | 5 of 5 | 1.2 to 3.6 | 1.8 to 3.5 | 7.5 to 9.6 |
<!-- end -->

**Read this with care**

- **The two slow swaps under load** are [run 22](../results/raw-k3s/x86_64-busy-22/guest.txt) with 74.5 s and [run 24](../results/raw-k3s/x86_64-busy-24/guest.txt) with 67.3 s, longer than every reboot. 59.3 and 50.5 s of it passed in one step, `seal`. There the tool reads each image once more and waits until it is safe on the disk, while the eight programs keep writing to the same disk ([what is known about it](FINDINGS.md#a-swap-under-load-can-wait-a-minute-for-the-disk)).
- **The same code ran once before, as a trial:** commit `4670178`, 9 runs, [below](#other-versions). There one swap under load refused new clients for 75.7 s, and one reboot under load for 48.9 s. So that is a third slow one.
- **Same machine or not:** 8 of the 20 swaps without load ran on machines that also did reboots without load. Those 8 took 16.8 to 24.0 s, and the 8 reboots 41.7 to 51.1 s. The other 12 swaps took 16.8 to 18.1 s.
- **The kernels are not the same in each way.** Here every reboot ended in 7.2.11 and every `kexec` in 7.3.11. The swaps went both ways.
- **Real servers** need longer for a reboot than a virtual machine, because of their firmware. How long a swap takes there was not tested.
- *Tool killed before the jump*: the lab starts k3s again right after the kill, as a person would. The numbers hold only for that.

**May a swap be called quicker?** By the rule from before: "quicker" if the slowest swap is below the quickest of the others, "often quicker" if more than half of the swaps are, else "not quicker".

<!-- rule -->
| Swaps | Against | A swap refused new clients for (s) | The other (s) | Swaps below the quickest of the others | Word |
|---|---|---|---|---|---|
| without load | reboot | 16.8 to 24.0 | 41.7 to 52.2 | 20 of 20 | **quicker** |
| without load | `kexec` | 16.8 to 24.0 | 35.8 to 46.3 | 20 of 20 | **quicker** |
| under load, right after a change without load | reboot | 20.5 to 74.5 | 37.9 to 48.7 | 5 of 7 | **often quicker** |
| under load, right after a change without load | `kexec` | 20.5 to 74.5 | 35.9 to 44.2 | 5 of 7 | **often quicker** |
| under load, others | reboot | 16.8 to 20.4 | 37.9 to 48.7 | 5 of 5 | **quicker** |
| under load, others | `kexec` | 16.8 to 20.4 | 35.9 to 44.2 | 5 of 5 | **quicker** |
<!-- end -->

### The power goes in the middle

One client writes to Postgres all the time and notes every commit that the database confirmed. Then the virtual machine is killed when the tool begins a step. After the restart every pod must be a new one and ready, nothing of the swap may be left, and every confirmed commit must be there.

- **What proves that no image was used twice** is that every container is a new one and that no image is left. In most runs the database alone does not prove it: hardly anything was written between the save and the cut, so an old image would still hold every confirmed row. Four runs of this version do prove it. In `after` Postgres wrote on for 20 s. In the three `wrote-` runs it wrote on for 12 s, 388 to 494 rows more, while all 518 to 524 images were still on the disk. None of those rows was lost.
- **Each of the 43 steps of a good swap was cut once or more, and 42 ended well.** At `end-work` the power went 0.01 s too late, so that was a cut at `open`. It counts as bad.
- **In seven more runs the power was never cut.** They count as bad too. An earlier cut had taken the tool itself away, and no swap began ([why](#runs-that-were-not-good)). The third run made these seven cuts once more, beside the bad rows.
- The step `discard` was cut at the end of a swap. The same clean-up at every start of k3s was not.
- In older versions `containers` with 2 s came too late both times, because bringing the containers back took only 1.1 s, and 0.8 s in the older run. The power went 0.1 s after `nudge` had begun in [this one](../results/raw-cuts/x86_64-containers-2-2), and 0.7 s after the end of the swap in [the older one](../results/raw-cuts/x86_64-containers-2-1).
- A killed virtual machine is milder than a real power cut. It does not lose what the disk had accepted and not yet made safe.

<!-- cuts -->
| Processor | The power goes at step | Delay (s) | Good runs | Confirmed writes, all kept | All pods ready after (s) |
|---|---|---|---|---|---|
| x86_64 | `settings` | 0 | 1 of 1 | 380 | 44.0 |
| x86_64 | `state` | 0 | 1 of 1 | 411 | 39.1 |
| x86_64 | `flannel` | 0 | 1 of 1 | 413 | 41.7 |
| x86_64 | `mounts` | 0 | 1 of 1 | 409 | 43.9 |
| x86_64 | `tmpfs` | 0 | 1 of 1 | 423 | 38.3 |
| x86_64 | `binds` | 0 | 1 of 1 | 420 | 39.1 |
| x86_64 | `network` | 0 | 1 of 1 | 424 | 40.6 |
| x86_64 | `forwarding` | 0 | 1 of 1 | 423 | 41.4 |
| x86_64 | `iptables` | 0 | 1 of 1 | 421 | 41.4 |
| x86_64 | `conntrack` | 0 | 1 of 1 | 424 | 38.9 |
| x86_64 | `sandboxes` | 0 | 1 of 1 | 429 | 39.3 |
| x86_64 | `pod-settings` | 0 | 1 of 1 | 417 | 40.3 |
| x86_64 | `containers` | 0 | 1 of 1 | 427 | 39.2 |
| x86_64 | `cgroups` | 0 | 1 of 1 | 425 | 39.9 |
| x86_64 | `wake` | 0 | 1 of 1 | 443 | 40.2 |
| x86_64 | `compare` | 0 | 1 of 1 | 421 | 38.5 |
| x86_64 | `end-work` | 0 | 0 of 1 |  |  |
| x86_64 | `wait-address` | 0 | 1 of 1 | 414 | 42.0 |
| x86_64 | `open` | 0 | 1 of 1 | 426 | 46.2 |
| x86_64 | `nudge` | 0 | 1 of 1 | 421 | 44.1 |
| x86_64 | `mark-done` | 0 | 1 of 1 | 426 | 44.9 |
| x86_64 | `delete` | 0 | 1 of 1 | 424 | 50.4 |
| x86_64 | `record` | 0 | 1 of 1 | 431 | 46.6 |
| x86_64 | `close-pipes` | 0 | 1 of 1 | 433 | 44.5 |
| x86_64 | `discard` | 0 | 1 of 1 | 427 | 45.7 |
| x86_64 | `after`: a finished swap | 20 | 1 of 1 | 1054 | 44.7 |
| x86_64 | `mark-done`, after the database wrote on for a while | 12 | 2 of 2 | 932 to 946 | 43.2 to 47.4 |
| x86_64 | `nudge`, after the database wrote on for a while | 12 | 1 of 1 | 833 | 48.6 |
| x86_64 | none: `kill -9` of the tool at `mounts` | 0 | 1 of 1 | 447 | 93.0 |
| x86_64 | none: `kill -9` of the tool at `containers` | 0 | 1 of 1 | 443 | 92.1 |
| x86_64 | none: `kill -9` of the tool at `wake` | 0 | 1 of 1 | 455 | 90.4 |
| x86_64 | none: `kill -9` of the tool at `compare` | 0 | 1 of 1 | 459 | 93.9 |
| x86_64 | none: CRIU is killed at `containers`, so one pod cannot be restored | 0 | 1 of 1 | 454 | 34.2 |
| x86_64 | `check` | 0 | 1 of 1 | 233 | 48.9 |
| x86_64 | `note` | 0 | 1 of 2 | 302 | 42.6 |
| x86_64 | `weights` | 0 | 1 of 2 | 303 | 41.2 |
| x86_64 | `images` | 0 | 1 of 2 | 320 | 41.3 |
| x86_64 | `load` | 0 | 1 of 2 | 322 | 38.0 |
| x86_64 | `begin-work` | 0 | 1 of 2 | 332 | 45.6 |
| x86_64 | `stop-k3s` | 0 | 1 of 2 | 330 | 43.9 |
| x86_64 | `hold` | 0 | 1 of 2 | 440 | 44.6 |
| x86_64 | `reread` | 0 | 1 of 1 | 345 | 46.7 |
| x86_64 | `facts` | 0 | 1 of 1 | 416 | 43.5 |
| x86_64 | `save` | 0 | 1 of 1 | 347 | 45.2 |
| x86_64 | `seal` | 0 | 1 of 1 | 359 | 49.5 |
| x86_64 | `jump` | 0 | 1 of 1 | 286 | 51.7 |
| x86_64 | `early-hold` | 0 | 1 of 1 | 385 | 43.6 |
| x86_64 | `boot-hold` | 0 | 1 of 1 | 325 | 52.9 |
| x86_64 | `read-plan` | 0 | 1 of 1 | 413 | 47.1 |
| x86_64 | `mark-used` | 0 | 1 of 1 | 359 | 50.7 |
| x86_64 | `modules` | 0 | 1 of 1 | 310 | 49.0 |
<!-- end -->

### Other versions

The same two tables for all runs of other versions. `earlier` are those before commit `8a129e0`. Then came `c982184`, `86612a9`, `6839aac`, `bdfe3b6`, `bb37f27` and `4670178`, in this order. The code of `4670178` is the same as that of `9f3f9d8`, the version in the tables above. `993a319` is that code too, with [a probe](../results/raw-k3s/x86_64-busy-27/probe.txt) beside it that looks 50 times a second what the tool waits for. It may slow things down, so its five runs are not in the tables above. Runs 21 to 24 of ARM are not newer than the others: they come from the first hour on that machine, and were added later for the sake of completeness. The ARM rows are from a Mac that was busy with other work: they show that it works, not how fast. Do not compare the rows of `earlier` with each other:

- Reboots and kexecs 1 to 3 ran with eight pods and three open connections, before the pod with 500 MiB was there. An older judge looked at them.
- In reboots and kexecs 4 to 6 the machine waited 45 s for that pod, which did not end when told to ([finding](FINDINGS.md)). So they look worse than they should.
- In the first runs the client noted the end of a failed attempt and not its start. Those have no number for *refused*. The number of runs behind a cell is given where it is smaller.
- One more series of this time was cancelled, [run 53041511758](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53041511758): three good swaps and two that were interrupted. They are not in the table.

The 12 x86 swaps of `c982184`, [run 53074301427](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53074301427) and [run 53075342781](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53075342781), were missing here until a review found the gap. Five of them, all on one runner, refused new clients for 20.4 to 24.1 s, longer than nearly all others.

<!-- k3s_earlier -->
| Version | Processor | Way | Good runs | Pods untouched | Open connections kept | A new client was refused for (s) | An open one waited (s) | All pods ready after (s) |
|---|---|---|---|---|---|---|---|---|
| earlier | x86_64 | normal reboot | 6 of 6 | 0 of 9 | 0 of 5 | 80.6 to 83.8 (3 runs) |  | 45.2 to 88.6 |
| earlier | x86_64 | `kexec`, nothing saved | 6 of 6 | 0 of 9 | 0 of 5 | 77.6 to 84.8 (3 runs) |  | 43.1 to 86.4 |
| earlier | x86_64 | **swap** | 40 of 41 | 9 of 9 | 5 of 5 | 12.0 to 20.5 (27 runs) | 11.6 to 22.0 | 18.3 to 32.2 |
| earlier | x86_64 | **swap** while eight programs write to the disk, right after a change without load | 3 of 4 | 9 of 9 | 5 of 5 | 51.7 (1 runs) | 44.2 to 52.7 | 52.7 to 61.5 |
| earlier | x86_64 | **swap** while eight programs write to the disk, others: first on the machine, or after a run under load | 2 of 2 | 9 of 9 | 5 of 5 | 27.7 to 28.9 | 28.9 to 30.4 | 39.8 to 40.3 |
| earlier | x86_64 | tool killed with `kill -9` before the jump | 9 of 10 | 9 of 9 | 5 of 5 | 2.4 to 4.8 | 1.8 to 6.8 | 10.2 to 16.6 |
| earlier | aarch64 | **swap** | 7 of 17 | 9 of 9 | 5 of 5 | 20.9 to 37.6 (6 runs); bad: 18.9 to 66.1 | 25.6 to 51.3 | 30.5 to 57.0 |
| earlier | aarch64 | **swap** while eight programs write to the disk, right after a change without load | 0 of 1 |  |  |  |  |  |
| earlier | aarch64 | **swap** while eight programs write to the disk, others: first on the machine, or after a run under load | 1 of 1 | 9 of 9 | in 1 older run 4 of 4 | 36.5 | 51.3 | 63.3 |
| earlier | aarch64 | tool killed with `kill -9` before the jump | 2 of 4 | 9 of 9 | 5 of 5 | bad: 3.2 | 3.5 | 17.7 to 26.8 |
| earlier | aarch64 | one pod cannot be saved: CRIU is killed | 0 of 2 |  |  |  |  |  |
| `8a129e0` | x86_64 | normal reboot | 3 of 3 | 0 of 9 | 0 of 5 | 42.7 to 46.7 |  | 45.0 to 48.0 |
| `8a129e0` | x86_64 | `kexec`, nothing saved | 3 of 3 | 0 of 9 | 0 of 5 | 37.9 to 43.7 |  | 39.6 to 44.5 |
| `8a129e0` | x86_64 | **swap** | 12 of 12 | 9 of 9 | 5 of 5 | 13.2 to 19.3 | 15.5 to 20.5 | 19.8 to 26.4 |
| `8a129e0` | x86_64 | **swap** while eight programs write to the disk, right after a change without load | 1 of 1 | 9 of 9 | 5 of 5 | 74.5 | 76.9 | 83.8 |
| `8a129e0` | x86_64 | **swap** while eight programs write to the disk, others: first on the machine, or after a run under load | 2 of 2 | 9 of 9 | 5 of 5 | 18.0 to 19.2 | 20.1 to 21.6 | 24.4 to 27.4 |
| `8a129e0` | x86_64 | tool killed with `kill -9` before the jump | 2 of 3 | 9 of 9 | 5 of 5 | 2.4 (1 runs); bad: 13.2 | 3.5 (1 runs) | 8.6 to 10.4 |
| `8a129e0` | x86_64 | one pod cannot be saved: CRIU is killed | 0 of 1 |  |  | bad: 7.0 |  |  |
| `8a129e0` | aarch64 | **swap** | 3 of 4 | 9 of 9 | 5 of 5 | 24.4 to 40.9; bad: 17.7 | 25.6 to 51.3 | 36.6 to 62.0 |
| `8a129e0` | aarch64 | tool killed with `kill -9` before the jump | 1 of 1 | 9 of 9 | 5 of 5 | 4.5 | 6.7 | 32.2 |
| `8a129e0` | aarch64 | one pod cannot be saved: CRIU is killed | 0 of 1 |  |  | bad: 1.0 |  |  |
| `8a129e0` | aarch64 | one pod cannot be saved: the disk is full | 0 of 1 |  |  |  |  |  |
| `c982184` | x86_64 | **swap** | 12 of 12 | 9 of 9 | 5 of 5 | 18.0 to 24.1 | 19.4 to 25.4 | 24.1 to 32.1 |
| `c982184` | aarch64 | **swap** | 1 of 1 | 9 of 9 | 5 of 5 | 22.1 | 25.6 | 35.1 |
| `c982184` | aarch64 | tool killed with `kill -9` before the jump | 1 of 1 | 9 of 9 | 5 of 5 | 2.3 | 3.2 | 14.1 |
| `c982184` | aarch64 | one pod cannot be saved: the disk is full | 0 of 2 |  |  | bad: 2.2 to 19.9 |  |  |
| `86612a9` | x86_64 | normal reboot | 1 of 1 | 0 of 9 | 0 of 5 | 51.4 |  | 55.5 |
| `86612a9` | x86_64 | `kexec`, nothing saved | 1 of 1 | 0 of 9 | 0 of 5 | 42.7 |  | 43.1 |
| `86612a9` | x86_64 | **swap** | 1 of 1 | 9 of 9 | 5 of 5 | 18.1 | 20.3 | 25.9 |
| `86612a9` | x86_64 | **swap** while eight programs write to the disk, right after a change without load | 1 of 1 | 9 of 9 | 5 of 5 | 72.1 | 73.9 | 82.3 |
| `86612a9` | x86_64 | tool killed with `kill -9` before the jump | 1 of 1 | 9 of 9 | 5 of 5 | 2.4 | 3.5 | 10.5 |
| `86612a9` | x86_64 | one pod cannot be saved: CRIU is killed | 1 of 1 | 9 of 9 | 5 of 5 | 1.2 |  | 6.9 |
| `86612a9` | x86_64 | one pod cannot be saved: the disk is full | 0 of 1 |  |  |  |  |  |
| `86612a9` | aarch64 | **swap** | 2 of 2 | 9 of 9 | 5 of 5 | 22.1 to 23.1 | 25.6 | 31.6 to 46.5 |
| `86612a9` | aarch64 | tool killed with `kill -9` before the jump | 1 of 1 | 9 of 9 | 5 of 5 | 2.2 | 3.5 | 14.4 |
| `86612a9` | aarch64 | one pod cannot be saved: the disk is full | 1 of 1 | 9 of 9 | 5 of 5 | 3.3 | 3.5 | 14.9 |
| `6839aac` | x86_64 | normal reboot | 1 of 1 | 0 of 9 | 0 of 5 | 49.5 |  | 53.8 |
| `6839aac` | x86_64 | `kexec`, nothing saved | 1 of 1 | 0 of 9 | 0 of 5 | 40.5 |  | 43.8 |
| `6839aac` | x86_64 | **swap** | 2 of 2 | 9 of 9 | 5 of 5 | 12.0 to 18.0 | 12.0 to 19.7 | 18.5 to 25.6 |
| `6839aac` | x86_64 | **swap** while eight programs write to the disk, right after a change without load | 1 of 1 | 9 of 9 | 5 of 5 | 67.3 | 69.1 | 78.5 |
| `6839aac` | x86_64 | tool killed with `kill -9` before the jump | 1 of 1 | 9 of 9 | 5 of 5 | 2.4 | 3.5 | 13.6 |
| `6839aac` | x86_64 | one pod cannot be saved: the disk is full | 4 of 4 | 9 of 9 | 5 of 5 | 1.2 to 6.0 | 1.8 to 8.0 | 7.6 to 12.2 |
| `bdfe3b6` | x86_64 | normal reboot | 1 of 1 | 0 of 9 | 0 of 5 | 47.7 |  | 52.2 |
| `bdfe3b6` | x86_64 | `kexec`, nothing saved | 1 of 1 | 0 of 9 | 0 of 5 | 48.4 |  | 51.5 |
| `bdfe3b6` | x86_64 | **swap** | 2 of 2 | 9 of 9 | 5 of 5 | 16.8 | 18.4 to 19.2 | 22.6 to 23.0 |
| `bdfe3b6` | x86_64 | **swap** while eight programs write to the disk, right after a change without load | 1 of 1 | 9 of 9 | 5 of 5 | 86.7 | 88.1 | 97.4 |
| `bdfe3b6` | x86_64 | tool killed with `kill -9` before the jump | 1 of 1 | 9 of 9 | 5 of 5 | 3.6 | 3.5 | 12.2 |
| `bdfe3b6` | x86_64 | one pod cannot be saved: CRIU is killed | 0 of 1 |  |  | bad: 19.3 |  |  |
| `bdfe3b6` | x86_64 | one pod cannot be saved: the disk is full | 2 of 2 | 9 of 9 | 5 of 5 | 2.4 to 4.8 | 3.3 to 6.7 | 9.3 to 10.8 |
| `bb37f27` | x86_64 | reboot while eight programs write to the disk | 1 of 1 | 0 of 9 | 0 of 5 | 50.4 |  | 52.6 |
| `bb37f27` | x86_64 | `kexec` while eight programs write to the disk | 1 of 1 | 0 of 9 | 0 of 5 | 46.4 |  | 48.8 |
| `bb37f27` | x86_64 | **swap** while eight programs write to the disk, others: first on the machine, or after a run under load | 1 of 1 | 9 of 9 | 5 of 5 | 27.7 | 30.2 | 38.9 |
| `4670178` | x86_64 | **swap** | 1 of 1 | 9 of 9 | 5 of 5 | 14.4 | 16.0 | 19.9 |
| `4670178` | x86_64 | reboot while eight programs write to the disk | 1 of 1 | 0 of 9 | 0 of 5 | 48.9 |  | 50.1 |
| `4670178` | x86_64 | **swap** while eight programs write to the disk, right after a change without load | 1 of 1 | 9 of 9 | 5 of 5 | 75.7 | 78.2 | 84.5 |
| `4670178` | x86_64 | tool killed with `kill -9` before the jump | 2 of 2 | 9 of 9 | 5 of 5 | 3.6 (1 runs) | 3.5 (1 runs) | 14.3 to 15.1 |
| `4670178` | x86_64 | one pod cannot be saved: CRIU is killed | 1 of 1 | 9 of 9 | 5 of 5 | 2.4 | 1.8 | 8.6 |
| `4670178` | x86_64 | one pod cannot be saved: the disk is full | 1 of 1 | 9 of 9 | 5 of 5 | 3.6 | 3.5 | 9.0 |
| `993a319` | x86_64 | **swap** | 1 of 1 | 9 of 9 | 5 of 5 | 18.1 | 20.1 | 27.1 |
| `993a319` | x86_64 | **swap** while eight programs write to the disk, right after a change without load | 1 of 1 | 9 of 9 | 5 of 5 | 36.2 | 37.9 | 47.4 |
| `993a319` | x86_64 | **swap** while eight programs write to the disk, others: first on the machine, or after a run under load | 3 of 3 | 9 of 9 | 5 of 5 | 28.9 to 37.3 | 30.0 to 38.6 | 41.3 to 51.6 |
<!-- end -->

<!-- cuts_earlier -->
| Version | Processor | The power goes at step | Delay (s) | Good runs | Confirmed writes, all kept | All pods ready after (s) |
|---|---|---|---|---|---|---|
| earlier | x86_64 | none: `kill -9` of the tool at `mounts` | 0 | 1 of 1 | 409 | 97.3 |
| earlier | x86_64 | none: `kill -9` of the tool at `containers` | 0 | 1 of 1 | 331 | 91.1 |
| earlier | x86_64 | none: `kill -9` of the tool at `containers` | 1 | 1 of 1 | 333 | 98.3 |
| earlier | x86_64 | none: `kill -9` of the tool at `compare` | 0 | 1 of 1 | 342 | 99.8 |
| earlier | x86_64 | `save` | 0 | 1 of 1 | 433 | 39.0 |
| earlier | x86_64 | `seal` | 0 | 1 of 1 | 429 | 38.9 |
| earlier | x86_64 | `jump` | 0 | 1 of 1 | 432 | 40.1 |
| earlier | x86_64 | `early-hold` | 0 | 1 of 1 | 431 | 43.4 |
| earlier | x86_64 | `read-plan` | 0 | 1 of 1 | 440 | 43.3 |
| earlier | x86_64 | `mark-used` | 0 | 1 of 1 | 429 | 41.5 |
| earlier | x86_64 | `boot-hold` | 0 | 1 of 1 | 429 | 41.1 |
| earlier | x86_64 | `modules` | 0 | 1 of 1 | 436 | 38.7 |
| earlier | x86_64 | `settings` | 0 | 1 of 1 | 430 | 43.2 |
| earlier | x86_64 | `state` | 0 | 1 of 1 | 429 | 37.9 |
| earlier | x86_64 | `flannel` | 0 | 1 of 1 | 422 | 40.0 |
| earlier | x86_64 | `mounts` | 0 | 1 of 1 | 428 | 40.7 |
| earlier | x86_64 | `tmpfs` | 0 | 1 of 1 | 423 | 43.2 |
| earlier | x86_64 | `binds` | 0 | 1 of 1 | 430 | 40.8 |
| earlier | x86_64 | `network` | 0 | 1 of 1 | 425 | 40.2 |
| earlier | x86_64 | `forwarding` | 0 | 1 of 1 | 436 | 39.4 |
| earlier | x86_64 | `iptables` | 0 | 1 of 1 | 432 | 41.5 |
| earlier | x86_64 | `conntrack` | 0 | 1 of 1 | 425 | 39.0 |
| earlier | x86_64 | `sandboxes` | 0 | 1 of 1 | 434 | 39.9 |
| earlier | x86_64 | `containers` | 0 | 1 of 1 | 434 | 38.6 |
| earlier | x86_64 | `containers` | 2 | 0 of 1 |  |  |
| earlier | x86_64 | `cgroups` | 0 | 1 of 1 | 435 | 40.5 |
| earlier | x86_64 | `compare` | 0 | 1 of 1 | 434 | 39.3 |
| earlier | x86_64 | `end-work` | 0 | 1 of 1 | 433 | 40.1 |
| earlier | x86_64 | `wait-address` | 0 | 1 of 1 | 435 | 41.0 |
| earlier | x86_64 | `open` | 0 | 1 of 1 | 432 | 39.8 |
| earlier | x86_64 | `nudge` | 0 | 1 of 1 | 425 | 41.3 |
| earlier | x86_64 | `mark-done` | 0 | 1 of 1 | 439 | 39.4 |
| earlier | x86_64 | `delete` | 0 | 1 of 1 | 435 | 39.7 |
| earlier | x86_64 | `record` | 0 | 1 of 1 | 436 | 40.7 |
| earlier | x86_64 | `close-pipes` | 0 | 1 of 1 | 443 | 44.4 |
| earlier | x86_64 | `after`: a finished swap | 20 | 3 of 3 | 1317 to 1337 | 39.3 to 42.6 |
| earlier | aarch64 | none: `kill -9` of the tool at `containers` | 0 | 1 of 1 | 348 | 184.3 |
| earlier | aarch64 | none: `kill -9` of the tool at `compare` | 0 | 1 of 1 | 479 | 122.9 |
| earlier | aarch64 | none: CRIU is killed at `containers`, so one pod cannot be restored | 0 | 2 of 2 | 403 to 430 | 33.9 to 39.9 |
| `8a129e0` | x86_64 | none: `kill -9` of the tool at `mounts` | 0 | 1 of 1 | 456 | 83.8 |
| `8a129e0` | x86_64 | none: `kill -9` of the tool at `containers` | 0 | 1 of 1 | 461 | 84.9 |
| `8a129e0` | x86_64 | none: CRIU is killed at `containers`, so one pod cannot be restored | 0 | 1 of 1 | 466 | 28.6 |
| `8a129e0` | x86_64 | none: `kill -9` of the tool at `compare` | 0 | 1 of 1 | 465 | 87.7 |
| `8a129e0` | x86_64 | `save` | 0 | 1 of 1 | 410 | 38.8 |
| `8a129e0` | x86_64 | `seal` | 0 | 1 of 1 | 434 | 38.7 |
| `8a129e0` | x86_64 | `jump` | 0 | 1 of 1 | 300 | 40.0 |
| `8a129e0` | x86_64 | `early-hold` | 0 | 1 of 1 | 332 | 37.8 |
| `8a129e0` | x86_64 | `read-plan` | 0 | 1 of 1 | 409 | 44.0 |
| `8a129e0` | x86_64 | `mark-used` | 0 | 1 of 1 | 410 | 40.3 |
| `8a129e0` | x86_64 | `boot-hold` | 0 | 1 of 1 | 410 | 45.5 |
| `8a129e0` | x86_64 | `modules` | 0 | 1 of 1 | 349 | 43.3 |
| `8a129e0` | x86_64 | `settings` | 0 | 1 of 1 | 399 | 39.8 |
| `8a129e0` | x86_64 | `state` | 0 | 1 of 1 | 377 | 41.2 |
| `8a129e0` | x86_64 | `flannel` | 0 | 1 of 1 | 427 | 42.0 |
| `8a129e0` | x86_64 | `mounts` | 0 | 1 of 1 | 375 | 37.7 |
| `8a129e0` | x86_64 | `tmpfs` | 0 | 1 of 1 | 376 | 42.0 |
| `8a129e0` | x86_64 | `binds` | 0 | 1 of 1 | 331 | 42.0 |
| `8a129e0` | x86_64 | `network` | 0 | 1 of 1 | 415 | 42.3 |
| `8a129e0` | x86_64 | `forwarding` | 0 | 1 of 1 | 410 | 41.0 |
| `8a129e0` | x86_64 | `iptables` | 0 | 0 of 1 |  |  |
| `8a129e0` | x86_64 | `conntrack` | 0 | 1 of 1 | 418 | 41.4 |
| `8a129e0` | x86_64 | `sandboxes` | 0 | 1 of 1 | 449 | 44.2 |
| `8a129e0` | x86_64 | `pod-settings` | 0 | 1 of 1 | 399 | 45.9 |
| `8a129e0` | x86_64 | `containers` | 0 | 1 of 1 | 426 | 40.2 |
| `8a129e0` | x86_64 | `containers` | 2 | 0 of 1 |  |  |
| `8a129e0` | x86_64 | `cgroups` | 0 | 1 of 1 | 352 | 44.7 |
| `8a129e0` | x86_64 | `compare` | 0 | 1 of 1 | 398 | 43.7 |
| `8a129e0` | x86_64 | `end-work` | 0 | 1 of 1 | 406 | 47.1 |
| `8a129e0` | x86_64 | `wait-address` | 0 | 1 of 1 | 376 | 42.7 |
| `8a129e0` | x86_64 | `open` | 0 | 1 of 1 | 395 | 41.8 |
| `8a129e0` | x86_64 | `nudge` | 0 | 1 of 1 | 393 | 40.8 |
| `8a129e0` | x86_64 | `mark-done` | 0 | 1 of 1 | 425 | 46.0 |
| `8a129e0` | x86_64 | `delete` | 0 | 1 of 1 | 379 | 42.1 |
| `8a129e0` | x86_64 | `record` | 0 | 1 of 1 | 424 | 42.4 |
| `8a129e0` | x86_64 | `close-pipes` | 0 | 1 of 1 | 368 | 43.8 |
| `8a129e0` | x86_64 | `after`: a finished swap | 20 | 2 of 2 | 840 to 1218 | 40.0 to 44.5 |
| `8a129e0` | aarch64 | none: CRIU is killed at `containers`, so one pod cannot be restored | 0 | 1 of 1 | 425 | 30.8 |
| `8a129e0` | aarch64 | `pod-settings` | 0 | 1 of 1 | 370 | 45.7 |
| `86612a9` | x86_64 | `check` | 0 | 1 of 1 | 289 | 41.5 |
| `86612a9` | x86_64 | `mark-done`, after the database wrote on for a while | 12 | 1 of 1 | 1046 | 39.7 |
| `86612a9` | x86_64 | none: `kill -9` of the tool at `containers` | 0 | 1 of 1 | 476 | 84.5 |
| `86612a9` | aarch64 | `mark-done`, after the database wrote on for a while | 12 | 1 of 2 | 681 | 46.8 |
| `86612a9` | aarch64 | `nudge`, after the database wrote on for a while | 12 | 1 of 1 | 661 | 42.1 |
| `bdfe3b6` | x86_64 | `seal` | 0 | 1 of 1 | 432 | 43.3 |
| `bdfe3b6` | x86_64 | `network` | 0 | 1 of 1 | 395 | 41.2 |
| `bdfe3b6` | x86_64 | `after`: a finished swap | 20 | 1 of 1 | 1141 | 43.8 |
| `bdfe3b6` | x86_64 | `mark-done`, after the database wrote on for a while | 12 | 1 of 1 | 977 | 39.5 |
| `4670178` | x86_64 | `check` | 0 | 1 of 1 | 279 | 43.0 |
| `4670178` | x86_64 | `after`: a finished swap | 20 | 1 of 1 | 1264 | 45.9 |
<!-- end -->

On x86 a plain `kexec -e` on a busy disk [did not hang](../results/plain.csv) in the one try that jumped. On ARM it hung in 3 of 3 ([finding](FINDINGS.md)).

### Pods that keep something unusual

Four more pods beside the nine ([odd.yaml](../lab/guest/odd.yaml), run by [odd.sh](../lab/k3s/odd.sh)): an open file of 16 MiB that is already deleted, a file on a volume in memory, and bytes that wait between two sockets; a System V semaphore and a message queue, in a pod with two helper containers; network settings that the kernel takes only in the right order; a program that ends as soon as it is back.

| Build | Machine | Result |
|---|---|---|
| before the last review | ARM | the settings made the restore fail, and all pods were started again: [raw](../results/raw/odd-pods/before-the-fix.txt) |
| after it | ARM | all as before: [raw](../results/raw/odd-pods/after-the-fix.txt). The one line `BAD` there is a mistake of the check, since corrected |
| after it | ARM | a pod that asks for such a setting in its spec, as before: [raw](../results/raw/odd-pods/range-after-the-fix.txt) |

Two pods that talk to each other all the time are a run of their own, with a slow restore: 10.6 and 12.3 s of silence with the build before, at most 2.5 s in every run since ([finding](FINDINGS.md#the-client-waits-longer-than-the-machine-is-away), [raw](../results/raw/odd-pods)). In one more run the two pods [did not find each other](../results/raw/odd-pods/talk-c982184-5.txt) before the swap began, so it says nothing about the swap.

One fault of the older build could not be shown this way. It brought the semaphore back in any order, and still went well [in 4 of 4 tries](../results/raw/odd-pods/semaphore-before-the-fix.txt). Only a unit test shows it.

### Runs that were not good

<!-- bad -->
| Run | What the judge said |
|---|---|
| [x86_64-swap-1](../results/raw-k3s/x86_64-swap-1) | entered by hand: the output of podinfo and postgres went to /dev/null from here on. The next run, x86_64-busy-1, found it |
| [x86_64-busy-1](../results/raw-k3s/x86_64-busy-1) | same boot; same kernel; kernel 7.3.11-300.fc45.x86_64, wanted 7.2.11-300.fc45.x86_64; the tool itself says: {'result': 'the last swap did not end in mark-done: failed before the jump: save: save the pods into /var/lib/kernel-swap: save pod default/podinfo-67ffbb5f6b-n8874, container "podinfo" 71930f |
| [aarch64-swap-1](../results/raw-k3s/aarch64-swap-1) | log lines [first, last, how many] [1, 67, 67] became [1, 275, 269]; push: slow 9 more times; memory checksum not read before and after; held connections ['push']; memory: new connections stopped 3 times; memory: new clients were refused for 106.2 s; podinfo: new clients were refused for 106.5 s; val |
| [aarch64-swap-2](../results/raw-k3s/aarch64-swap-2) | not the expected pods before; log lines [first, last, how many] [1, 633, 621] became [1, 191, 191] |
| [aarch64-busy-1](../results/raw-k3s/aarch64-busy-1) | memory: waited 102.015 s; podinfo: waited 102.549 s; valkey: waited 103.544 s; postgres: waited 102.551 s; push: waited 101.111 s; memory: new clients were refused for 97.4 s; podinfo: new clients were refused for 97.5 s; valkey: new clients were refused for 97.4 s; postgres: new clients were refuse |
| [aarch64-kill-seal-1](../results/raw-k3s/aarch64-kill-seal-1) | memory: slow 3 more times; podinfo: slow 3 more times; valkey: slow 2 more times; postgres: slow 3 more times; push: slow 5 more times; memory checksum not read before and after; valkey: new connections stopped 2 times; postgres: new connections stopped 2 times |
| [aarch64-swap-5](../results/raw-k3s/aarch64-swap-5) | memory checksum not read before and after |
| [aarch64-swap-6](../results/raw-k3s/aarch64-swap-6) | push: slow 1 more times; memory checksum not read before and after |
| [aarch64-fail-save-1](../results/raw-k3s/aarch64-fail-save-1) | memory: no gap at the swap; memory: slow 1 more times; podinfo: no gap at the swap; podinfo: slow 1 more times; valkey: no gap at the swap; valkey: slow 1 more times; postgres: no gap at the swap; postgres: slow 1 more times; push: no gap at the swap; push: slow 1 more times; memory: new connections |
| [aarch64-swap-8](../results/raw-k3s/aarch64-swap-8) | memory: slow 1 more times; podinfo: slow 1 more times; valkey: slow 1 more times; postgres: slow 1 more times; push: slow 1 more times |
| [x86_64-kill-stop-k3s-1](../results/raw-k3s/x86_64-kill-stop-k3s-1) | memory: no gap at the swap; podinfo: no gap at the swap; valkey: no gap at the swap; postgres: no gap at the swap; push: no gap at the swap; memory: new connections []; podinfo: new connections []; valkey: new connections []; postgres: new connections [] |
| [x86_64-kill-hold-2](../results/raw-k3s/x86_64-kill-hold-2) | -1 programs were killed, not one; another boot |
| [x86_64-fail-save-1](../results/raw-k3s/x86_64-fail-save-1) | log lines [first, last, how many] [1, 1503, 1503] became [1, 118, 118]; pods unchanged 8 of 9, now 9; memory: new connections stopped 2 times |
| [aarch64-swap-13](../results/raw-k3s/aarch64-swap-13) | push: slow 1 more times |
| [aarch64-kill-save-2](../results/raw-k3s/aarch64-kill-save-2) | memory: slow 1 more times; podinfo: slow 1 more times |
| [aarch64-fail-save-2](../results/raw-k3s/aarch64-fail-save-2) | no after |
| [aarch64-fail-save-3](../results/raw-k3s/aarch64-fail-save-3) | log lines [first, last, how many] [1, 2558, 2558] became [1, 113, 113]; pods unchanged 8 of 9, now 9 |
| [aarch64-swap-17](../results/raw-k3s/aarch64-swap-17) | not the expected pods before; pods unchanged 8 of 9, now 9 |
| [aarch64-full-save-1](../results/raw-k3s/aarch64-full-save-1) | 0 programs were killed, not one |
| [aarch64-full-save-2](../results/raw-k3s/aarch64-full-save-2) | the tool does not report a failed save: {'When': '2027-01-01T02:21:30.725546212Z', 'Outcome': 'ok'}; 0 programs were killed, not one; another boot; the client watched only 64.2 s after the pods were ready |
| [x86_64-full-save-1](../results/raw-k3s/x86_64-full-save-1) | the tool does not report a failed save: {'When': '2027-01-01T03:46:37.704170506Z', 'Outcome': 'failed, the pods start again: restore, containers: pod default/memory-8bb6bbbb-7jnz4, container "holder": start container 651de81a0457f620c04d25c; -2 programs were killed, not one; another boot; firewall r |
| [aarch64-full-seal-1](../results/raw-k3s/aarch64-full-seal-1) | the tool does not report a failed save: {'When': '2027-01-01T04:07:51.244667619Z', 'Outcome': 'ok'}; 0 programs were killed, not one; another boot; after: output of 6 running containers, and the pods have 7, not the same ones; log lines [first, last, how many] [1, 1765, 1765] became [0, 0, 0]; pods  |
| [aarch64-swap-21](../results/raw-k3s/aarch64-swap-21) | firewall rules inside pods: 8 became 8, or changed; the tool itself says: {'result': 'the last swap did not end in mark-done: failed, 51 losses, the pods start again', 'changes': []}; pods unchanged 0 of 9, now 9; memory checksum not good before and after; held connections []; memory: new connection |
| [aarch64-swap-22](../results/raw-k3s/aarch64-swap-22) | memory: new connections [] |
| [aarch64-swap-23](../results/raw-k3s/aarch64-swap-23) | memory checksum not good before and after; held connections [] |
| [aarch64-swap-24](../results/raw-k3s/aarch64-swap-24) | no clients |
| [x86_64-fail-save-3](../results/raw-k3s/x86_64-fail-save-3) | the tool does not report a failed save: {'When': '2027-01-01T04:43:58.298700252Z', 'Outcome': 'ok'}; 0 programs were killed, not one; another boot; the client watched only 66.4 s after the pods were ready |
| [x86_64-fail-save-6](../results/raw-k3s/x86_64-fail-save-6) | log lines [first, last, how many] [1, 365, 365, 0] became [1, 116, 116, 0]; pods unchanged 8 of 9, now 9; memory checksum not read before and after; held connections ['podinfo', 'valkey', 'postgres', 'push']; memory: new connections stopped 2 times |
| [x86_64-containers-2-1](../results/raw-cuts/x86_64-containers-2-1) | the label says containers, but the swap had reached delete |
| [x86_64-iptables-0-2](../results/raw-cuts/x86_64-iptables-0-2) | after: coredns says 10.43.0.1, traefik 000 |
| [x86_64-containers-2-2](../results/raw-cuts/x86_64-containers-2-2) | the label says containers, but the swap had reached nudge |
| [aarch64-wrote-mark-done-12-1](../results/raw-cuts/aarch64-wrote-mark-done-12-1) | step delete had begun, the images may be gone |
| [x86_64-end-work-0-3](../results/raw-cuts/x86_64-end-work-0-3) | the label says end-work, but the swap had reached open |
| [x86_64-note-0-1](../results/raw-cuts/x86_64-note-0-1) | the power was never cut; same boot; 11 containers from before the cut; 11 containers from before the cut still run; the label says note, but the swap had reached discard |
| [x86_64-weights-0-1](../results/raw-cuts/x86_64-weights-0-1) | the power was never cut; same boot; 11 containers from before the cut; 11 containers from before the cut still run; the label says weights, but the swap had reached discard |
| [x86_64-images-0-1](../results/raw-cuts/x86_64-images-0-1) | the power was never cut; same boot; 11 containers from before the cut; 11 containers from before the cut still run; the label says images, but the swap had reached discard |
| [x86_64-load-0-1](../results/raw-cuts/x86_64-load-0-1) | the power was never cut; same boot; 11 containers from before the cut; 11 containers from before the cut still run; the label says load, but the swap had reached discard |
| [x86_64-begin-work-0-1](../results/raw-cuts/x86_64-begin-work-0-1) | the power was never cut; same boot; 11 containers from before the cut; 11 containers from before the cut still run; the label says begin-work, but the swap had reached discard |
| [x86_64-stop-k3s-0-1](../results/raw-cuts/x86_64-stop-k3s-0-1) | the power was never cut; same boot; 11 containers from before the cut; 11 containers from before the cut still run; the label says stop-k3s, but the swap had reached discard |
| [x86_64-hold-0-1](../results/raw-cuts/x86_64-hold-0-1) | no left |
| [x86_64-mark-used-0-4](../results/raw-cuts/x86_64-mark-used-0-4) | no after |
| [x86_64-modules-0-4](../results/raw-cuts/x86_64-modules-0-4) | no before |
| [x86_64-settings-0-4](../results/raw-cuts/x86_64-settings-0-4) | no before |
| [x86_64-state-0-4](../results/raw-cuts/x86_64-state-0-4) | no before |
| [x86_64-flannel-0-4](../results/raw-cuts/x86_64-flannel-0-4) | no before |
<!-- end -->

What was behind them. These were faults of the tool, and they are corrected:

- *x86_64-swap-1*: judged good at first. The next run found that since this swap the output of podinfo and Postgres went nowhere. The row was changed by hand, because its files do not show it.
- *x86_64-busy-1*: the save of podinfo failed, so the tool took everything back and the pods went on in the old kernel. Cause: the swap before it had lost the pod's log without a word ([finding](FINDINGS.md)). The judge looks at every container's output since.
- *aarch64-swap-1*: 6 of 275 log lines were gone. They waited in a pipe when k3s had stopped, and a pipe is memory of the old kernel. They are saved with the pods since.
- *x86_64-full-save-1*: the lab filled the disk just after the save had ended. The tool jumped, and CRIU found no room to write a deleted file again. All pods started anew. The tool looks for room before the jump since ([finding](FINDINGS.md#a-disk-that-fills-up-right-after-the-save-loses-every-pod)). In *aarch64-full-save-2* it jumped with a full disk too. There the restore fitted in, and the run is bad only because a save was meant to fail.
- *aarch64-swap-21*: the first swap of the finished command on ARM. All pods were back, but the comparison gave up because of 51 differences, nearly all of them about which `/dev/null` covers some files in `/proc`. Every pod started anew.
- *aarch64-full-seal-1*: the disk was full before the jump, made so on purpose with the old version `8a129e0`. It jumped, the restore fitted in, and then k3s threw pods out because the disk was full ([finding](FINDINGS.md#a-disk-that-fills-up-right-after-the-save-loses-every-pod)).

The others were the lab, or are not explained:

- *aarch64-swap-1* also, *aarch64-kill-seal-1*, *aarch64-swap-5* and *-6*: the client's last question for the checksum of the 500 MiB had 5 s, too little on this busy Mac. It has 60 s since. In the same runs the connections answered slowly several times.
- *aarch64-busy-1*: every pod was the same and every connection lived, but the clients waited 101 to 104 s, above the judge's limit. From the pause to the jump took 50 s, because eight programs wrote to the same slow disk as the images.
- *aarch64-swap-2*: it began while the test pod was being replaced, so two of them were there before.
- *x86_64-fail-save-3*: the lab did not break anything, so the swap just went well. It looked for CRIU only after the step had begun, and this save took 1.25 s. The tool now stands still until the lab looks.
- *x86_64-full-seal-1* to *-3* of `6839aac` are good, but the judge of that hour said no. The disk was full after the save, the tool said so and woke the pods. The judge knew only the message of a failed save. It wants the one about the disk since.
- *aarch64-fail-save-1* and *x86_64-kill-stop-k3s-1*: the tool did what it should. The judge wanted to see a gap in the answers, and there was none, because the tool gave up before or just after it paused the pods. The judge now takes the tool's own report, or the count of programs that were killed, as the proof. The ARM run would still not be good: all five connections stood still for 1.5 s once more, in the seconds when the lab collected its last facts.
- *aarch64-swap-8*: all five connections stood still for 1.3 s once more, two minutes after the swap. My own tests ran on the Mac at that moment, and the lab had begun to collect its last facts 6 s before. Which of the two was the cause is not proven. The client now notes when its own computer stands still.
- *aarch64-swap-13*: one connection was slow once more. Two pods waited for each other, each with its doubled retry time. This is why the tool now tells pods too that the way is open again ([finding](FINDINGS.md#the-client-waits-longer-than-the-machine-is-away)).
- *aarch64-kill-save-2*: two connections were slow once more. Not explained.
- *x86_64-fail-save-1* and *aarch64-fail-save-3*: the lab killed CRIU with `kill -9` while its code was inside a program, and that program died. k3s started its container again. The other eight pods went on. The README names this case.
- *x86_64-fail-save-6* (repaired version): the same kill. Here CRIU was inside both containers of a pod. One lived on, but its open connection to the client broke. The other one ended and was started again ([finding](FINDINGS.md#criu-killed-by-hand-leaves-connections-behind-in-a-special-mode)).
- *x86_64-mark-used-0-4*, *modules-0-4*, *settings-0-4*, *state-0-4* and *flannel-0-4* (repaired version): after the cut at `mark-used` the lab could not start QEMU again, so the machine stayed off and the next ones cut nothing ([what happened](REPAIR-1.md#thirteen-cuts-of-part-2-that-have-to-be-made-or-made-again)).
- *aarch64-fail-save-2*, *aarch64-full-save-1*, *x86_64-kill-hold-2*: faults of the lab. A leftover unit, a wrong count, and a kill that came too late.
- *x86_64-reboot-10* was in this list until the judge was changed on 1 January 2027. It was an ordinary reboot, and every service was back 55.3 s after the command at most. At 124.6 s one attempt to reach Valkey failed, and the next one 1.2 s later worked. Not explained. A second short failure counts as a fault only where the pods should live on, and the longest single outage is now the number in the table.
- *x86_64-iptables-0-2*: every pod was new and ready and no write was lost, but Traefik did not answer when the lab took its last look. That look came as soon as the pods were ready. The lab waits for Traefik since.
- *x86_64-end-work-0-3*: the power went about 0.01 s too late. `end-work` began at 11.40 s and `open` at 11.41 s ([log](../results/raw-cuts/x86_64-end-work-0-3/guest.txt)), so this was a cut at `open`. All pods came back and no write was lost.
- *x86_64-note-0-1*, *weights*, *images*, *load*, *begin-work*, *stop-k3s* and *hold-0-1*: here no swap ever began, and no power was cut. The cut before them, at `check`, had come 8 s after the tool was put on the machine. After it the pods were all there, but the tool did not start any more: its first line is in none of the later consoles ([one of them](../results/raw-cuts/x86_64-note-0-1/console-before.txt)). The lab did not notice and waited about 11 minutes each time, until GitHub ended the job in the middle of `hold`. A probe made the same cut again, and it took the units of the tool away at the first cut on each of the six machines where they were looked at ([finding](FINDINGS.md#a-power-cut-right-after-prepare)). So the lab has to make the program safe on the disk after copying it. And `prepare` has [a fault of its own](KNOWN-FAULTS.md). In the same probes three machines did not start again after a cut. The tool was installed on all three, and on two of them the script did not touch it ([finding](FINDINGS.md#after-a-power-cut-btrfs-may-refuse-the-root-disk)).
- *x86_64-containers-2-1* and *-2-2*: cuts that came too late for their step, see [above](#the-power-goes-in-the-middle).
- *aarch64-wrote-mark-done-12-1*: the lab stopped the tool too late, when it had begun to delete the images. Such a cut proves nothing about images that are still there. The lab now waits until the tool stands still at the right step.
- *aarch64-swap-22*, *-23* and *-24*: early runs in which the client was not finished or not started yet. The tool itself reported no fault.
- *aarch64-swap-17*: begun before all pods were ready. The lab waits for that now.

## The repaired version

After the measurements above, seven [known faults](KNOWN-FAULTS.md) were repaired on the branch `repair-1`. What follows belongs to that version, `790d4f6`, and to an older commit of the same branch where it says so. Plans and bars were written before the runs: [REPAIR-1.md](REPAIR-1.md).

### A power cut right after `prepare`, old against repaired

Each machine was fresh, had never had the tool, and lost its power 12 times. A cut is "lost" if one file, link or unit of the tool is missing afterwards.

<!-- prepare_cut -->
| Version | The power goes | First cut of a machine: lost | Later cuts: lost |
|---|---|---|---|
| old | 8 s after `prepare` | 2 of 2 | 14 of 14 |
| old | at once | 1 of 1 | 15 of 15 |
| old | at once, after a second `prepare` | 1 of 1 | 15 of 15 |
| repaired | 8 s after `prepare` | 0 of 4 | 0 of 36 |
| repaired | at once | 0 of 4 | 0 of 36 |
| repaired | at once, after a second `prepare` | 0 of 2 | 0 of 38 |
<!-- end -->

**The bar is met:** the repaired version lost nothing in 120 cuts on 10 machines, 10 of them the first of a machine. The old one lost its units in all 48, always in the same way: one of the two unit files still had the name that it has while it is written (`kernel-swap-hold.service.new`), and both links that enable the units were missing. The lab's own copy of the program was there after every cut of both versions, because the lab runs `sync` for it now.

In the [tests before](FINDINGS.md#a-power-cut-right-after-prepare) the old version lost only 7 of 29 later cuts. There the cut came soon after a boot. Here every machine had been up for two minutes first. So a low number in such a test can be luck.

`prepare` needs as long as before: 0.04 to 0.95 s, and 0.03 to 0.87 s in the old version. [Raw](../results/raw/prepare-cut-repaired), one text for each machine, from [run 53135190495](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53135190495), version `fbc37bb`. Killing QEMU loses what the kernel had not yet given to the disk, and not what a real disk holds in its own memory.

### Swaps, reboots and ends before the jump

The small series of version `790d4f6`, 1 January 2027, [run 53151505263](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53151505263). These numbers stand alone and are not added to those of `9f3f9d8`.

<!-- k3s_repaired -->
| Processor | Way | Good runs | Pods untouched | Open connections kept | A new client was refused for (s) | An open one waited (s) | All pods ready after (s) |
|---|---|---|---|---|---|---|---|
| x86_64 | normal reboot | 4 of 4 | 0 of 9 | 0 of 5 | 39.3 to 44.7 |  | 44.1 to 46.9 |
| x86_64 | **swap** | 8 of 8 | 9 of 9 | 5 of 5 | 15.6 to 16.8 | 18.1 to 18.8 | 22.3 to 24.3 |
| x86_64 | reboot while eight programs write to the disk | 3 of 3 | 0 of 9 | 0 of 5 | 40.2 to 42.9 |  | 42.6 to 44.4 |
| x86_64 | **swap** while eight programs write to the disk, right after a change without load | 4 of 4 | 9 of 9 | 5 of 5 | 24.0 to 75.7 | 26.7 to 76.9 | 32.6 to 84.7 |
| x86_64 | **swap** while eight programs write to the disk, others: first on the machine, or after a run under load | 3 of 3 | 9 of 9 | 5 of 5 | 24.0 to 31.2 | 26.5 to 32.7 | 32.7 to 38.4 |
| x86_64 | tool killed with `kill -9` before the jump | 2 of 2 | 9 of 9 | 5 of 5 | 2.4 to 6.0 | 3.4 to 6.8 | 11.9 to 15.5 |
| x86_64 | one pod cannot be saved: CRIU is killed | 0 of 1 |  |  | bad: 2.8 |  |  |
| x86_64 | one pod cannot be saved: the disk is full | 2 of 2 | 9 of 9 | 5 of 5 | 3.6 to 6.0 | 3.5 to 6.7 | 10.5 to 12.2 |
<!-- end -->

**The bar for swaps is met:** all 15 kept every pod and every connection.

**The bar for ends before the jump is not fully met: 4 of 5 are good.** In the bad one, *x86_64-fail-save-6*, the lab killed CRIU with `kill -9` while it worked inside a program, as in two older runs. This time the program with the open connections lived on and lost one of them, and the second container of that pod ended and was started again ([finding](FINDINGS.md#criu-killed-by-hand-leaves-connections-behind-in-a-special-mode)). Nothing in its files points to the repairs: they did not change how connections are saved or given back.

**Times beside those of `9f3f9d8`:**

- *Without load not slower:* 15.6 to 16.8 s, before 16.8 to 24.0 s.
- *Under load slower, by the rule in the plan:* the slowest swap took 75.7 s, before 74.5 s. It waited 58.5 s for the disk in the step `seal`. It was the first swap under load on its machine and began in kernel 7.3.11. All nine earlier swaps of that kind waited long there too ([finding](FINDINGS.md#a-swap-under-load-can-wait-a-minute-for-the-disk)). So this wait is not new, and it is not repaired either.
- *The quickest under load* took 24.0 s, before 16.8 s. Why is not known. With 7 runs against 12 it can be chance.

### The power goes at each step

<!-- cuts_repaired -->
| Processor | The power goes at step | Delay (s) | Good runs | Confirmed writes, all kept | All pods ready after (s) |
|---|---|---|---|---|---|
| x86_64 | `check` | 0 | 1 of 1 | 291 | 39.6 |
| x86_64 | `note` | 0 | 1 of 1 | 307 | 38.0 |
| x86_64 | `weights` | 0 | 1 of 1 | 332 | 38.1 |
| x86_64 | `images` | 0 | 1 of 1 | 319 | 36.9 |
| x86_64 | `load` | 0 | 1 of 1 | 318 | 35.1 |
| x86_64 | `begin-work` | 0 | 1 of 1 | 327 | 39.1 |
| x86_64 | `stop-k3s` | 0 | 1 of 1 | 325 | 39.6 |
| x86_64 | `hold` | 0 | 1 of 1 | 449 | 39.8 |
| x86_64 | `reread` | 0 | 1 of 1 | 444 | 40.5 |
| x86_64 | `facts` | 0 | 1 of 1 | 448 | 43.5 |
| x86_64 | `save` | 0 | 1 of 1 | 443 | 40.4 |
| x86_64 | `seal` | 0 | 1 of 1 | 445 | 40.0 |
| x86_64 | `jump` | 0 | 1 of 1 | 444 | 40.9 |
| x86_64 | `early-hold` | 0 | 1 of 1 | 452 | 39.4 |
| x86_64 | `boot-hold` | 0 | 1 of 1 | 447 | 39.7 |
| x86_64 | `read-plan` | 0 | 1 of 1 | 328 | 46.6 |
| x86_64 | `mark-used` | 0 | 1 of 2 | 385 | 42.5 |
| x86_64 | `modules` | 0 | 1 of 2 | 362 | 39.5 |
| x86_64 | `settings` | 0 | 1 of 2 | 429 | 40.5 |
| x86_64 | `state` | 0 | 1 of 2 | 428 | 42.4 |
| x86_64 | `flannel` | 0 | 1 of 2 | 391 | 41.5 |
| x86_64 | `pod-settings` | 0 | 1 of 1 | 439 | 38.4 |
| x86_64 | `containers` | 0 | 1 of 1 | 442 | 42.1 |
| x86_64 | `cgroups` | 0 | 1 of 1 | 442 | 38.2 |
| x86_64 | `wake` | 0 | 1 of 1 | 439 | 40.6 |
| x86_64 | `compare` | 0 | 1 of 1 | 439 | 40.1 |
| x86_64 | `end-work` | 0 | 1 of 1 | 435 | 42.9 |
| x86_64 | `wait-address` | 0 | 1 of 1 | 442 | 39.0 |
| x86_64 | `open` | 0 | 1 of 1 | 437 | 39.8 |
| x86_64 | `nudge` | 0 | 1 of 1 | 436 | 39.8 |
| x86_64 | `mark-done` | 0 | 1 of 1 | 445 | 39.6 |
| x86_64 | `delete` | 0 | 1 of 1 | 449 | 42.7 |
| x86_64 | `record` | 0 | 1 of 1 | 449 | 40.2 |
| x86_64 | `close-pipes` | 0 | 1 of 1 | 468 | 38.9 |
| x86_64 | `discard` | 0 | 1 of 1 | 446 | 38.3 |
| x86_64 | `mounts` | 0 | 1 of 1 | 417 | 42.7 |
| x86_64 | `tmpfs` | 0 | 1 of 1 | 414 | 40.4 |
| x86_64 | `binds` | 0 | 1 of 1 | 426 | 38.2 |
| x86_64 | `network` | 0 | 1 of 1 | 409 | 39.7 |
| x86_64 | `forwarding` | 0 | 1 of 1 | 411 | 43.3 |
| x86_64 | `iptables` | 0 | 1 of 1 | 417 | 38.7 |
| x86_64 | `conntrack` | 0 | 1 of 1 | 433 | 43.8 |
| x86_64 | `sandboxes` | 0 | 1 of 1 | 418 | 41.7 |
<!-- end -->

**The bar is not met by this series: 30 of its 43 cuts are good, and 13 have no good run.** At `mark-used` the power went, and then the lab could not start QEMU again, so nobody knows whether the machine would have come back. It stayed off, and at the 12 steps after it no power was cut. Four of these have a bad row, the other eight were not even begun when GitHub's time was over. In the 30 good ones every confirmed row was there. Why it is a fault of the lab and not of the tool, and what was done about it: [REPAIR-1.md](REPAIR-1.md#thirteen-cuts-of-part-2-that-have-to-be-made-or-made-again).

**Made later, with the lab repaired: all 13 are good** ([run 53160883614](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53160883614)). They are the last good runs in the rows `mark-used` to `sandboxes`. So each of the 43 steps has one good cut of this version. The machine started at the first try each time, so the repair of the lab was not needed in this run.

### A disk that stops answering

The folder of the images and the log lie on a disk of their own, and this disk stops answering while the pods stand still, for 6 minutes at most. Rules and bar: [REPAIR-1.md](REPAIR-1.md#part-3-a-disk-that-really-stops-answering). [Run 53151488110](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53151488110), all rows in [dead.csv](../results/dead.csv).

<!-- dead -->
| Version | The disk | Good runs | The pods stood still for (s) | The disk was away for (s) | Connections that Go ended after 150 s | Other connections lost |
|---|---|---|---|---|---|---|
| old | stops answering at `seal` | 0 of 4 | 396.4 to 406.2 | 359.7 to 361.8 | 0 | 20 in 4 runs |
| old | stops answering at `jump` | 0 of 4 | 360.4 to 361.1 | 359.9 to 360.5 | 3 in 3 runs | 7 in 4 runs |
| old | answers every 90 s, at `seal` | 2 of 2 | 273.8 to 275.3 | 272.8 to 274.2 | 4 in 2 runs | 2 in 2 runs |
| repaired | stops answering at `seal` | 6 of 6 | 140.8 to 141.9 | 170.9 to 173.0 | 5 in 5 runs | 0 |
| repaired | stops answering at `jump` | 6 of 6 | 150.8 to 152.4 | 181.2 to 183.4 | 12 in 6 runs | 0 |
| repaired | answers every 90 s, at `seal` | 3 of 3 | 275.1 to 276.5 | 274.4 to 275.5 | 6 in 3 runs | 3 in 3 runs |
<!-- end -->

**The bar is met.** In all 12 runs the pods of the repaired version went on by themselves, in the same containers, while the disk was still dead. In all 3 runs with a slow disk it waited and began the jump. The old version's pods stood still until the disk came back, in all 8 runs.

- **Connections of Go programs can break, and in 11 of the 12 runs at least one did,** because Go gives up after 150 s without an answer ([finding](FINDINGS.md#in-a-pause-of-more-than-135-s-go-can-end-its-connections)). The bar allows that, and it was made weaker for this before the runs that count. The connections to Postgres, Valkey and the memory pod lived on in all 12 runs.
- **With the slow disk the connection to Postgres broke in all 5 runs,** of both versions. The pods stood still for about 275 s there. Likely Linux forgets such a connection after 300 s. That is not proven.
- **The next swap refuses after a dead disk at `jump`,** as it should, because a write was not answered. At `seal` the last writes had not begun, so the next swap is free to start. In the slow runs it was free twice and refused once. There the lab ends the tool about 35 ms after `jump` begins, and it depends on a few milliseconds whether the tool has written its mark by then. Both answers are right.
- **k3s is not back before the disk is.** It starts again only when the tool can look for an old plan on that disk.
- **Part of the old version's damage at `seal` comes from the lab.** When the disk came back, the old tool went on and jumped. The next kernel does not know the lab's extra disk, so all pods started anew.

What this does not show: a dead system disk, a disk that dies while CRIU writes, and a disk that answers with errors.

## Verdict on the stop rules

| Rule | Hit? | Why |
|---|---|---|
| 1. Several CPUs cannot work because of the method | **No** | x86 with 1, 2 and 4 CPUs: every run good. ARM with 4 CPUs works on a QEMU with a [small fix](../patches/README.md). The failure seen earlier was QEMU's, see [FINDINGS.md](FINDINGS.md) |
| 2. 8 GB takes over 30 s on a disk that does 1 GB/s, and nothing brings it down | **No** | Estimates above. On a disk of 0.1 to 0.3 GB/s it does take longer than 30 s, measured |
| 3. A free tool already keeps pods and their memory through a kernel change | **No** | Not found in my search on 31 December 2026. Nearest: nvwa and kmorph, see [DESIGN.md](DESIGN.md) |
