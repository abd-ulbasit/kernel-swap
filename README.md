# kernel-swap

Change the Linux kernel under running programs, and let them keep their memory and their open connections.

The steps: freeze a program with [CRIU](https://criu.org), save it to disk, start the other kernel with `kexec`, and bring the same program back. The goal is one command that does this for every pod of a single-node k3s machine.

**Status: the method works in tests with one program. The command for k3s is being built.** `kernel-swap` is a working name. This repository holds the test lab, its raw results, the design and the code.

The code is written by Claude, an AI model, under the direction of the owner of this repository.

## What works so far

One program that stands in for a pod: it holds random memory, a secret token that lives only in memory, a counter, and one open TCP connection to a client outside the machine. A run counts only if all of that is unchanged on the other kernel, with every CPU running and no slow answer to a small request afterwards. Reading all of the memory again is timed but not judged: on the busy test computer it took up to 12 s after a swap, against 0.8 s before.

| Machine | CPUs | Memory | Good runs | Machine away |
|---|---|---|---|---|
| x86, GitHub runner, disk held at 1 GB/s | 4 | 1,000 MiB | 3 of 3 | 9.0 to 9.4 s |
| x86, GitHub runner, disk held at 1 GB/s | 4 | 5,000 MiB | 3 of 3 | 17.5 to 17.8 s |
| the same, copied ahead while the program still runs | 4 | 5,000 MiB | 3 of 3 | 12.9 to 13.0 s |
| x86, GitHub runner, its own slow disk | 4 | 8,192 MiB | 3 of 3 | 61.0 to 61.2 s |
| ARM, QEMU on a busy Mac | 4 | 250 MiB | 6 of 6 | 14.0 to 48.5 s |

All 105 runs, with 1, 2 and 4 CPUs and up to 8 GiB, are in [docs/RESULTS.md](docs/RESULTS.md), with the verdict on the rules that would have stopped this project. About 6 s of each x86 run is the new kernel starting.
For comparison, an ordinary k3s node on the same runners, with eight pods: after a normal reboot all pods were ready again after 45 to 48 s, after `kexec` without saving anything after 43 to 44 s, and all of them had started anew ([results/k3s.csv](results/k3s.csv)).

Shared memory can even stay in place, without a copy: 1 GiB was handed over in under 0.2 s. No program uses that here yet. See [docs/MEMORY.md](docs/MEMORY.md).

Several CPUs on ARM need a corrected QEMU. The fault is in QEMU, not in the method. See [docs/FINDINGS.md](docs/FINDINGS.md).

## What does not work, or was not tested

- Not tested yet: the finished command, real hardware, power cuts in the middle of a swap.
- On a disk of 0.1 to 0.3 GB/s, 8 GiB of memory took 39 to 61 s. The disk decides.
- Go programs that listen with multipath TCP cannot be saved by CRIU ([issue 2655](https://github.com/checkpoint-restore/criu/issues/2655)).
- A client can wait up to twice as long as the machine is away, because TCP doubles the time between its retries. For Linux clients there is a way to end that wait at once, see [docs/FINDINGS.md](docs/FINDINGS.md).
- Do not use this on a machine you care about.

## Run it

Needs a Linux machine with KVM or a Mac with Apple silicon, QEMU, `qemu-img`, Python 3 and Go. Everything dangerous happens inside a throwaway virtual machine.

    lab/prepare.sh x86_64 4 4096                       # once: download, install the second kernel
    NET=gv lab/matrix.sh x86_64 4096 3 4:500:disk:private   # three swaps with 4 CPUs and 500 MiB

The exact steps on a fresh Linux machine are in [.github/workflows/x86-kvm.yml](.github/workflows/x86-kvm.yml).

## Who did this before

The idea is not new.

- [CRIU](https://criu.org) freezes and restores processes. This project adds nothing to that part.
- [nvwa](https://atomgit.com/openeuler/nvwa) from openEuler does CRIU plus kexec for chosen processes and services of openEuler. Its last code change was in January 2023. Its code and documents do not mention pods.
- [kmorph](https://github.com/multikernel/kmorph) swaps kernels without a reboot. It can start standby copies of services in the new kernel before the old one goes. What a program kept in memory is lost, as its README says.
- [Epitaph](https://github.com/GustavoWidman/epitaph-os) says it keeps programs through an update of its own kernel, which is not Linux.
- [Paguro](https://github.com/DPicillo/paguro) moves running pods to another node.

A free tool that keeps Kubernetes pods and their memory in place through a Linux kernel change was not found in a search on 31 December 2026.

## Licence

Apache 2.0, see [LICENSE](LICENSE). The two files in [patches](patches/README.md) change other projects and carry those projects' licences.
