# Design: new kernel, same pods

31 December 2026, brought up to date on 1 January 2027. Working name `kernel-swap`. A second agent attacked draft 1 (12 findings, answers at the end). Four more reviews attacked the code.

## Goal

One command on a single-node k3s machine. It freezes every pod with CRIU, starts another kernel with kexec, and brings the
same pods back: same container, same memory, same open client connections, no added restart. If a pod cannot be saved, the
command says so before anything is frozen, and offers a normal reboot. A demonstration, not a product.

**Not in scope:** GPUs, Calico, Cilium, CRI-O, Docker, more than one node, managed clusters, hardware that does not survive kexec,
SELinux in enforcing mode, saving some pods and restarting others. No claim to be safe for a production database.

**Refused, with the reason, before anything is touched:** pods on the host's network, with their own user namespace, a device, a network volume or a volume of a storage driver (only k3s mounts those);
pods with IPv6, a second interface, a bandwidth limit or nftables rules of their own; containers that share a namespace with one other container (`kubectl debug --target`), or their processes with all (`shareProcessNamespace`); `hostPID` and `hostIPC`;
a unix socket that leaves its container; two containers attached to System V memory; a hostPath in memory; any kind of mount, special file, route or routing rule that the tool does not know; a mount that somebody made by hand, since nothing makes it again (`internal/check/places.go`); a container whose first process is in a control group of its own; a new kernel that lacks a module the restore needs; an open log of the machine; a container that somebody paused; a node with a NetworkPolicy (its rules use IP sets, which are not carried over); SELinux that enforces now or would at the next boot;
a kernel older than 5.14; an open `kubectl exec`.

