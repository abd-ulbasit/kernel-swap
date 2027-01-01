# Findings

Most with their raw output. 

## QEMU on Apple's hypervisor starts a CPU at the wrong place

**What happens:** with QEMU 11.1.3 and `-accel hvf`, a CPU that Linux switched off and on again goes on at the instruction where it was switched off. The guest crashes with `kernel BUG at arch/arm64/kernel/smp.c:385`.
A jump to another kernel does the same thing: the old kernel switches the other CPUs off, the new one switches them on. That is why the new kernel could not start them.

**It is not the swap:** it happens without `kexec` and without CRIU.

**Cause, as far as we can tell:** `arm_set_cpu_on_async_work()` changes QEMU's copy of the registers, but nothing tells QEMU to write that copy back to the hypervisor. One added call, `cpu_synchronize_state()`, in the two functions that start a CPU, repairs it: [the patch](../patches/qemu-11.1.3-hvf-cpu-on.patch).

| Test | QEMU 11.1.3 | With the added call |
|---|---|---|
| CPUs off and on again | one CPU: crashed, 2 of 2 | three CPUs: worked, 3 rounds of 3 |
| Jump to the other kernel, 4 CPUs | crashed while starting CPUs 1 and 2, 1 of 1 | all 4 CPUs, 3 of 3 |
| Whole swap with a restored program, 4 CPUs, 250 MiB | not run | good, 6 of 6 |

