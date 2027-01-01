# kernel-swap

Change the Linux kernel of a running single-node [k3s](https://k3s.io) machine. The pods keep their memory, their open connections and their restart count.

    kernel-swap check                      # which pods will survive, and what stops a swap here
    kernel-swap prepare                    # once: installs two boot units
    kernel-swap swap --to 7.3.11-300.fc45.x86_64
    kernel-swap verify                     # did it end well, and is it still so

`swap` blocks the pods' traffic, freezes every pod with [CRIU](https://criu.org), saves it to disk, and starts the other kernel with `kexec`. Before k3s starts there, it brings the same processes back, compares about everything it can see with before, and opens the traffic again.

**Status: it works in the test lab, on x86 and ARM, in virtual machines.** It has never run on real hardware. It is a demonstration, not a product: do not use it on a machine you care about. `kernel-swap` is a working name.

The code is written by Claude, an AI model, under the direction of the owner of this repository.

## Results

A k3s node with 9 pods: Traefik, CoreDNS, metrics-server, the load balancer and storage pods of k3s, Postgres, Valkey, podinfo, and a pod with 500 MiB of random memory. A client outside the machine holds five connections open, to Postgres, Valkey, podinfo and the memory pod, one of them through Traefik. It also opens new ones all the time. x86, 4 CPUs, GitHub's runners:

<!-- short -->
| Processor | Way | Good runs | Pods untouched | Open connections kept | A new client was refused for (s) | An open one waited (s) | All pods ready after (s) |
|---|---|---|---|---|---|---|---|
| x86_64 | normal reboot | 6 of 6 | 0 of 9 | 0 of 5 | 80.6 to 83.8 |  | 45.2 to 88.6 |
| x86_64 | `kexec`, nothing saved | 6 of 6 | 0 of 9 | 0 of 5 | 77.6 to 84.8 |  | 43.1 to 86.4 |
| x86_64 | **swap** | 41 of 41 | 9 of 9 | 5 of 5, in 1 older run 4 of 4 | 12.0 to 20.5 | 11.6 to 22.0 | 18.3 to 32.2 |
<!-- end -->

A swap is good only if every container has the same ID and no restart, the programs at the other end of the five connections are the same processes and lost no answer, the memory has the same checksum, all CPUs run, the firewall rules and logs of the pods are whole, and the tool's own `verify` agrees 2 minutes later ([the judge](lab/k3s/judge.py)).

Also tested: the power goes at each step, the tool is killed at several steps, and a pod that cannot be brought back. Each time the machine has to end as after a normal reboot, with every row that Postgres had confirmed. All runs, also the bad ones, are in [docs/RESULTS.md](docs/RESULTS.md).

**More memory takes longer.** One program with 8 GiB was away for 61 s on the runner's slow disk. A disk that does 1 GB/s would need an estimated 22 s. The numbers and the verdict on the rules that would have stopped this project are in the same document.

## If something goes wrong

- **A pod cannot be saved:** `check` says so with the reason, and `swap` refuses before anything is touched. Then a normal reboot is the way.
- **Saving fails half way:** the pods wake up and go on. They lost seconds, not state. One exception: if somebody kills CRIU itself with `kill -9` while it works inside a program, that program can die, and k3s starts its container again ([seen once](docs/RESULTS.md#runs-that-were-not-good)).
- **Restoring fails, or something is missing afterwards:** everything restored is stopped, and k3s starts the pods anew, as after a normal reboot.
- **The power goes, or the tool is killed:** the images are never used a second time. The machine boots normally.
- **The new kernel hangs without a panic:** somebody has to switch the machine off and on.

## What it does not do

- **Refused, with the reason:** pods on the host's network, with IPv6, a second interface, a bandwidth limit, a device, a network volume or a CSI volume, a terminal, their own user namespace, a shared process namespace, `hostPID` or `hostIPC`; two containers of one pod that are connected by a unix socket or that are both attached to System V memory; a hostPath in memory; a node with a NetworkPolicy, with SELinux enforcing, or with a kernel older than 5.14; an open `kubectl exec`.
- **Go programs that listen with multipath TCP** cannot be saved by CRIU ([issue 2655](https://github.com/checkpoint-restore/criu/issues/2655)). They need one restart with `GODEBUG=multipathtcp=0` first. [Since Go 1.24](https://go.dev/doc/go1.24#netpkgnet) this is the default, so it hits many pods, also those of k3s itself. The lab does this.
- **Connections from pods to the Kubernetes API are cut**, because k3s itself restarts. The pods connect again.
- **A program that ends by itself while k3s is away** is shown as failed with code 255. The same happens in a plain restart of k3s ([finding](docs/FINDINGS.md)).
- **A waiting client** normally tries again only after up to twice the time the machine was away. The tool sends the clients outside, and the pods that wait for each other, a packet that ends this wait. With more than 129 saved connections there can be too many packets, and then those who wait do so as before. It works for clients on Linux. A client outside that was idle gets the packet too. Its connection stays, but until the next answer it reports an error to a program that asks, and a proxy may then open a new one. On the Mac the other end is the TCP of a user-mode network, and there the packet changed nothing.
- Only k3s with its own containerd and flannel, one node. Tested with k3s 1.37.4, Fedora 45, and kernels 7.2.11 and 7.3.11, both ways.
- Not tested: real hardware, GPUs, more than 500 MiB in pods of a k3s node, other distributions.

## Try it

Needs a Linux machine with KVM or a Mac with Apple silicon, QEMU, `qemu-img`, Python 3 and Go. Everything dangerous happens inside a throwaway virtual machine.
[.github/workflows/k3s.yml](.github/workflows/k3s.yml) has every step for a fresh Linux machine: it starts the machine, sets up k3s with the pods above, installs the tool and runs a series.

When such a node runs, this shows one swap from the outside, in about two minutes:

    python3 -I lab/k3s/demo.py 192.168.127.2

Several CPUs on ARM need a corrected QEMU. The fault is in QEMU, not in the method ([finding](docs/FINDINGS.md), [patch](patches/README.md)).

## Read more

- [docs/DESIGN.md](docs/DESIGN.md): the steps, what happens if each one fails, and how a test could fool us.
- [docs/FINDINGS.md](docs/FINDINGS.md): what looked right and was not. Eleven small stories, each with its raw output.
- [docs/RESULTS.md](docs/RESULTS.md): every run. [docs/CODE.md](docs/CODE.md): the packages. [docs/MEMORY.md](docs/MEMORY.md): ways to keep memory without a copy.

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
