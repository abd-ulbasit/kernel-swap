# kernel-swap

Change the Linux kernel of a running single-node [k3s](https://k3s.io) machine. The pods keep their memory, their open connections and their restart count.

    kernel-swap check                      # which pods will survive, and what stops a swap here
    kernel-swap prepare                    # once: copies the program and two boot units into place
    kernel-swap swap --to 7.3.11-300.fc45.x86_64
    kernel-swap verify                     # did it end well, and is it still so

`swap` stops k3s and blocks all network traffic of the machine except SSH, DHCP and neighbour discovery. It freezes every pod with [CRIU](https://criu.org), saves it to disk, and starts the other kernel with `kexec`. Before k3s starts there, it brings the same processes back, lets them run only when all are there, and compares them with before: containers, processes, open files, connections, mounts, limits, firewall rules, network and kernel settings. Then it opens the traffic again.

**Status: it works in the test lab, on x86 and ARM, in virtual machines.** It has never run on real hardware. It is a demonstration, not a product: do not use it on a machine you care about. `kernel-swap` is a working name.

The code is written by Claude, an AI model, under the direction of the owner of this repository.

## Results

A k3s node with 9 pods: Traefik, CoreDNS, metrics-server, the load balancer and storage pods of k3s, Postgres, Valkey, podinfo, and a pod with 500 MiB of random memory. A client outside the machine holds five connections open, to Postgres, Valkey, podinfo and the memory pod, one of them through Traefik. It also opens new ones all the time. 4 CPUs each: x86 on GitHub's runners, ARM on one Mac that did other work at the same time. All reboots, kexecs and swaps of one version of the tool, commit `8a129e0`. The code here is newer: since then it lets the programs run only when all are back, and refuses more. Its first runs are in the [results](docs/RESULTS.md#other-versions), the full series is still to come:

<!-- short -->
| Processor | Way | Good runs | Pods untouched | Open connections kept | A new client was refused for (s) | An open one waited (s) | All pods ready after (s) |
|---|---|---|---|---|---|---|---|
| x86_64 | normal reboot | 3 of 3 | 0 of 9 | 0 of 5 | 42.7 to 46.7 |  | 45.0 to 48.0 |
| x86_64 | `kexec`, nothing saved | 3 of 3 | 0 of 9 | 0 of 5 | 37.9 to 43.7 |  | 39.6 to 44.5 |
| x86_64 | **swap** | 12 of 12 | 9 of 9 | 5 of 5 | 13.2 to 19.3 | 15.5 to 20.5 | 19.8 to 26.4 |
| x86_64 | **swap** while eight programs write to the disk, right after a change without load | 1 of 1 | 9 of 9 | 5 of 5 | 74.5 | 76.9 | 83.8 |
| x86_64 | **swap** while eight programs write to the disk, others: first on the machine, or after a run under load | 2 of 2 | 9 of 9 | 5 of 5 | 18.0 to 19.2 | 20.1 to 21.6 | 24.4 to 27.4 |
| aarch64 | **swap** | 3 of 4 | 9 of 9 | 5 of 5 | 24.4 to 40.9; bad: 17.7 | 25.6 to 51.3 | 36.6 to 62.0 |
<!-- end -->

- **A swap is not always quicker than a reboot.** On the runner that also did the reboots, three swaps took 13.2 to 14.4 s. While other programs write to the same disk it took up to 74.5 s, longer than a reboot. The pods stand still while the kernel writes out what those programs keep adding. Right after a change without load, all 8 good x86 swaps under load so far were slow, over all versions: an open connection waited 44 to 88 s. In the 5 others it waited 20 to 30 s.
- What a reboot cannot do at any speed: keep the process, its memory and its open connections.
- Other versions were slower on slower runners: over all 70 good x86 swaps without load a new client was refused for 12.0 to 24.1 s. The older 13 of them did not note this number.
- The ARM run that is not good was begun before all pods were ready.

A swap is good only if every container has the same ID and no restart, the programs at the other end of the five connections are the same processes and lost no answer, the memory has the same checksum, all CPUs run, the firewall rules and logs of the pods are whole, and the tool's own `verify` agrees 2 minutes later ([the judge](lab/k3s/judge.py)).

Also tested:

- The power goes at 31 of the 42 steps, from the save on. It ended well at 30 of them. At `iptables` Traefik did not answer yet when the lab took its last look ([why](docs/RESULTS.md#runs-that-were-not-good)). Before the save only `check` was cut, twice, with other versions. The other nine steps there are not tested this way yet, nor is the clean-up when k3s starts. The machine has to boot normally, with new pods and every row that Postgres had confirmed. "Power" means that the virtual machine is killed. That is milder than a real power cut, which can also lose what a disk had accepted and not yet made safe.
- The tool is killed at several steps, and a pod cannot be brought back.
- A pod cannot be saved. Only 10 of 19 such runs are good so far, all with newer versions. In two a program died, see [below](#if-something-goes-wrong). In three the disk was full after the save and the tool jumped all the same. One of these lost every pod, and in another k3s threw pods out. The tool looks for room before the jump since, and the seven runs with a full disk after that are good. The other four were [faults of the lab](docs/RESULTS.md#runs-that-were-not-good).

Every finished run on a k3s node, also the bad ones and those of other versions, is in [docs/RESULTS.md](docs/RESULTS.md). What failed while the tool was being built is in [docs/FINDINGS.md](docs/FINDINGS.md).

**More memory takes longer.** One program with 8 GiB, in a virtual machine without k3s, was away for 61 s on the runner's slow disk. A disk that does 1 GB/s would need an estimated 22 s. The numbers and the verdict on the rules that would have stopped this project are in the same document.

## If something goes wrong

- **A pod cannot be saved:** `check` knows most reasons and names them, and `swap` refuses before anything is touched. Then a normal reboot is the way. What `check` does not know shows at the save, see the next line.
- **Saving fails half way, a disk reports that it did not take a write, or a disk has too little room for the way back:** the pods wake up and go on. A disk that says nothing at all is another case, see [below](#what-it-does-not-do). They lost seconds, not state. One exception: if somebody kills CRIU itself with `kill -9` while it works inside a program, that program can die, and k3s starts its container again. This happened in [2 of 4 such runs](docs/RESULTS.md#runs-that-were-not-good).
- **Restoring fails, or something is missing afterwards:** everything restored is stopped, and k3s starts the pods anew, as after a normal reboot.
- **The tool is killed before the jump:** nothing restarts by itself. k3s is stopped, the pods stand still and the traffic is blocked until somebody runs `systemctl start k3s`. That wakes the same pods, after a wait if CRIU still saves one of them. The wait ends after 10 minutes and one second for every 5 MB of pod memory. In the tests the lab did this at once.
- **The tool is killed while it restores:** the machine restarts and boots normally.
- **The power goes:** the machine boots normally. The images are never used a second time.
- **The new kernel hangs without a panic:** somebody has to switch the machine off and on.

## What it does not do

- **Refused, with the reason:** pods on the host's network, with IPv6, a second interface, a bandwidth limit, a device, a network volume or a CSI volume, a terminal, their own user namespace, a shared process namespace, `hostPID` or `hostIPC`; two containers of one pod that are connected by a unix socket or that are both attached to System V memory; a hostPath in memory; a volume whose kind the tool does not know, or that is not surely mounted again when the pods come back, such as a disk with `noauto` or `nofail` in fstab or a mount made by hand; extra routes in any table, routing rules or queue settings in a pod; an open log file of the machine; io_uring; a container that is paused, or whose first process has a control group of its own; a connection without window scaling or with TLS in the kernel; a new kernel without its modules; a node with a NetworkPolicy, with nftables rules that `iptables-nft` did not make, with SELinux enforcing, with an images folder that is a link, or with a kernel older than 5.14; an open `kubectl exec`.
- **Refused on Ubuntu and Debian: nearly every pod,** because containerd gives each one an AppArmor profile there, and the tool does not carry it over.
- **Needs:** CRIU 4.3 or a later 4.x, `kexec-tools`, `conntrack`, `nft`, GNU `tar`, and cgroup v2.
- **Go programs that listen with multipath TCP** cannot be saved by CRIU ([issue 2655](https://github.com/checkpoint-restore/criu/issues/2655)). They need `GODEBUG=multipathtcp=0` in their pod spec, and it has to stay there. Setting it restarts the pod once. [Since Go 1.24](https://go.dev/doc/go1.24#netpkgnet) multipath TCP is the default for listeners, so it hits many pods, also those of k3s itself. The lab sets it.
- **Node.js pods are refused** unless they have a seccomp profile. CRIU cannot save io_uring, and Node.js 22 and 24 open one at every start ([source](https://github.com/nodejs/node/blob/v24.11.0/deps/uv/src/unix/linux.c)). The variable `UV_USE_IO_URING` does not stop that. The way out is `seccompProfile: {type: RuntimeDefault}` in the pod spec: [containerd's default profile](https://github.com/containerd/containerd/blob/main/contrib/seccomp/seccomp_default.go) does not allow io_uring. Traefik and Valkey have this profile on the [recorded node](internal/node/testdata) and survive swaps. No Node.js pod was run.
- **Connections from pods to the Kubernetes API are cut**, because k3s itself restarts. The pods connect again.
- **A program that ends by itself while k3s is away** is shown as failed with code 255. The same happens in a plain restart of k3s ([finding](docs/FINDINGS.md)).
- **A waiting client** normally tries again only after up to twice the time the machine was away. The tool sends the clients outside, and the pods that wait for each other, a packet that ends this wait. That is too many packets when those who wait, times all saved connections, times 12, is more than 200,000. Then nobody gets one, and those who wait do so as before. With no other connections that is the case from 130 clients on. It works for clients on Linux. A client outside that was idle gets the packet too. Its connection stays, but until the next answer it reports an error to a program that asks, and a proxy may then open a new one. On the Mac the other end is the TCP of a user-mode network, and there the packet changed nothing.
- Only k3s with its own containerd and flannel, one node. Tested with k3s 1.37.4, Fedora 45, and kernels 7.2.11 and 7.3.11, both ways.
- **Lost without a word, because CRIU does not know of it:** a Landlock sandbox, a NUMA policy, an I/O priority, keys in a kernel keyring, and the congestion control and `TCP_USER_TIMEOUT` of a connection. Also `tc` filters for incoming packets in a pod. Also a kernel setting of the machine that a pod changed and that is not one of [these twelve](internal/node/settings.go).
- **Not compared afterwards:** limits for huge pages and for disk speed, access lists of files, and which of two whole disks is mounted where.
- **A pod with a second address of scope `link`** passes the check, and then the restore fails and the pods start anew.
- **Another program named `criu`** on the machine: if a save fails, the pods stand still until the time limit for CRIU is over. That limit grows with the memory of the pods: 37 minutes for 8 GB. It can be waited for twice, and a dry run waits too. If a restore fails, that program is killed.
- **A slow disk with ext4 or xfs:** if the first write before the jump needs more than about a minute, the swap gives up and the pods go on.
- **A disk that does not answer at all:** only the last step, the jump, has a limit: two minutes for each command that waits for a disk. After that the machine wakes up again, SSH too. But **the pods go on by themselves only if the disk that hangs is not the one with `/var/lib/kernel-swap` and its log.** On a machine with one disk it is that one. Then the pods stand still, the traffic stays blocked and k3s stays stopped until the disk answers, and Ctrl-C does not help. If it never answers, only a reset is left, and the pods lose their memory. The same if that disk stops answering while the images are written. No other swap starts until a normal reboot, because a write error may have been missed. All this was tested with a pretend disk only.
- **The whole machine can be silent for minutes before the jump, SSH too.** On a slow disk that is about seven minutes at most: one for the freeze, two for each of three writes, ten seconds for the last requests. This is the sum of the limits, it was not measured. Do not switch the machine off before. A hardware watchdog may reset it, which was not tested.
- **Too little room, or a volume that hides another disk below its own folder:** the tool sees that only when the pods stand still already. They lose seconds, not state. Asked is 256 MB on every disk that a pod can write to, so a pod that can write to `/boot` stops every swap if `/boot/efi` is small.
- **A restore has 30 minutes at most, and one container 15,** also if it is very large. After that k3s starts the pods anew.
- Faults that are known and not repaired yet are in [docs/KNOWN-FAULTS.md](docs/KNOWN-FAULTS.md).
- Not tested: real hardware, GPUs, more than 500 MiB in pods of a k3s node, other distributions, a connection that a pod opened to a computer outside.

## Try it

The program itself: `CGO_ENABLED=0 go build ./cmd/kernel-swap`.

The lab needs a Linux machine with KVM, QEMU, `qemu-img`, `genisoimage`, `dnsmasq`, `jq`, `curl`, Python 3 and Go. The kernels change only inside a throwaway virtual machine. [lab/runner.sh](lab/runner.sh) changes the machine around it too: a network device, firewall rules, `dnsmasq` and the rights of `/dev/kvm`. So use one that you can throw away.

1. [.github/workflows/x86-kvm.yml](.github/workflows/x86-kvm.yml) downloads the Fedora image, checks it and builds the disk in `vm/`.
2. [.github/workflows/k3s.yml](.github/workflows/k3s.yml) starts the machine, sets up k3s with the pods above, installs the tool and runs a series.

When such a node runs, this shows one swap from the outside, in about two minutes:

    GUEST=192.168.127.2 SSHPORT=22 python3 -I lab/k3s/demo.py 192.168.127.2

Several CPUs on ARM need a corrected QEMU. The fault is in QEMU, not in the method ([finding](docs/FINDINGS.md), [patch](patches/README.md)).

## Read more

- [docs/DESIGN.md](docs/DESIGN.md): the steps, what happens if each one fails, and how a test could fool us.
- [docs/FINDINGS.md](docs/FINDINGS.md): what looked right and was not. Small stories, most with their raw output.
- [docs/RESULTS.md](docs/RESULTS.md): every run. [docs/CODE.md](docs/CODE.md): the packages. [docs/MEMORY.md](docs/MEMORY.md): ways to keep memory without a copy.

## Who did this before

The method is not new.

- [KUP](https://www.usenix.org/conference/atc16/technical-sessions/presentation/kashyap) (USENIX ATC 2016) saves the programs of a machine, changes the kernel in place and brings them back, with large programs such as memcached and MySQL.
- [CRIU](https://criu.org) freezes and restores processes, and its page [Seamless kernel upgrade](https://criu.org/Seamless_kernel_upgrade) describes this use, also for containers. What is added here is the work around it for the pods of a k3s node.
- [nvwa](https://atomgit.com/openeuler/nvwa) from openEuler does CRIU plus kexec for chosen processes and services of openEuler. Its last code change was in January 2023. Its code and documents do not mention pods.
- [kmorph](https://github.com/multikernel/kmorph) swaps kernels without a reboot. It can start standby copies of services in the new kernel before the old one goes. What a program kept in memory is lost, as its README says.
- [Epitaph](https://github.com/GustavoWidman/epitaph-os) says it keeps programs through an update of its own kernel, which is not Linux.
- [Paguro](https://github.com/DPicillo/paguro) moves running pods to another node.

A free tool that keeps Kubernetes pods and their memory in place through a Linux kernel change was not found in a search on 31 December 2026.

## Licence

Apache 2.0, see [LICENSE](LICENSE). The two files in [patches](patches/README.md) change other projects and carry those projects' licences.
