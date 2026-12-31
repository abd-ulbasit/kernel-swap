# Can memory stay in place?

31 December 2026. Marks: **[run]** measured here, **[src]** read in source, **[page]** read on a page, **[guess]** a guess.

## Short answer

- **Shared memory can.** Ordinary shared memory stays where it is through a change between two unchanged Fedora kernels. [run] Postgres keeps its big buffer in such memory. [page]
- **Private memory cannot**, as far as we found. It has to be copied: to disk, or to other memory. [src]
- CRIU does not use this yet. [Pull request 3152](https://github.com/checkpoint-restore/criu/pull/3152) uses the same kernel interface for its images, which means copying the memory once more. It is open. [src]

## Shared memory in place

The kernel's live update interface (`/dev/liveupdate`, options `kho=on liveupdate=on`) hands files in memory to the next kernel. It takes any memory file without a name, not only those made with `memfd_create`. That includes `MAP_SHARED|MAP_ANONYMOUS` memory, opened through `/proc/PID/map_files`. [src, run]

| Memory | Hand over | Take back | Extra memory | Checksum | Good runs | Raw |
|---|---|---|---|---|---|---|
| 256 MiB | 15 ms | 46 ms | 0 MiB | same | 1 of 1 | [inplace-arm-256m](../results/raw/inplace-arm-256m) |
| 1,024 MiB | 131 to 166 ms | 132 to 171 ms | up to 4 MiB | same | 2 of 2 | [inplace-arm-1024m](../results/raw/inplace-arm-1024m) |

ARM, between 7.2.11 and 7.3.11 in both directions. One more run at 1,024 MiB handed over in 66 ms with 9 MiB extra, and was then cut short by hand, so it is not in the table. Repeat it with `lab/inplace.sh`.

**Limits:** the interface's format changes between kernel versions, so not every pair of kernels fits. [src] No huge pages. [src] Files with a name in `/dev/shm` are refused. [src] A program that restores this way needs new code in CRIU. [src]

## Which distributions have it

| Kernel | `KEXEC_HANDOVER`, `LIVEUPDATE`, `LIVEUPDATE_MEMFD` | Source |
|---|---|---|
| Fedora 45, 7.3.11, x86-64 and ARM | yes, off until `kho=on` | [config](https://src.fedoraproject.org/rpms/kernel/raw/f45/f/kernel-x86_64-fedora.config) |
| Ubuntu 26.04, 7.0.0-56 | yes, handover on by default | package `linux-buildinfo-7.0.0-56-generic` |
| Ubuntu 26.10, 7.3.0-27 | yes, off until `kho=on` | package `linux-buildinfo-7.3.0-27-generic` |
| Debian 13, 6.12, and Debian testing, 7.3.11 | no | packages `linux-config-6.12`, `linux-config-7.3` |
| CentOS Stream 10, 6.12 | no | [config](https://gitlab.com/redhat/centos-stream/rpms/kernel/-/raw/c10s/kernel-x86_64-rhel.config) |

## Ways to carry private memory

| Way | Spare memory | Unchanged kernel and tools? | Note |
|---|---|---|---|
| Disk, read back at once | none | yes | The base way. Time grows with size |
| Disk, read back on demand (`lazy-pages`) | none | yes for CRIU and runc | Only private memory. The program runs before its memory is back [src] |
| Copy most of it before the pause (`pre-dump`) | none | x86 only | ARM kernels cannot track changed pages this way [src] |
| Copy into memory files, hand those over | as much as the largest pod | no | Pull request 3152 |
| A fixed area of memory that looks like a disk | all pod memory, always | x86 only | Not tried |

Measured so far: the first three, on x86, see [RESULTS.md](RESULTS.md). At 5,000 MiB and 1 GB/s the machine was away for 17.5 to 17.8 s with the first, 12.4 to 13.1 s with the second and 12.9 to 13.0 s with the third.
