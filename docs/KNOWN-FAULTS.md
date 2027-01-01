# Known faults, not yet repaired

As of 1 January 2027, commit `9f3f9d8`. That is the version that was measured, so the tool stays as it is until something is measured anew. A review found these faults by reading and with pretend disks on a Mac. None was seen in a run on a node.

1. **If the disk with `/var/lib/kernel-swap` and its log stops answering, the pods do not go on by themselves.** The jump gives up after its limit and wakes the machine. Then the tool writes to its own log and deletes the plan, both on that disk and without a limit, and only after that it would wake the pods. The step before the jump, `seal`, has no limit either. Ctrl-C ends neither. To do: a limit for these writes on the way back, and for `seal`. Code: `cmd/kernel-swap/store.go`, `internal/plan/marks.go`, `internal/plan/seal.go`.
2. **The limits before the jump add up.** Each command has two minutes of its own. While everything is frozen that can be about seven minutes. With btrfs and `discard=async` a dead disk makes the pods stand still for about four, because the way back waits once more. To do: one limit for all of it. Code: `internal/quiet/patient.go`.
3. **The mark that forbids the next swap comes late.** It is written at the end of the way back. Whoever kills the tool with `kill -9` before that, while a disk hangs, and then swaps again, may never hear of a write error. To do: write the mark before the first write, and delete it when all went well. Code: `internal/quiet/patient.go`.
4. **256 MB are asked of every disk that a pod can write to,** also of a small one on which nothing will be written. A pod that can write to `/boot` stops every swap if `/boot/efi` is smaller than that, and only after the pods were paused. To do: ask such disks only for the size of the deleted files, and look for it in `check`. Code: `internal/save/room.go`.
5. **A top layer of containers that lies behind a link** is asked for on the wrong disk. To do: follow the link. Code: `internal/save/room.go`.
6. **No test holds the two minutes and the ten seconds themselves.** The tests replace both with shorter times. Code: `internal/quiet/hung_test.go`.

Limits that belong to the method and not to the code are in the [README](../README.md#what-it-does-not-do).