Raw: [cpu-hotplug](../results/raw/cpu-hotplug), [jump-arm-4cpu-stock](../results/raw/jump-arm-4cpu-stock), [jump-arm-4cpu-fixed](../results/raw/jump-arm-4cpu-fixed). Repeat the jump with `lab/cpus.sh`. The off and on test is `echo 0`, then `echo 1`, into `/sys/devices/system/cpu/cpu3/online`.
**Not tested:** these tests only reach `arm_set_cpu_on_async_work()`. The same call is added in `arm_set_cpu_on_and_reset_async_work()`, and nothing here ran it.
Reported on 1 January 2027: [QEMU 5329](https://gitlab.com/qemu-project/qemu/-/work_items/5329). No answer yet. The report has one more hint at the cause: `stop` and then `cont` in QEMU's monitor, between off and on, avoids the crash, 3 of 3.

## A restored connection crawls if the client does not scale its TCP window

**What happens:** CRIU brings the connection back and reports no error, but the client may then send only 4 or 5 bytes at a time. In our first whole swap one reply took 78 s ([trial](../results/raw/trial-arm-1cpu-200m-1)).
Clients that scale their window, which is nearly all of them, are not affected. QEMU's own user network does not scale windows, so a test lab meets this easily.

**Cause, as far as we can tell:** CRIU sets the window scale of the new socket only if the old one had one. Without that, the new socket keeps a scale it chose itself. Setting it always repairs it: [the patch](../patches/criu-4.3.1-window.patch).

| CRIU 4.3.1, same source | Client scales | Client may send | Replies in 20 s | Longest wait |
|---|---|---|---|---|
| unpatched | no | 4 or 5 bytes | 51 to 64 | 42 to 53 s |
| patched | no | 65,472 bytes | 346 to 356 | under 0.5 s |
| unpatched | yes | 65,792 bytes | 344 to 370 | 0.7 s |
| patched | yes | 65,792 bytes | 328 to 358 | 0.9 s |

Three valid runs each, four for the third row. An earlier pair of runs with Fedora's own build shows the same ([stock-4.3.1.txt](../results/raw/criu-window/stock-4.3.1.txt)); its good half had one wait of 2.1 s. Raw: [criu-window](../results/raw/criu-window). Repeat it with `lab/guest/window.sh`. One extra run is marked NOT VALID there: the test did not wait for its own server, which is corrected.
The same on x86 with CRIU's development branch of that time, six runs each ([criu-dev-x86_64.txt](../results/raw/criu-window/criu-dev-x86_64.txt), [the workflow](../.github/workflows/criu-window.yml)): unpatched and without scaling the client may send 4 or 5 bytes, and waits 41 to 52 s. Patched, or with scaling, no reply took over 0.5 s.
The measured swaps use a network that scales windows and an unchanged CRIU.
Reported on 1 January 2027: [checkpoint-restore/criu#3623](https://github.com/checkpoint-restore/criu/issues/3623). No answer yet.

## The client waits longer than the machine is away

A client that sends while the machine is away tries again after a time that doubles with each try. So it can stay silent for up to about as long again after the machine is back. In one run the machine was ready and the client still waited 11.7 s.
The waits come in steps for the same reason. Our client waited 25.7, 51.3 or 102.7 s, while the machine was away for anything from 14 to 98 s.
The table therefore has two numbers: `down_s`, how long the machine was away, and `pause_s`, how long the client waited.

**A way to end the wait.** Right after the traffic is open again, the machine sends the client a small ICMP message, "host unreachable", that quotes the client's own unanswered packet. By [RFC 6069](https://www.rfc-editor.org/rfc/rfc6069) the client then takes one doubling back, and Linux sends at once if the shorter time is already over. Twelve of these undo any doubling. CRIU's image holds the number that has to be quoted.

| Test | Without | With | Raw |
|---|---|---|---|
| One kernel, server away for 8, 14 and 21 s | answer 0.1 to 12.3 s after the road was open, 7 runs | 0.1 to 0.5 s, 7 runs | [arm-one-kernel.txt](../results/raw/nudge/arm-one-kernel.txt) |
| k3s, client comes in through a NodePort, away for 9 and 16 s | 3.4 to 10.3 s, 3 runs | 0.1 to 0.7 s, 5 runs | [arm-nodeport.txt](../results/raw/nudge/arm-nodeport.txt) |
| Real jumps on x86, 250 to 5,000 MiB | | every client went on within 0.4 s, 60 runs | [runs-1gb.csv](../results/runs-1gb.csv) |

Only Linux clients were tested. A client behind something that drops ICMP waits as before.
On the Mac the nudge changes nothing. There the machine does not talk to the client itself but to the TCP of `gvproxy`, the program that links the machine to the Mac. An open connection waited for 25.6 to 25.7 s or for 51.2 to 51.3 s in 20 of the 21 ARM swaps that have a number for it, although a new client got an answer after 17.7 to 42.1 s ([k3s.csv](../results/k3s.csv)).

**Pods wait for each other in the same way.** They run again while the tool still keeps all traffic closed, until the last pod is back and compared. What they send to each other in that time is lost, and their waits double too. Two pods that talk all the time, in a swap where the tool was held back for 9 s on purpose, as if another pod needed that long:

| Build | Silence after the traffic was open | Raw |
|---|---|---|
| before | 10.6 and 12.3 s, 2 runs | [talk-before-the-fix.txt](../results/raw/odd-pods/talk-before-the-fix.txt) |
| with the message for pods too | 0.1 and 1.0 s, 2 runs | [talk-after-the-fix.txt](../results/raw/odd-pods/talk-after-the-fix.txt) |

- Up to 3 s can remain after a quick restore: a restored connection tries again after 3 s for the first time, and before that there is no doubling to take back ([packets](../results/raw/odd-pods/talk-packets.txt)).
- The first try failed: k3s's network rules dropped the message. They drop what belongs to no known connection, and the message quoted the packet as the pod wrote it, with the address of a Service. A router on the way sees the packet after the node has changed the addresses. Quoted like that, none of 13 messages was dropped. In the old form 10 of 13 were ([icmp-forms.txt](../results/raw/odd-pods/icmp-forms.txt), made by [icmp-forms.py](../lab/guest/icmp-forms.py)).
- **Only who waits may get the message.** An idle connection accepts it too, and then keeps the error "no route to host" until its next answer ([shown](../results/raw/nudge/soft-error.txt)). A program that asks for errors before it uses a kept connection again, such as [nginx](https://github.com/nginx/nginx/blob/master/src/http/ngx_http_upstream.c), would close a good connection. A second agent saw this in the source of Linux. Inside a pod `ss` shows who waits, so only those ends are told. For a client outside this cannot be seen, and all of them are told.
- Two containers of one pod that talk over `127.0.0.1` are not told. The hold does not close that road.
- Two traps for whoever tests this. The uptime that a restored program reads goes on from the old kernel, because CRIU gives the program its own clock: our first check saw long waits that did not exist. The second check used the time of day, and the time service set the clock back by 1.2 s in the middle of a run. The third one asks the kernel how far the program's clock is ahead.

## After a plain reboot, Kubernetes forgets the CPU weight of pods

Not our finding: [Kubernetes issue 144927](https://github.com/kubernetes/kubernetes/issues/144927), opened on 14 December 2026. It matters here because a swap would save the wrong value and keep it. After a normal reboot every pod group had a CPU weight of 100, whatever the pod asks for. At the next start of k3s the node counted that as 2,537 thousandths of a CPU per pod and threw podinfo out with `OutOfcpu`, on a node that was nearly idle. The tool corrects the weights before it saves anything.

## A pod can lose its own firewall rules and still look untouched

1 January 2027. A swap done by hand on a real k3s node looked perfect: every pod had the same container, no restart and was ready, and the held connections went on. But the load balancer pod of k3s (`svclb-traefik`) had lost all firewall rules inside its own network: [after](../results/raw/pod-firewall/after-hand-swap.txt), and for comparison [a fresh one](../results/raw/pod-firewall/fresh.txt).

- The pod sets these rules once, when it starts. A restored pod does not start again, so nobody puts them back.
- runc gives CRIU the pod's network as something from outside, so CRIU does not save what is in it. The tool has to.
- There are two kinds of rules that cannot see each other, `nft` and `legacy`. The `iptables-save` that k3s brings shows only `legacy`, so it says there are none.
- Port 80 still answered, by another road on the node. So "it answers" was no proof.

A second agent found this by reading the comparison and asking what it does not look at. The tool now saves and compares both kinds, for IPv4 and IPv6, on the node and in every pod network, and the judge of the test runs looks at them without asking the tool.

## A pod can lose its log and still look untouched

1 January 2027. On x86 the first swap was judged good, and the second one failed at the save: CRIU could not find where the output of one container goes ([raw](../results/raw/pod-log/second-swap-x86.json)). So the first swap had broken something without a word. There were two causes, both in this tool:

- **The log ended.** containerd makes a folder with two named pipes for each container, and one more beside it for every `kubectl exec` and every health check that runs a command. The tool took the newest folder. When a health check ran at that moment, it found no pipe there and restored the container with its output going to `/dev/null`. Postgres and podinfo ran on, ready and without a restart, but `kubectl logs` would never have shown a new line.
- **The log had a hole.** Between the stop of k3s and the pause of the pods, programs go on printing. The lines wait in the pipe, which is memory of the old kernel. 6 of 275 numbered lines were gone ([raw](../results/raw/pod-log/hole-arm.txt)).

**What the tool does now:** it looks for the pipes by the container's own ID and refuses a pod without them. It saves what waits in the pipes and puts it back before the program runs again (`internal/output`). It compares what each container prints to. The judge of the test runs reads a log of numbered lines and wants every one.
**Not tested:** what k3s itself has in its hands in the moment it is stopped. That is the same at every restart of k3s.

## Containers of one pod share System V memory, and CRIU cannot bring that back twice

1 January 2027. Every Postgres keeps a small piece of System V shared memory. All containers of a pod share it, because they share the pod's IPC namespace. CRIU writes the whole namespace into the images of each container, and makes all of it at each restore. We ran into both ways to get it wrong:

- With the images of both containers, the second restore ends with "Failed to create shm set: File exists". A Postgres with any helper beside it could not come back.
- With the images of the first container only, a second one that is attached to the memory ends with "Can't find sysv shmem". CRIU knows only the pieces that are in the container's own images ([source](https://github.com/checkpoint-restore/criu/blob/v4.2.1/criu/shmem.c)).

**What the tool does:** it looks which container is attached, keeps the shared part in its images only, and restores it before the others (`internal/save/ipc.go`). Semaphores and message queues go the same way. A pod with two attached containers is refused.
The first way was found by a review, the second by a swap on a real node: all pods were started again there, as they should be after a failed restore. The test pod now has such memory, and a semaphore that both of its containers use.
Not found in my search on 1 January 2027: somebody who wrote about this for pods.

## A program that ends while k3s is away counts as failed

Not our finding, and the same without a swap. When k3s is back, it no longer learns the exit code. A pod that ended by itself in those seconds is shown as `Failed` with code 255, in a [plain restart of k3s](../results/raw/ended-while-away/plain-restart.txt) as after a swap. Its last lines are lost too: the log of that plain restart ends before them. For a Job this means that Kubernetes may run it again. The tool names each program that ended this way.

## A test pod that ignores "stop" made the normal reboot look bad

1 January 2027. The first process of a container does not end at SIGTERM unless it asks for the signal. Our own test pod did not, so systemd waited 45 s for it at each normal reboot. The comparison was unfair by that much, in our favour. The test pod ends at once now, and the baselines were measured again, three of each: see [RESULTS.md](RESULTS.md).

## A bare "kexec -e" on a busy virtio disk can stop the machine for ever

1 January 2027. The third real jump with the tool did not come back. The old kernel had shut its disk down, switched off one of four CPUs, and then waited. The memory of the machine shows where ([all waiting tasks](../results/raw/jump-hang/stacks.txt)):

- `kexec` waits in `smp_shutdown_nonboot_cpus` for CPU 2 to go off.
- CPU 2 waits in `blk_mq_hctx_notify_offline` until its queue of disk requests is empty.
- The disk was shut down with requests on their way, so nobody answers them. At that moment btrfs was in the middle of a commit, and the journal and NetworkManager were writing.

**It is not the swap.** On the same machine, with eight programs that write and delete files, a bare `sync; kexec -e` hung [3 of 3 times](../results/raw/jump-hang/plain-under-load.txt), 1 to 30 requests on their way each time. Kernel 7.2.11, ARM, 4 CPUs, QEMU. Repeat it with `lab/k3s/series.sh plain`.
On a quiet disk it did not happen in any of our 105 earlier jumps.

**Earlier work:** the same wait, with another way into it, was reported on the kexec list in [December 2024](https://www.mail-archive.com/kexec@lists.infradead.org/msg34847.html). Since [this change of 2025](https://github.com/torvalds/linux/commit/8bd2fa086a04886798b505f28db4002525895203) virtio devices are cut off and reset at a shutdown. We have not tested which kernels are affected.

**What the tool does:** it does not call `kexec -e`, which also takes the network interfaces down and leaves them so if the kernel refuses. It asks the kernel itself. Just before the jump it freezes every other program, syncs again, stops the delayed discards of btrfs, and waits until no disk has a request on its way (`internal/quiet`). `systemctl kexec` stops and unmounts everything instead. We did not measure what that would cost here.
**What does not help:** `echo u > /proc/sysrq-trigger` did not make btrfs read-only here. And this Fedora kernel has no hung task detector, so a machine that hangs here does not restart by itself.

## A disk that fills up right after the save loses every pod

1 January 2027, on GitHub, in the trial of a version that was meant to be measured. The lab fills the disk to see whether the tool takes a failed save back. This time the save had ended first. Nothing failed before the jump. After it CRIU said `Can't send data: No space left on device`: it had to write a file again that a program had deleted and still held open. All nine pods started anew ([the run](../results/raw-k3s/x86_64-full-save-1)).

On the ARM machine an older version also jumped with a full disk. There the restore just fitted in, and then k3s threw pods out because the disk was full ([the run](../results/raw-k3s/aarch64-full-seal-1)).

**What the tool does now:** the last thing before the jump is to ask each disk for room that the way back or a container can write to. The config of the container says which volumes and hostPaths those are. If there is not enough, the pods wake up and go on. The lab now keeps the tool waiting until the disk is full, so this cannot be a matter of luck any more.

**Changed since, in the repaired version:** the 256 MB that the tool itself needs are asked only of the disks that it writes to, and before the pods are paused ([known faults](KNOWN-FAULTS.md)).

## A swap under load can wait a minute for the disk

1 January 2027. Eight programs each write 100 MB past the cache, again and again, and then write and delete a file of 20 MB ([busy.sh](../lab/guest/busy.sh)). Most swaps beside them are as quick as without. Some refused new clients for 52 to 87 s, longer than a reboot.

**Where the time goes:** into the step `seal`, just before the jump. There the tool reads each of about 520 image files once more and asks the disk to make it safe, one after the other. The pods stand still already. In the slow swaps this took 25 to 68 s, in the others 3 to 16 s.

**When it happens.** We had seen it only right after a change without load, so a second group of runs was made for that question, [written down before](FINAL-SERIES.md). It showed that this is not enough: 5 of 7 such swaps were quick. The table below was made only after all results were in, so it is a trace and not a proof. It holds all 29 good x86 swaps under load of all versions, with the seconds from `seal` to `jump` in the last swap of `guest.txt` ([raw](../results/raw-k3s)):

| Kernel before the swap | Load on this machine before | Seconds in `seal`, lowest and highest | Run (seconds) |
|---|---|---|---|
| 7.3.11 | none, this is the first | 26.9 to 68.4 | 2 (26.9), 4 (34.0), 7 (59.2), 10 (55.4), 11 (50.9), 12 (68.4), 14 (61.4), 22 (59.3), 24 (50.5) |
| 7.3.11 | yes | 3.3 to 24.8 | 3 (24.8), 6 (7.4), 9 (4.0), 16 (4.0), 17 (3.3), 19 (4.8), 23 (7.6), 26 (4.8), 28 (15.1), 29 (14.0) |
| 7.2.11 | none, this is the first | 5.6 to 16.0 | 13 (8.8), 15 (6.6), 18 (5.6), 20 (14.0), 27 (16.0) |
| 7.2.11 | yes | 5.2 to 8.8 | 5 (7.8), 8 (5.2), 21 (8.8), 25 (5.6), 30 (6.9) |

All nine swaps that were the first under load on their machine *and* began in 7.3.11 were slow there. Of the 20 others one was, run 3, with an early version.

**What the kernel does meanwhile.** In runs 27 to 30 [a probe](../results/raw-k3s/x86_64-busy-27/probe.txt) looked 50 times a second where the tool waits. **None of these four was a slow one,** so this explains only the 7 to 16 s. There it was no single long wait, the longest was 0.25 s. It was one short wait per file. In the three runs with 14 to 16 s, 63 to 68% of the looks found the tool in a commit of the whole btrfs file system. In the run with 7 s it was 34%, and mostly the shorter way through btrfs's log. So each file can have to wait for what the eight programs have just written and deleted.

**Not known:** why 7.3.11 is slow the first time. Not tried: to ask once for the whole file system instead of once for each file.

**Seven more with the repaired version** fit the table. The one that was the first on its machine and began in 7.3.11 spent 58.5 s in `seal`, and new clients were refused for 75.7 s. The other six spent 5.9 to 14.0 s there ([RESULTS.md](RESULTS.md#the-repaired-version)).

## In a pause of more than 135 s, Go can end its connections

1 January 2027. When the disk with the images stops answering, the pods stand still for about 140 to 150 s and then go on. In the first tries one connection broke each time, once to `podinfo` and once through Traefik, and the others lived on. Both programs are written in Go.

**Cause:** Go asks a silent client after 15 s and then every 15 s, and the kernel ends the connection when nine questions had no answer ([source](https://github.com/golang/go/blob/go1.26.2/src/net/dial.go#L17-L27)). That is after 150 s. The network is closed while the pods stand still, so no answer can arrive. The kernel counts such ends (`TCPAbortOnTimeout`), and the count went up in the pod whose connection broke ([timeouts.sh](../lab/k3s/timeouts.sh), [raw](../results/raw/dead-try-4)). When an answer is still on its way, Linux does not ask these questions, so some connections to the same pod lived on.

**What it means:** a swap that keeps the network closed for more than about 135 s can cost connections of Go programs, whatever the reason for the wait.

## CRIU killed by hand leaves connections behind in a special mode

1 January 2027. To save an open connection, CRIU puts it into a repair mode of the kernel and takes that back at the end. In one run the lab killed CRIU with `kill -9` between the two. CRIU was inside both containers of one pod, `holder` and `neighbor`. Both logs say "Turning repair on" for the connections, four and two, and never "off". Afterwards `holder` was still the same container, but its open connection to the client broke, 1.7 s after the last answer on it. `neighbor` was a new container: it had ended, and Kubernetes had started it again.

Why `neighbor` ended is not known. It ends itself when a connection to `holder` breaks, and the connections of both were in that mode. Or CRIU was just working in it.

In the two older runs of this kind CRIU was inside `neighbor`, and `neighbor` died. That makes six runs in which CRIU was surely killed while it saved. The very first try, *aarch64-fail-save-1*, is not among them, because the lab did not write down then whether it had killed anything. In the three bad ones a log of CRIU ends inside a program. In the other three nothing was lost, and their logs were not kept, so where CRIU was there is not known.

**Likely, by reading the kernel and not proven:** a program that writes to a connection in repair mode gets an error and closes it without a word to the other side.

## A power cut right after `prepare`

Seven runs of the final series were lost because a power cut had taken the tool from the disk ([RESULTS.md](RESULTS.md#runs-that-were-not-good)). To see why, the same was done again on 1 January 2027, beside the series: remove the tool, install it, run `prepare`, wait 8 s, kill the virtual machine, start it again. The tool is the measured version. The scripts are on the branch [probe-prepare](https://github.com/abd-ulbasit/kernel-swap/tree/probe-prepare/lab/k3s), the raw texts [here](../results/raw/prepare-cut).

**The tool can be lost.** In the first, third and fourth probe the script looked at both units after the boot. When something was lost, one was disabled and the other was missing. The fifth probe asked less exactly. There "lost" means that the units are not enabled, *or* that the lab's own copy of the program in `/usr/local/bin` is gone. So those losses may be the lab's copy alone.

| Cut | The units were lost | Fifth probe: the units or the lab's copy |
|---|---|---|
| the first of a machine, about two minutes after its start | 6 of 6 | 4 of 4 |
| later ones, each soon after a boot | 7 of 29 | 4 of 393 |

Why it is rarer soon after a boot, and so rare in the fifth probe, is not known. A guess: programs that start then make the whole file system safe more often. Where the script also looked at the lab's copy of the program in `/usr/local/bin`, 17 times, it was gone in the same 5 cuts. The tool's own copy below `/usr/local/libexec` was there all 18 times it was looked for. `prepare` makes the content of each file safe, but not its final name, nor the links that `systemctl enable` makes. The program in `/usr/local/bin` is copied by the lab, without a `sync`. All counts come from [count.py](../results/raw/prepare-cut/count.py).

**A half-installed tool did not lock the machine.** Six such states were made by hand, each followed by a cut: the program missing, the program empty, only one unit enabled, both units empty, the addition for k3s empty, and all of them empty. Each time SSH answered 9 s after the start of the kernel, k3s started, and all nine pods were ready as new ones after 38 to 45 s ([raw](../results/raw/prepare-cut/half-installed.txt), [run 53113698115](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53113698115)).

**Repaired since.** `prepare` now makes everything it wrote safe before it says that it ended well. In the same kind of test the repaired version lost nothing in 120 cuts, and the old one its units in 48 of 48 ([RESULTS.md](RESULTS.md#a-power-cut-right-after-prepare-old-against-repaired)). The guess above fits: there every machine had been up for two minutes before each cut.

**QEMU did not start:** in the [second](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53111249191) and [fourth probe](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53112941541) this happened after the first cut on all 8 machines, and after two later cuts. The script had started it about 20 ms after the kill. It happened where the tool was not touched too, and the next start always worked. In the [third probe](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53112028025), which waits until the old process is gone, it never happened. So that is the lab.

## After a power cut btrfs may refuse the root disk

Found on 1 January 2027 in the same probes. In the [first](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53103977140) a machine could not be reached after its [second cut](../results/raw/prepare-cut/first-probe-2.txt), nor in any later try, seven in a row. The tool had been installed there, and the console was not kept. So a [fifth probe](https://github.com/abd-ulbasit/kernel-swap/actions/runs/53114062471) cut seven machines for 40 minutes and kept everything at the first silence.

| Before each cut | Cuts, all probes | Did not come back, however often it was started |
|---|---|---|
| the tool was removed and installed again | 435 | 1, console not kept |
| the tool was not touched | 177 | 2, both as shown below |

The tool was installed on all of them. Where it was not touched, its unit looked for saved pods at every boot, found none and ended ([one such boot](../results/raw/prepare-cut/good-boot-tool-not-touched.txt)). No swap was made on any. **A machine on which the tool had never been installed was not tried.**

The two machines with a console say the same at every start, with kernel 7.2.11 ([one](../results/raw/prepare-cut/silent-tool-not-touched-1/first-console.txt), [the other](../results/raw/prepare-cut/silent-tool-not-touched-2/first-console.txt)):

    BTRFS critical (device vda3 state EAO): log replay failed in unlink_inode_for_log_replay:1055 for root 259, stage 3, with error -17: failed to run delayed items current inode 35074 parent dir 6409 name dra_manager_state root 259
    BTRFS error (device vda3 state EAO): open_ctree failed: -17

After a cut btrfs replays a log of what programs had asked to be safe. Here that fails, the root disk is not mounted, and the machine waits in the emergency shell. Nothing changes the log, so every further start ends the same way. The [file it names](https://github.com/kubernetes/kubernetes/blob/master/pkg/kubelet/cm/dra/manager.go) belongs to the kubelet, not to this tool. A file system that cannot read its own log is a fault of the kernel, whoever wrote to it. The disk image [had no errors](../results/raw/prepare-cut/silent-tool-not-touched-1/disk-check.txt), and a fresh address server did not help.

**What this does not show:** that installing the tool makes it rarer. There the script also ran `sync`, after it had removed the tool and before it installed it again. That does not make the new files safe, but all that other programs had written until then. Where the tool was not touched, no `sync` ran. And the first silent machine was one with the `sync`. It behaved the same, which makes the same cause likely, no more.

**Others have met it:** the same chain of messages is in a [guide for CachyOS](https://github.com/SenkaWolf/Beginner-Exploring-Linux/blob/main/guides/CachyOS.md), and one reply in a [thread of NixOS users](https://discourse.nixos.org/t/solved-post-formerly-titled-as-btrfs-issue-open-ctree-failed-bad-tree-block-start-unmountable/59604) shows the same failure. The first post there has another error. The guide and the reply both name `btrfs rescue zero-log` as the way out. [It drops the last seconds of changes](https://btrfs.readthedocs.io/en/latest/btrfs-rescue.html). It was not tried here.

**What it means for a swap:** it can hit after every stop that is not in order. None of the cuts and kills of the final series met it. If the tool cannot restart a machine in an orderly way, it uses a restart that skips the disks (`systemctl reboot --force --force`), so there it could happen too. That is from reading the code, not tested.

## The order of kernel settings matters

Found by a review on 1 January 2027, then shown on a real kernel ([order.txt](../results/raw/pod-settings/order.txt)).

- `ip_local_port_range = 1000 65535` is refused while ports below 1024 are protected. `sysctl` goes on with the other settings and ends with an error.
- Setting `ip_forward` sets `accept_redirects` back to its default, without an error.

A tool that saves all settings of a pod and writes them back in the order of their names fails at the first and loses the second. Ours did: one such pod made the whole restore fail, and all pods were started again ([before](../results/raw/odd-pods/before-the-fix.txt)).
runc has the same problem without a swap. It writes the settings in a pod's spec in any order, and a pod that asks for this range starts only when the order happens to be a good one. We saw 7 tries fail before one worked ([runc-order.txt](../results/raw/pod-settings/runc-order.txt)).

**What the tool does:** it writes what differs, looks again, and does so up to three times. It does this before the sandbox of the pod starts, so that runc finds every setting there already, and once more after it, because runc writes the values from the spec and the pod may have changed them since.