**Said openly in the README:** Go programs that listen with multipath TCP cannot be saved ([CRIU issue 2655](https://github.com/checkpoint-restore/criu/issues/2655)).
They need one restart with `GODEBUG=multipathtcp=0` first. Node.js opens an io_uring, which CRIU cannot save, and needs the seccomp profile `RuntimeDefault`. Connections from pods to the Kubernetes API are cut, because k3s itself restarts.

## Three ways to build it

| Way | For | Against |
|---|---|---|
| **A. Shell scripts** around `runc`, `criu`, `kexec` | Quick to start | Hard to test. A failure half way leaves dead pods |
| **B. One Go program** plus two boot units | Each step is tested without a kernel. One plan file drives restore and check | About two weeks. Depends on containerd's folder layout |
| **C. Change k3s, containerd or kubelet** | The clean answer in the long run | Needs upstream agreement. The Kubernetes checkpoint proposal leaves "same pod, same place" out |

**Chosen: B.** Pod memory goes through the **disk**: no spare RAM, no special kernel options, stock CRIU. Alternatives are in
[MEMORY.md](MEMORY.md). They enter the tool only if the measurements say disk is too slow.

## The steps, and what happens if each one fails

1. **Check first.** Every pod gets "will survive" or "will not, because". *Fails: nothing was touched.*
2. **Pause and save.** Block pod traffic. Pause every container, save each one, **keep all of them paused in memory**. *Fails: delete the images, resume the pods, open the traffic. The pods lost seconds, not state.*
3. **Seal.** Sync the images, then write the plan file last, with checksums and a random one-time ID. Then look whether the disks have room for the way back. Every disk that a container can write to needs room for what CRIU saved of deleted files that are still open. The disks of the images, of the kubelet and of the top layers need 256 MB more, and those are asked before the pods are paused too. *Fails: as step 2.*
4. **Jump.** First everything else on the machine is frozen, every file system has to say that it wrote all it had, and the disks have to be quiet, because one disk request on its way can stop the old kernel for ever ([finding](FINDINGS.md)). *Fails: as step 2.* Then the new kernel starts, with the one-time ID and `panic=10` on its command line. This is the point of no return. *Fails: the new kernel restarts the machine after a panic, and it boots normally. If a kernel hangs without a panic, somebody has to switch the machine off and on. Then it boots normally too.*
5. **Restore before k3s starts.** Only if the ID on the command line matches the plan. Mark the plan **used**, and sync that, before any process runs again. CRIU calls a small script when a container is complete and has not run yet. The script freezes it. So no program runs, answers or writes until all of them are back. *Fails: stop everything restored, make sure no process of it is left, start k3s normally. If one is left, restart the machine: two copies of a database on one disk are worse than another reboot.*
6. **Compare, then open traffic.** Read every fact again while traffic is still blocked. The programs run again since the end of step 5 and change things themselves: they drop connections that timed out and open new ones. So only what they cannot have done counts: another container, a lost mount, secret, limit, firewall rule or address translation, a smaller window. *One of these: as step 5.* `kernel-swap verify` compares again at any later time.

**If a disk stops answering** in the steps `seal` or `jump`, the tool does not wait for it for ever. A disk counts as dead when it completes no request for two minutes and the tool's own work gets no further either. Then the work is left behind, because nobody can kill it, and the pods go on. *Not so in the step `save`:* all pods wait there for the time limit of CRIU, and the container that CRIU holds waits until the disk answers. The tool's own small files there have no limit.

**If `kernel-swap` itself is killed** half way, it leaves a mark in `/run`, which ends with the kernel. Killed while the pods were paused: the next start of k3s takes the plan and the loaded kernel away first, waits for a CRIU that still saves, and then wakes the pods. Killed while it restored: nobody knows which pods are whole, so the machine restarts and boots normally. If only CRIU is killed, the tool goes on and takes everything back. But CRIU works with a piece of its own code inside the program it saves. A program that has this code in it at that moment can die, and then k3s starts its container again. Or it lives on and loses its open connections.

k3s stays enabled the whole time. A unit in front of it either restores or destroys the images. So a power cut at any moment ends in a normal boot, and an old image can never meet newer files.

## How each part is tested, and how a test could pass while the thing is wrong

| Part | Test | How it could fool us | Guard |
|---|---|---|---|
| Several CPUs | Three jumps in a row, 1 and 4 CPUs | Counted before the jump | The surviving process reports them on the new kernel |
| Memory | Checksum of all pod memory | A restarted process makes a new one | A random token that lives only in memory, and a counter without holes |
| Connections | A client outside the machine | Open but crawling | Any later reply over 1 s fails the run |
| Logs | A container prints a numbered line each second | `kubectl logs` answers, but lines are missing or none comes after the swap | Line 1 to the last one, none missing, and 60 more than before |
| Pause | How long the machine was away, and how long a client waited | The guest clock jumps. A client's wait moves in steps, because TCP doubles its retry time | One clock outside the machine, both numbers side by side, with the computer's load |
| All pods | Same container ID and restart count | A lost pod drops out of the list | The expected list is fixed outside the machine before the first run |
| Killed tool, failed restore | `kill -9` of the tool, and of CRIU, in the middle of a step | The pods look fine, but some were restored and some started anew | No container from before may be among them |
| Power cuts | Kill the virtual machine at a step | It looks fine but ran twice | Every container is a new one and no image is left. Postgres keeps every committed row |
| Whole tool | Ten swaps in a row | Bad runs are quietly repeated | Every run stays in the table |

**Baselines beside every pause:** a normal reboot, and kexec without saving anything.

## Stop rules

1. Several CPUs cannot work because of the method.
2. **8 GB of pod memory.** Fit a line to the time the machine is away, for sizes up to 1,000 MB, three or more runs each, and use it to predict the largest size that fits. If it misses by more than 15%, publish no 8 GB figure without a real 8 GB run. Stop if the figure is over 30 s on a disk that does 1 GB/s, and no measured alternative brings it under 30 s.
3. A free tool already keeps pods and their memory through a kernel change.

## Earlier work this stands on

The method is not new. [KUP](https://www.usenix.org/conference/atc16/technical-sessions/presentation/kashyap) (USENIX ATC 2016) saves programs, changes the kernel in place and brings them back.
[CRIU](https://criu.org) freezes and restores processes, and describes this use on its page [Seamless kernel upgrade](https://criu.org/Seamless_kernel_upgrade).
[nvwa](https://atomgit.com/openeuler/nvwa) from openEuler
does CRIU plus kexec for chosen processes and services; its last code change was in January 2023, and its code and documents do not mention pods.
[kmorph](https://github.com/multikernel/kmorph) swaps kernels without a reboot. It can start standby copies of services in the new kernel, but what a program kept in memory is lost.
[Paguro](https://github.com/DPicillo/paguro) moves running pods to another node. Not found in my search on 31 December 2026: a free
tool that keeps Kubernetes pods and their memory in place through a Linux kernel change.

## Known traps

Loud ones: a volume mount not rebuilt, shared memory not saved, a leaked firewall table, multipath TCP. Silent ones: CPU weights reset to 100,
lost NAT ports, a 4-byte TCP window. The comparison must catch each silent one, and each is planted in a test.

**A pod is more than its processes.** Found by a third review and by the lab, and carried over too: address translation inside a pod's own network (k3s's load balancer pods do that), and twelve kernel settings of the machine that an init container may have set ([the list](../internal/node/settings.go)).
And its log: lines that wait for k3s in a pipe, which is memory of the old kernel. And the network settings of the pod, which start with the values of the new kernel.
Threads that are tied to certain CPUs, which CRIU does not know of.
And what its containers share: System V memory comes back with one of them, and that one has to be the one that uses it ([finding](FINDINGS.md)).
A setting of the machine that is not on that list, and that a pod changed, is lost. Containers of one pod come back one after the other. Until the last one is there, their loopback is closed, or the first one would be told that nobody listens.

## What the attack changed

Taken: the one-time ID and "used" mark, pods kept paused until the jump, `panic=10`, k3s left enabled, comparing before traffic opens, the token and the fixed pod list,
the kexec baseline, a number in stop rule 2, multipath TCP said openly, no per-pod fallback. Fixed at once: the lab's judge called five kinds of broken swap "ok" (`lab/phases.py`).
Not taken: dropping the QEMU fix. This lab uses only QEMU, so several CPUs on ARM cannot be tested without it.
**Proved since:** runc can save a paused container and leave it paused, and it goes on after a resume ([raw](../results/raw/runc-pause/arm-1.txt), 3 of 3).
