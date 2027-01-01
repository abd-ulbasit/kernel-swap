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

- *aarch64* ran on a Mac that was busy with other work (load 18 to 68 on 8 CPUs). Those rows show that it works, not how fast it is.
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

Nine pods, a client outside, and every run in the order it was made. A new client is *refused* from the first attempt that failed to the first that worked. *Ready* counts from the command to the moment when Kubernetes calls all nine pods ready.
Written by [lab/table.py](../lab/table.py) from [k3s.csv](../results/k3s.csv), judged by [judge.py](../lab/k3s/judge.py), raw files in [results/raw-k3s](../results/raw-k3s).

<!-- k3s -->
| Processor | Way | Good runs | Pods untouched | Open connections kept | A new client was refused for (s) | An open one waited (s) | All pods ready after (s) |
|---|---|---|---|---|---|---|---|
| x86_64 | normal reboot | 6 of 6 | 0 of 9 | 0 of 5 | 80.6 to 83.8 |  | 45.2 to 88.6 |
| x86_64 | `kexec`, nothing saved | 6 of 6 | 0 of 9 | 0 of 5 | 77.6 to 84.8 |  | 43.1 to 86.4 |
| x86_64 | **swap** | 41 of 41 | 9 of 9 | 5 of 5, in 1 older run 4 of 4 | 12.0 to 20.5 | 11.6 to 22.0 | 18.3 to 32.2 |
| x86_64 | swap while eight programs write to the disk | 5 of 6 | 9 of 9 | 5 of 5 | 27.7 to 51.7 | 28.9 to 52.7 | 39.8 to 61.5 |
| x86_64 | tool killed with `kill -9` before the jump | 9 of 10 | 9 of 9 | 5 of 5 | 2.4 to 4.8 | 1.8 to 6.8 | 10.2 to 16.6 |
| aarch64 | **swap** | 5 of 10 | 9 of 9 | 5 of 5 | 27.5 to 37.6 | 51.2 to 51.3 | 38.2 to 57.0 |
| aarch64 | swap while eight programs write to the disk | 0 of 1 |  |  |  |  |  |
| aarch64 | tool killed with `kill -9` before the jump | 2 of 3 | 9 of 9 | 5 of 5 |  | 3.5 | 17.7 to 26.8 |
| aarch64 | one pod cannot be saved: CRIU is killed | 0 of 1 |  |  |  |  |  |
<!-- end -->

**Read this with care**

- *aarch64* is a Mac that was busy with other work. It shows that it works, not how fast.
- In reboot and kexec runs 4 to 6 on x86 the machine waited 45 s for our own test pod, which did not end when told to ([finding](FINDINGS.md)). Runs 1 to 3 are from before that pod was there, runs 7 and later from after the correction.
- In older runs the client noted the end of a failed attempt and not its start. Those runs have no number for *refused*.

### The power goes in the middle

One client writes to Postgres all the time and notes every commit that the database confirmed. Then the power of the machine goes when the tool begins a step. After the restart every pod must be a new one and ready, nothing of the swap may be left, and every confirmed commit must be there. An old image that was restored after the disk had moved on would show here.
Steps before the jump cost nothing but the reboot. The steps after it are the dangerous ones.

