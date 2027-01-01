# Report: a new kernel under running pods

1 January 2027. Measured with version `9f3f9d8` of the tool, only in virtual machines, with one node each. **It is a demonstration: do not use it on a machine you care about.**

After these measurements [seven known faults](docs/KNOWN-FAULTS.md) were repaired. The repaired version, `790d4f6`, was measured in [a smaller series of its own](docs/RESULTS.md#the-repaired-version): 15 of 15 swaps and one power cut at each of the 43 steps were good. When the disk with the images stopped answering in the step `seal` or at the jump, the pods went on by themselves in 12 of 12 runs, but in 11 of these at least one connection to a program written in Go broke. **The bar was not fully met:** one of five swaps that had to fail before the jump did harm, because the lab killed CRIU inside a pod, and 13 of the cuts had to be made in a second run. The slowest swap under load took 75.7 s, a little longer than before. All numbers below belong to `9f3f9d8`.

## The question

A Kubernetes node gets a new Linux kernel by a reboot. Every pod on it ends, and with it its memory and its open connections. Can one command change the kernel and bring back the same pods instead, on a plain k3s node, with free software that exists? And is that quicker than a reboot?

## The answer

**Yes, for the pods it accepts, and on a node with SELinux not enforcing.** In all 32 swaps the same processes went on with the same memory, all five open connections lived, and no pod was restarted.

**It was quicker than a reboot when the disk was quiet, and often quicker when it was busy.** Here "busy" means that eight programs write to the disk, and "load" means the same. Under load 10 of 12 swaps were quicker than every reboot. **The other two took 67 and 75 s, longer than every reboot.** Both were among the 7 swaps that came right after a reboot, a `kexec` or a swap without load on the same machine. Of those 5 of 7 were quicker, and our rules call that "often".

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

Nine pods, one with 500 MiB of random memory, on GitHub's x86 runners. The client runs outside the virtual machine. Every reboot, `kexec`, swap, cut and kill of the series is counted, good or bad. The lists and the rules for "good", "quicker" and "often" were [public](docs/FINAL-SERIES.md) before any result was read. Only the last two machines (two reboots, 17 power cuts) were announced later, because ten cuts had never started. All rows and raw files: [docs/RESULTS.md](docs/RESULTS.md).

- **Clients wait** as long as the table says. The two slow swaps waited 50 and 59 s for the disk while the pods stood still. A trial of the same code just before had a third one, 75.7 s. [Why](docs/FINDINGS.md#a-swap-under-load-can-wait-a-minute-for-the-disk) is not known.
- **When a swap goes wrong after the jump into the new kernel,** or the power goes, the pods are new afterwards, as after a reboot. The exception is a machine that does not start again after a power cut, see below. Counted from the failure, all were ready again in 38 to 53 s after a power cut (47 cuts), in 90 to 94 s after the tool was killed while it restored (4 runs), and in 34 s after one container could not be restored (1 run).
- **When it ends before the jump,** the same pods go on, and new clients were refused for 1 to 4 s (5 runs).
- **Four cases need a person,** and are not in these times. If btrfs refuses the root disk after a power cut, somebody has to repair it, see below. If the tool is killed before the jump, somebody has to start k3s. The lab did that at once. If the new kernel hangs without a panic, somebody has to switch the machine off and on. If the system disk stops answering before the jump, the pods stand still until it answers, and a reset loses their memory. The repaired version helps if the images and the log lie on another disk, and that one stops in the step `seal` or at the jump. For the system disk it was not tested, and the pods may stand still there as before ([known faults](docs/KNOWN-FAULTS.md)).
- **Postgres kept every row it had confirmed** in all 52 cuts and kills. In four of them it had written on for 12 or 20 s after the swap.
- **8 of 59 cuts and kills count as bad.** Once the power went 0.01 s too late. Seven times no power was cut, because no swap began: an earlier cut had taken the tool itself from the disk, where the lab had not made it safe. Made once more, those seven went well. The tool has a share in this: a power cut in the seconds after `kernel-swap prepare` can undo it. In tests beside the series its units were gone after the first such cut [on each of the six machines where they were looked at](docs/FINDINGS.md#a-power-cut-right-after-prepare), and after 7 of 29 later ones. Then no swap is possible until `prepare` has run again. The repaired version lost nothing in [120 such cuts](docs/RESULTS.md#a-power-cut-right-after-prepare-old-against-repaired).
- **After a power cut a machine may not start again.** In the same tests this happened on three machines, and no swap had been made on any of them. The consoles of two show why: btrfs, the file system of the lab's Fedora, cannot replay its log after the cut, and the kernel does not mount the root disk. That is [a fault of btrfs](docs/FINDINGS.md#after-a-power-cut-btrfs-may-refuse-the-root-disk), which others have met too. The console of the third was not kept, so there the same cause is likely and not proven. The tool was installed on all three, a machine without it was not tried. It was 3 of 612 cuts, and none of the 47 in the series.
- **More memory takes longer.** One program with 8 GiB was away for 61 s on a slow disk, and its client waited for 102 s, in an older test without k3s. With a disk of 1 GB/s the program would be away for about 22 s, an [estimate](docs/RESULTS.md#what-would-8-gb-take).

## What it refuses, and what does not work

**A freshly installed Fedora or Ubuntu is refused.** Fedora because SELinux is [enforcing by default](https://docs.fedoraproject.org/en-US/quick-docs/selinux-getting-started/): the lab set it to permissive. Ubuntu and Debian because containerd gives nearly every pod an AppArmor profile there.

`kernel-swap check` names each pod that it cannot bring back, and then the swap is refused before anything is touched. The most common reasons:

- pods on the host's network, with IPv6, with a device, with a network or CSI volume, or with a disk mounted by hand, and all pods of a node with a NetworkPolicy;
- two containers of one pod joined by a unix socket or shared memory, or an open `kubectl exec`;
- Go programs that listen with multipath TCP, which is the default since Go 1.24. They need a setting and one restart first. The lab sets it for its own pods, also for those of k3s;
- Node.js pods without a seccomp profile, because Node.js uses io_uring. None was run here.

Connections from pods to the Kubernetes API are cut. A few things are lost without a word, such as a Landlock sandbox. [The full list](README.md#what-it-does-not-do).

## What was not tested

- **Real hardware.** All of this ran in virtual machines: this series on x86, [earlier versions](docs/RESULTS.md#other-versions) also on ARM. A real server needs longer for a reboot, because of its firmware. How a swap does there is open.
- More than one node, another distribution than Fedora 45, another network than flannel, a GPU, more than 500 MiB in the pods of a k3s node, real load on the databases.
- A real power cut. Here the virtual machine is killed, and its disk keeps all it had accepted.
- The same kernels in each way. Every reboot ended in 7.2.11, every `kexec` in 7.3.11, and the swaps went both ways.
- The long run: these are tens of swaps, not thousands.

## How to repeat it

Fork the repository with all branches. Start the workflow [x86-kvm](.github/workflows/x86-kvm.yml) once, it builds the disk. Then start [k3s node](.github/workflows/k3s.yml) on the branch of the measured version. Three of each took 29 minutes:

    gh workflow run k3s.yml --ref final-9f3f9d8 -f series='["reboot kexec swap reboot kexec swap reboot kexec swap"]'

The lists of all 13 machines are in [docs/FINAL-SERIES.md](docs/FINAL-SERIES.md), our runs are [53095835727](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53095835727), [53097437199](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53097437199) and [53103972700](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53103972700). [judge.py](lab/k3s/judge.py) and [cutjudge.py](lab/k3s/cutjudge.py) say "good" or "bad". Mistakes are planted in them, and a test has to fail for each ([mutate_judge.py](lab/mutate_judge.py)).

## Faults found in other projects

- QEMU on Apple's hypervisor starts a CPU at the wrong place after it was switched off: [QEMU 5329](https://gitlab.com/qemu-project/qemu/-/work_items/5329).
- CRIU brings back a connection that crawls, if the client does not scale its TCP window: [CRIU 3623](https://github.com/checkpoint-restore/criu/issues/3623).

Both have a patch and a test [here](docs/FINDINGS.md). Nobody had answered when this was written.

## Who did this before

The method is not new. [KUP](https://www.usenix.org/conference/atc16/technical-sessions/presentation/kashyap) did it in 2016 for the programs of a machine, and CRIU's page [Seamless kernel upgrade](https://criu.org/Seamless_kernel_upgrade) describes it, also for containers. nvwa, kmorph and Paguro do parts of it ([more](README.md#who-did-this-before)). What is added here is the work around it for the pods of a k3s node, and the measurements. A free tool that does this for Kubernetes pods was not found in a search on 31 December 2026.

The code, the tests and this report are written by Claude, an AI model, under the direction of the owner of this repository.
