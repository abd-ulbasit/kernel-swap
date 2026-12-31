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

## Verdict on the stop rules

| Rule | Hit? | Why |
|---|---|---|
| 1. Several CPUs cannot work because of the method | **No** | x86 with 1, 2 and 4 CPUs: every run good. ARM with 4 CPUs works on a QEMU with a [small fix](../patches/README.md). The failure seen earlier was QEMU's, see [FINDINGS.md](FINDINGS.md) |
| 2. 8 GB takes over 30 s on a disk that does 1 GB/s, and nothing brings it down | **No** | Estimates above. On a disk of 0.1 to 0.3 GB/s it does take longer than 30 s, measured |
| 3. A free tool already keeps pods and their memory through a kernel change | **No** | Not found in my search on 31 December 2026. Nearest: nvwa and kmorph, see [DESIGN.md](DESIGN.md) |