<!-- cuts -->
| The power goes at step | Delay (s) | Good runs | Confirmed writes, all kept | All pods ready after (s) |
|---|---|---|---|---|
| none: `kill -9` of the tool at `containers` | 0 | 2 of 2 | 331 to 348 | 91.1 to 184.3 |
| none: `kill -9` of the tool at `compare` | 0 | 2 of 2 | 342 to 479 | 99.8 to 122.9 |
| none: `kill -9` of the tool at `mounts` | 0 | 1 of 1 | 409 | 97.3 |
| none: `kill -9` of the tool at `containers` | 1 | 1 of 1 | 333 | 98.3 |
| none: CRIU is killed at `containers`, so one pod cannot be restored | 0 | 1 of 1 | 430 | 39.9 |
| `save` | 0 | 1 of 1 | 433 | 39.0 |
| `seal` | 0 | 1 of 1 | 429 | 38.9 |
| `jump` | 0 | 1 of 1 | 432 | 40.1 |
| `early-hold` | 0 | 1 of 1 | 431 | 43.4 |
| `read-plan` | 0 | 1 of 1 | 440 | 43.3 |
| `mark-used` | 0 | 1 of 1 | 429 | 41.5 |
| `boot-hold` | 0 | 1 of 1 | 429 | 41.1 |
| `modules` | 0 | 1 of 1 | 436 | 38.7 |
| `settings` | 0 | 1 of 1 | 430 | 43.2 |
| `state` | 0 | 1 of 1 | 429 | 37.9 |
| `flannel` | 0 | 1 of 1 | 422 | 40.0 |
| `mounts` | 0 | 1 of 1 | 428 | 40.7 |
| `tmpfs` | 0 | 1 of 1 | 423 | 43.2 |
| `binds` | 0 | 1 of 1 | 430 | 40.8 |
| `network` | 0 | 1 of 1 | 425 | 40.2 |
| `forwarding` | 0 | 1 of 1 | 436 | 39.4 |
| `iptables` | 0 | 1 of 1 | 432 | 41.5 |
| `conntrack` | 0 | 1 of 1 | 425 | 39.0 |
| `sandboxes` | 0 | 1 of 1 | 434 | 39.9 |
| `containers` | 0 | 1 of 1 | 434 | 38.6 |
| `containers` | 2 | 1 of 1 | 469 | 40.0 |
| `cgroups` | 0 | 1 of 1 | 435 | 40.5 |
| `compare` | 0 | 1 of 1 | 434 | 39.3 |
| `end-work` | 0 | 1 of 1 | 433 | 40.1 |
| `wait-address` | 0 | 1 of 1 | 435 | 41.0 |
| `open` | 0 | 1 of 1 | 432 | 39.8 |
| `nudge` | 0 | 1 of 1 | 425 | 41.3 |
| `mark-done` | 0 | 1 of 1 | 439 | 39.4 |
| `delete` | 0 | 1 of 1 | 435 | 39.7 |
| `record` | 0 | 1 of 1 | 436 | 40.7 |
| `close-pipes` | 0 | 1 of 1 | 443 | 44.4 |
| `after`: a finished swap | 20 | 3 of 3 | 1317 to 1337 | 39.3 to 42.6 |
<!-- end -->

### Pods that keep something unusual

Four more pods beside the nine ([odd.yaml](../lab/guest/odd.yaml), run by [odd.sh](../lab/k3s/odd.sh)): an open file of 16 MiB that is already deleted, a file on a volume in memory, and bytes that wait between two sockets; a System V semaphore and a message queue, in a pod with two helper containers; network settings that the kernel takes only in the right order; a program that ends as soon as it is back.

| Build | Machine | Result |
|---|---|---|
| before the last review | ARM | the settings made the restore fail, and all pods were started again: [raw](../results/raw/odd-pods/before-the-fix.txt) |
| after it | ARM | all as before: [raw](../results/raw/odd-pods/after-the-fix.txt). The one line `BAD` there is a mistake of the check, since corrected |
| after it | ARM | a pod that asks for such a setting in its spec, as before: [raw](../results/raw/odd-pods/range-after-the-fix.txt) |

