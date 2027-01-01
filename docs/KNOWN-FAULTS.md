# Known faults, and what became of them

A review found faults 1 to 6 on 1 January 2027 in commit `9f3f9d8`, by reading and with pretended disks on a Mac. Fault 7 was seen in runs. All numbers in [REPORT.md](../REPORT.md) belong to that version, which has all seven. The repairs are on top of it, and what was measured with them is in [RESULTS.md](RESULTS.md#the-repaired-version).

Each repair has tests that failed before it. The repaired version that was measured is `790d4f6`.

## Repaired

1. **If the disk with `/var/lib/kernel-swap` and its log stopped answering, the pods did not go on by themselves.** The tool wrote to that disk before it woke the pods, and waited for ever. Now nothing on the way back waits for it without an end, and `seal` has a limit too.
   - *A slow disk is not a dead one:* the tool looks at how many requests the disk has completed (`/sys/class/block/<disk>/stat`). Only when none is completed for two minutes, and its own work gets no further either, it gives up. A disk that goes on answering may take as long as it needs in `seal`.
   - Commits `6a008c4`, `41a7403` and `1440f13`. Tests: `TestThePodsGoOnWithADeadDisk`, `TestSealOnADeadDisk`, `TestSealOnASlowDisk`, `TestTheSearchForTheDiskHangs`, and others in [dead_test.go](../cmd/kernel-swap/dead_test.go) and [internal/patient](../internal/patient). On a real kernel with a disk that stops answering at `seal` or at the jump, the pods went on by themselves in 12 of 12 runs after 141 to 152 s, while the disk was still dead. The old version's waited for the disk: [RESULTS.md](RESULTS.md#a-disk-that-stops-answering).
2. **The limits before the jump added up.** With a dead disk everything stood still for up to about seven minutes, now for about two and a half, all of the way back included. A disk that goes on answering has seven minutes for all of it, and then the swap is taken back.
   - Commits `46d3b6a`, `1440f13`, `ad2037b` and `790d4f6`. The first one had one limit of two minutes for everything, and that ended swaps on a slow disk that were good before. Three reviews after it found that and three smaller gaps. Tests: `TestADeadDiskHoldsTheMachineForTwoMinutesAndALittle`, `TestASlowDiskIsNotADeadOne`, `TestWithoutACountItIsAsBefore`, `TestTheDeadOneIsNotTheOneThatIsWaitedFor` in [limits_test.go](../internal/quiet/limits_test.go).
3. **The mark that forbids the next swap came late.** Now it is written before the first write, and goes away only when all went well. Commit `46d3b6a`. Test: `TestTheMarkIsThereBeforeTheFirstWrite`.
4. **256 MB were asked of every disk that a pod can write to,** also of a small one. Now only of the disks that the tool itself writes to on the way back, and `check` looks for it before the pods are paused. Commit `a17a8e9`. Tests: [room_small_test.go](../internal/save/room_small_test.go), `TestTooLittleRoomIsAReason`.
5. **A top layer of containers behind a link** was asked for on the wrong disk. Commit `a17a8e9`. Test: in the same file.
6. **No test held the two minutes and the ten seconds themselves.** Now they do, with a pretended clock and the real limits. Commits `46d3b6a` and `1440f13`. Tests: [limits_test.go](../internal/quiet/limits_test.go).
7. **A power cut soon after `kernel-swap prepare` could undo it.** `prepare` made each file safe on the disk, but not its final name, nor the links that `systemctl enable` makes. Now it ends well only after `sync -f` on every folder it wrote to, also if all was in place already. An error of that is an error of `prepare`.
   - Commit `588ed26`. Tests: `TestPrepareEndsOnlyWhenAllIsOnTheDisk`, `TestPrepareAgainAlsoSyncs`, `TestPrepareFailsWhenTheDiskDoes` in [prepare_sync_test.go](../cmd/kernel-swap/prepare_sync_test.go). With power cuts on fresh machines the old version lost its units in 48 of 48, the repaired one in 0 of 120: [RESULTS.md](RESULTS.md#the-repaired-version).

## Not repaired

- **A disk that stops answering while CRIU writes the images.** CRIU cannot be ended then, and it holds the container that it is saving. So that pod stands still until the disk answers, or until somebody resets the machine. Repairing it needs another way to take the images, for example through memory.
- **A program that the way back needs is itself on the dead disk.** If the machine has to read `runc`, `nft` or `kexec` from it again, that has a limit of ten minutes for each command, or none. Normally they are in memory, because the tool used them a moment ago. Not tested. To do: hold them in memory.
- **k3s waits for the disk of `/var/lib/kernel-swap`.** The unit in front of it looks for saved pods there. In the runs with a dead disk it stayed "activating" until the disk was back. The pods and their traffic went on meanwhile, but nobody manages them.
- **Nobody looks on which disk a deleted file lies** that a pod holds open. So every disk that the pod can write to needs room for all of them. Too little of it is seen only when the pods stand still already. They go on then.
- **A living disk that completes nothing for two minutes counts as dead:** for example when a backup tool has frozen its file system, or when a network disk waits for its path. The pods go on, and no swap is possible until a reboot.
- **Ctrl-C while a slow disk completes nothing for ten seconds** leaves the mark, so the next swap refuses until a normal reboot. The old version waited longer and left none. The pods stand still while the tool waits, and after a Ctrl-C they go first.
- **A swap that needed more than seven minutes before the jump, with a disk that answers all the time,** was good in the old version and is taken back now. The pods stand still all that time.
- **A second `prepare` after one that failed with a disk error** may not hear of that error again, because Linux reports it once. After an error of `sync`, look at the disk first. By reading, not tested.
- **If `/var/lib/kernel-swap` is a mount point of its own,** a swap that is taken back ends with `destroy the images folder ... device or resource busy`. The images are gone, only the empty folder stays. Seen in the runs with a dead disk.
- **Programs with a time limit of their own.** With a dead disk the pods stand still for about two and a half minutes, and the network is closed. Go programs [end a connection](FINDINGS.md#in-a-pause-of-more-than-150-s-go-ends-its-connections) after 150 s without an answer.

Limits that belong to the method and not to the code are in the [README](../README.md#what-it-does-not-do).
