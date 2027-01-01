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

A k3s node with 9 pods: Traefik, CoreDNS, metrics-server, the load balancer and storage pods of k3s, Postgres, Valkey, podinfo, and a pod with 500 MiB of random memory. A client outside the machine holds five connections open, to Postgres, Valkey, podinfo and the memory pod, one of them through Traefik. It also opens new ones all the time. 4 CPUs, on GitHub's x86 runners. These are all reboots, kexecs and swaps of one version of the tool, commit `9f3f9d8`, on 1 January 2027. Which runs to make and what may be said about them was [written down](docs/FINAL-SERIES.md) before any result was read, except for two of the ten reboots without load, which came later with a group of power cuts:

<!-- short -->
| Processor | Way | Good runs | Pods untouched | Open connections kept | A new client was refused for (s) | An open one waited (s) | All pods ready after (s) |
|---|---|---|---|---|---|---|---|
| x86_64 | normal reboot | 10 of 10 | 0 of 9 | 0 of 5 | 41.7 to 52.2 |  | 43.5 to 57.1 |
| x86_64 | `kexec`, nothing saved | 8 of 8 | 0 of 9 | 0 of 5 | 35.8 to 46.3 |  | 41.6 to 46.2 |
| x86_64 | **swap** | 20 of 20 | 9 of 9 | 5 of 5 | 16.8 to 24.0 | 18.2 to 25.4 | 23.5 to 34.0 |
| x86_64 | reboot while eight programs write to the disk | 10 of 10 | 0 of 9 | 0 of 5 | 37.9 to 48.7 |  | 42.9 to 49.7 |
| x86_64 | `kexec` while eight programs write to the disk | 9 of 9 | 0 of 9 | 0 of 5 | 35.9 to 44.2 |  | 40.1 to 44.8 |
| x86_64 | **swap** while eight programs write to the disk, right after a change without load | 7 of 7 | 9 of 9 | 5 of 5 | 20.5 to 74.5 | 22.9 to 77.2 | 30.5 to 84.3 |
| x86_64 | **swap** while eight programs write to the disk, others: first on the machine, or after a run under load | 5 of 5 | 9 of 9 | 5 of 5 | 16.8 to 20.4 | 19.3 to 22.3 | 25.2 to 27.3 |
<!-- end -->