Two pods that talk to each other all the time are a run of their own, with a slow restore: 10.6 and 12.3 s of silence with the build before, 0.1 and 1.0 s with the one after it ([finding](FINDINGS.md#the-client-waits-longer-than-the-machine-is-away)).

One fault of the older build could not be shown this way. It brought the semaphore back in any order, and still went well [in 4 of 4 tries](../results/raw/odd-pods/semaphore-before-the-fix.txt). Only a unit test shows it.

### Runs that were not good

<!-- bad -->
| Run | What the judge said |
|---|---|
| [x86_64-busy-1](../results/raw-k3s/x86_64-busy-1) | same boot; same kernel; kernel 7.3.11-300.fc45.x86_64, wanted 7.2.11-300.fc45.x86_64; the tool itself says: {'result': 'the last swap did not end in mark-done: failed before the jump: save: save the pods into /var/lib/kernel-swap: save pod default/podinfo-67ffbb5f6b-n8874, container "podinfo" 71930f |
| [aarch64-swap-1](../results/raw-k3s/aarch64-swap-1) | log lines [first, last, how many] [1, 67, 67] became [1, 275, 269]; push: slow 9 more times; memory checksum not read before and after; held connections ['push'] |
| [aarch64-swap-2](../results/raw-k3s/aarch64-swap-2) | not the expected pods before; log lines [first, last, how many] [1, 633, 621] became [1, 191, 191] |
| [aarch64-busy-1](../results/raw-k3s/aarch64-busy-1) | memory: waited 102.015 s; podinfo: waited 102.549 s; valkey: waited 103.544 s; postgres: waited 102.551 s; push: waited 101.111 s |
| [aarch64-kill-seal-1](../results/raw-k3s/aarch64-kill-seal-1) | memory: slow 3 more times; podinfo: slow 3 more times; valkey: slow 2 more times; postgres: slow 3 more times; push: slow 5 more times; memory checksum not read before and after |
| [aarch64-swap-5](../results/raw-k3s/aarch64-swap-5) | memory checksum not read before and after |
| [aarch64-swap-6](../results/raw-k3s/aarch64-swap-6) | push: slow 1 more times; memory checksum not read before and after |
| [aarch64-fail-save-1](../results/raw-k3s/aarch64-fail-save-1) | memory: no gap at the swap; memory: slow 1 more times; podinfo: no gap at the swap; podinfo: slow 1 more times; valkey: no gap at the swap; valkey: slow 1 more times; postgres: no gap at the swap; postgres: slow 1 more times; push: no gap at the swap; push: slow 1 more times; memory: new connections |
| [aarch64-swap-8](../results/raw-k3s/aarch64-swap-8) | memory: slow 1 more times; podinfo: slow 1 more times; valkey: slow 1 more times; postgres: slow 1 more times; push: slow 1 more times |
| [x86_64-kill-stop-k3s-1](../results/raw-k3s/x86_64-kill-stop-k3s-1) | memory: no gap at the swap; podinfo: no gap at the swap; valkey: no gap at the swap; postgres: no gap at the swap; push: no gap at the swap; memory: new connections []; podinfo: new connections []; valkey: new connections []; postgres: new connections [] |
<!-- end -->

What was behind them. Two were faults of the tool, and both are corrected:

- *x86_64-busy-1*: the save of podinfo failed, so the tool took everything back and the pods went on in the old kernel. Cause: the swap before it had lost the pod's log without a word ([finding](FINDINGS.md)). The judge looks at every container's output since.
- *aarch64-swap-1*: 6 of 275 log lines were gone. They waited in a pipe when k3s had stopped, and a pipe is memory of the old kernel. They are saved with the pods since.

The others were the lab:

- *aarch64-swap-1* also, *aarch64-kill-seal-1*, *aarch64-swap-5* and *-6*: the client's last question for the checksum of the 500 MiB had 5 s, too little on this busy Mac. It has 60 s since. In the same runs the connections answered slowly several times.
- *aarch64-busy-1*: every pod was the same and every connection lived, but the clients waited 101 to 104 s, above the judge's limit. From the pause to the jump took 50 s, because eight programs wrote to the same slow disk as the images.
- *aarch64-swap-2*: it began while the test pod was being replaced, so two of them were there before.
- *aarch64-fail-save-1* and *x86_64-kill-stop-k3s-1*: the tool did what it should. The judge wanted to see a gap in the answers, and there was none, because the tool gave up before or just after it paused the pods. The judge now takes the tool's own report, or the count of programs that were killed, as the proof.
- *aarch64-swap-8*: all five connections stood still for 1.3 s once more, two minutes after the swap. My own tests ran on the Mac at that moment. Whether they were the cause is not proven. The client now notes when its own computer stands still.

## Verdict on the stop rules

| Rule | Hit? | Why |
|---|---|---|
| 1. Several CPUs cannot work because of the method | **No** | x86 with 1, 2 and 4 CPUs: every run good. ARM with 4 CPUs works on a QEMU with a [small fix](../patches/README.md). The failure seen earlier was QEMU's, see [FINDINGS.md](FINDINGS.md) |
| 2. 8 GB takes over 30 s on a disk that does 1 GB/s, and nothing brings it down | **No** | Estimates above. On a disk of 0.1 to 0.3 GB/s it does take longer than 30 s, measured |
| 3. A free tool already keeps pods and their memory through a kernel change | **No** | Not found in my search on 31 December 2026. Nearest: nvwa and kmorph, see [DESIGN.md](DESIGN.md) |