- **The pods lived on in all 32 swaps:** the same processes, the same memory, and all five open connections. A reboot cannot do that at any speed.
- **Without load a swap was quicker than a reboot.** New clients were refused for 16.8 to 24.0 s, against 41.7 to 52.2 s.
- **While other programs write to the same disk it was often quicker, but two swaps took 67 and 75 s, longer than every reboot.** The other 10 of 12 took 16.8 to 31.3 s, and the reboots 37.9 to 48.7 s. Right after a change without load 5 of 7 were quick, otherwise all 5. In the two slow ones the tool waited 50 and 59 s for the disk while the pods stood still. All such slow swaps began in kernel 7.3.11, and nearly all were the first under load on their machine. Why is [not known](docs/FINDINGS.md#a-swap-under-load-can-wait-a-minute-for-the-disk).
- **After these runs seven known faults were repaired.** The repaired version, `790d4f6`, has [a table of its own](docs/RESULTS.md#the-repaired-version) from a smaller series: all 15 swaps kept every pod and every connection, and after a power cut at each of the 43 steps the machine came back with every row that Postgres had confirmed. Thirteen of these cuts were made [in a second run](docs/RESULTS.md#the-power-goes-at-each-step), because the lab could not start its machine again in the first. So the bar was not fully met. Also, one of five tests in which the swap had to fail before the jump was bad, see [below](#if-something-goes-wrong). The slowest swap under load took 75.7 s, by our rule "slower" than the 74.5 s in the table above.
- The same code as in the table above ran once before, as a trial of 9 runs (`4670178`). There a swap under load took 75.7 s and a reboot under load 48.9 s.
- **ARM works too,** on a virtual machine with 4 CPUs on one Mac that did other work at the same time. Those runs are of [earlier versions](docs/RESULTS.md#other-versions).

A swap is good only if every container has the same ID and no restart, the programs at the other end of the five connections are the same processes and lost no answer, the memory has the same checksum, all CPUs run, the firewall rules and logs of the pods are whole, and the tool's own `verify` agrees 2 minutes later ([the judge](lab/k3s/judge.py)).

Also tested:

- **The power goes at each of the 43 steps of a swap.** The machine has to boot normally, with new pods and every row that Postgres had confirmed. It did at 42 steps. At `end-work` the lab cut 0.01 s too late, so that one counts as bad, although the node came back whole. **Seven more runs are bad because no power was cut at all:** an earlier cut had taken the tool itself from the disk, where the lab had not made it safe, and then no swap began ([the whole story](docs/RESULTS.md#runs-that-were-not-good)). These seven cuts were made once more, and went well. `prepare` had a fault of its own here: a power cut soon after it could undo it. That is [repaired](docs/KNOWN-FAULTS.md): in 120 such cuts on 10 fresh machines the repaired version lost nothing, the old one lost its units in 48 of 48. "Power" means that the virtual machine is killed. That is milder than a real power cut, which can also lose what a disk had accepted and not yet made safe.
- The tool is killed while it restores, and a pod cannot be brought back. All four kills and the one failed restore of this version ended with new pods, and with every row that Postgres had confirmed.
- A pod cannot be saved. Only 15 of 25 such runs over all versions are good. The three of `9f3f9d8` are, and two of the three of the repaired version. In three the lab killed CRIU inside a pod, and a container was lost, see [below](#if-something-goes-wrong). In three the disk was full after the save and the tool jumped all the same. One of these lost every pod, and in another k3s threw pods out. The tool looks for room before the jump since, and all eleven runs with a full disk after that are good. The other four were [faults of the lab](docs/RESULTS.md#runs-that-were-not-good).

Every finished run on a k3s node, also the bad ones and those of other versions, is in [docs/RESULTS.md](docs/RESULTS.md). What failed while the tool was being built is in [docs/FINDINGS.md](docs/FINDINGS.md).

**More memory takes longer.** One program with 8 GiB, in a virtual machine without k3s, was away for 61 s on the runner's slow disk. A disk that does 1 GB/s would need an estimated 22 s. Its client waited for 102 s. The numbers and the verdict on the rules that would have stopped this project are in [docs/RESULTS.md](docs/RESULTS.md).

## If something goes wrong

- **A pod cannot be saved:** `check` knows most reasons and names them, and `swap` refuses before anything is touched. Then a normal reboot is the way. What `check` does not know shows at the save, see the next line.
- **Saving fails half way, a disk reports that it did not take a write, or a disk has too little room for the way back:** the pods wake up and go on. A disk that says nothing at all is another case, see [below](#what-it-does-not-do). They lost seconds, not state. One exception: if somebody kills CRIU itself with `kill -9` while it works inside a pod, a program there can die or lose its open connections, and k3s starts a container again. This happened in [3 of the 6 runs](docs/RESULTS.md#runs-that-were-not-good) in which CRIU was killed while it saved: two of version `8a129e0` and the one of the repaired version. The one of `9f3f9d8` and two of versions between them went well.
- **Restoring fails, or something is missing afterwards:** everything restored is stopped, and k3s starts the pods anew, as after a normal reboot.
- **The tool is killed before the jump:** nothing restarts by itself. k3s is stopped, the pods stand still and the traffic is blocked until somebody runs `systemctl start k3s`. That wakes the same pods, after a wait if CRIU still saves one of them. The wait ends after 10 minutes and one second for every 5 MB of pod memory. In the tests the lab did this at once.
- **The tool is killed while it restores:** the machine restarts and boots normally.
- **The power goes:** the machine boots normally, with one exception. The images are never used a second time. The exception comes from the file system: after a power cut [btrfs may refuse the root disk](docs/FINDINGS.md#after-a-power-cut-btrfs-may-refuse-the-root-disk), and then the machine does not start. Beside the final series 3 of 612 cuts left a machine that did not start. No swap had been made on any of them. For two the console shows this cause, for the third it was not kept.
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
- **A disk that stops answering in the last two steps before the jump:** when it has completed nothing for two minutes, the tool gives up, and the pods go on. Tested with a disk of its own for `/var/lib/kernel-swap` and the log: [12 of 12 times](docs/RESULTS.md#a-disk-that-stops-answering) the pods went on after 141 to 152 s while the disk was still dead. Version `9f3f9d8` waited until the disk came back.
  - **Not in the step before, while the pods are saved.** Then pods can stand still until the disk answers, and the traffic can stay blocked. If it never answers, only a reset is left, and the pods lose their memory.
  - **Connections can break in such a pause,** in the tests in 11 of 12. Programs written in Go end a connection after 150 s without an answer, and a pause of about 135 s can be enough for that. Other programs with a short time limit will do the same.
  - k3s starts again only when the disk is back. After a dead disk in the last step no other swap starts until a normal reboot, because a write error may have been missed.
  - Not tested: the system disk itself. There every other program on the machine waits for it too.
- **The whole machine can be silent for minutes before the jump, SSH too.** With a disk that is slow and goes on answering that is about seven minutes at most, and two more if the swap is taken back then. These are limits in the code, they were not measured. With one that answers nothing it was about two and a half. Do not switch the machine off before. A hardware watchdog may reset it, which was not tested.
- **Too little room for the deleted files that a pod still holds open, or a volume that hides another disk below its own folder:** the tool sees that only when the pods stand still already. They lose seconds, not state. Every disk that the pod can write to needs that room. The 256 MB that the tool itself needs are looked for before.
- **A restore has 30 minutes at most, and one container 15,** also if it is very large. After that k3s starts the pods anew.
- Faults that are known, those that are repaired, and how each was tested: [docs/KNOWN-FAULTS.md](docs/KNOWN-FAULTS.md).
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
