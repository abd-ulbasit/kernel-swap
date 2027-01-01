# Code map

The contract between the packages of [PLAN.md](PLAN.md). Change it here first, then in the code.

```go
// internal/run: run a command with a time limit. An error names the command, its exit code and the last lines it wrote.
type Runner interface { Run(ctx context.Context, stdin []byte, name string, args ...string) (stdout []byte, err error) }
type Real struct{ Limit time.Duration }      // zero Limit: one minute. Kills the whole process group when time is up. A command that cannot be killed, because it waits for a dead disk, is left behind 30 s later
func WithLimit(ctx context.Context, limit time.Duration) context.Context // another limit for the commands run with this context
type Fake struct { ... }                     // records calls in order; can answer by a prefix of the command line; can fail the Nth call

// internal/node: what runs on this machine, read from k3s's folders. Root is "/" on a real node and a test folder in tests.
type Layout struct{ Root string }            // methods give the paths: Tasks(), Sandboxes(), RuncState(), Bin() ...
type Container struct {
    ID, Kind, Name string                    // Kind: "sandbox" or "container"
    Bundle, Cgroup string                    // Cgroup: path below /sys/fs/cgroup
    Stdout, Stderr string                    // named pipes, "" if none
    Pid int
}
type Pod struct { Namespace, Name, UID, NetNS string; HostNetwork bool; Containers []Container } // the sandbox comes first
type Mount struct { Source, Target, Type, Options, Root string }                                  // Root: path inside the source, for bind mounts
type Node struct { Pods []Pod; Overlays, Shm, Tmpfs, Binds []Mount }
func Read(l Layout) (Node, error)
func ReadRestored(l Layout) (Node, error)         // before k3s runs again: a program that has ended since is no error, it gets Ended
func HasSharedMemory(l Layout, c Container) (bool, error) // is it attached to System V memory
func Threads(l Layout, cgroup string) ([]Thread, error) // every thread of a container: its number in the pod, and the CPUs it may run on
var HostSettings []string                         // the machine's kernel settings a pod may depend on, for example vm.max_map_count
func ReadSetting(l Layout, name string) (value string, ok bool, err error) // also WriteSetting. A name with a / is a file below /sys

// internal/facts: a flat list of facts, so one silent fault is one changed line.
type Facts map[string]string                 // "pod/default/postgres-0/cgroup/<path>/cpu.weight" -> "79"
type Change struct{ Key, Before, After string }
func Take(ctx context.Context, r run.Runner, l node.Layout, n node.Node) (Facts, error)
func Compare(before, after Facts) []Change   // sorted; a missing line is a change
func Losses(changes []Change, after Facts) []Change // those a program cannot have caused by running on; an unknown kind of fact is a loss
// Pods run while this reads: a file that vanishes is no error, a pipe or a link in the place of a file is never opened, and a panic in one pod is an error of Take.
// Connections that a program of the machine itself opened are left out: it ends with the old kernel.
// A firewall has one fact per rule, so a lost rule has a name. "container/<name>/ended" marks a program that is done: what it had is no loss.

// internal/plan: the plan file and its life: sealed -> used -> done. Seal writes plan.json last.
// plan.json is that struct as JSON, then a last line "crc32c:<8 hex>" over all before it: any changed byte is ErrDamaged.
type Plan struct { Version int; ID, From, To string; Created time.Time; Node node.Node; Facts facts.Facts; Files map[string]File }
type File struct { Size int64; CRC uint32 }  // CRC-32C: finds damage, and is fast enough to run during the pause. Not a defence against an attacker with root.
func NewID() string                          // 32 hex characters from crypto/rand
func Create(dir string) error                // the images folder, mode 0700, with the marker ".kernel-swap"; takes over an empty folder
func Seal(ctx context.Context, dir string, p *Plan, beat func()) error // needs the marker of Create; sums and syncs every file, then plan.json.tmp, sync, rename, sync folder. Calls beat when it got further. After a cancel it stops at the next file and makes no plan
func Open(dir, cmdline, kernel string) (*Plan, error) // errors: ErrNone, ErrNoID, ErrWrongID, ErrWrongKernel, ErrUsed, ErrDamaged
func MarkUsed(dir string) error              // synced before it returns; fails if already used
func MarkDone(dir string) error
func Real(dir string) string                 // why dir cannot be the images folder: it is a link or a file
func Destroy(dir string) error               // plan.json first, so a half-deleted folder can never be restored

// internal/patient: work that waits for a disk. Nobody can stop a process that waits for a dead one, so the work runs beside and is left behind if it has to be.
// Dead is not a matter of seconds: time counts only while the disk completes no request (/sys/class/block/<disk>/stat) and the work itself gets no further.
func Ask(ctx, l, folder, what string, silence time.Duration, do func(ctx context.Context, beat func()) error) error // ErrNoAnswer after that silence. After a cancel it waits Grace, 10 s, for do to end
func Disk(l node.Layout, folder string) (moved func() uint64, err error) // what the disks below a folder completed. Not known for ZFS, for a network disk, or if the counting is switched off: then the silence may be five times as long
func DiskOf(l, source string)                     // the same for a device such as /dev/vda2. AllDisks(l): for all together

// internal/hold: one nftables table that lets only loopback, SSH, DHCP and neighbour discovery through.
func Rules(sshPort int, podLinks []string) string // drops all through the pod bridges (k3s: "cni0") before the exceptions; panics on a name On would reject
func On(ctx context.Context, r run.Runner, sshPort int, podLinks []string) error // atomic: replaces an older table; link names are [A-Za-z0-9_.-]{1,15}
func Off(ctx context.Context, r run.Runner) error               // fine if the table is not there
func Loopback(ctx, r, netns string, block bool) error           // inside one pod network, while its containers come back one by one

// internal/boot: the second kernel and the units.
func Cmdline(current, id string) (string, error)  // drops BOOT_IMAGE, an older kernelswap.id and panic=, adds "kernelswap.id=<id> panic=10"
func ID(cmdline string) string                    // "" if none
func Load(ctx context.Context, r run.Runner, root, kernel, cmdline string) error // kexec -s -l; fails if kernel or initramfs is missing; tries again if memory is full
func Jump(ctx context.Context, r run.Runner, root string) error // quiet.Make, then the system call; comes back only with an error
const Program                                     // where prepare copies the program. The units start this one, wherever swap was started from
func Units() map[string]string                    // file name -> text: kernel-swap-hold.service, kernel-swap-boot.service

// internal/quiet: everything written has to be on the disks, and no disk request may be on its way at the jump. Freezes all other programs through their cgroups.
func Make(ctx context.Context, r run.Runner, root string) (back func() error, err error) // after an error all was taken back. A disk that did not take a write, or did not answer, is such an error. A disk that completes nothing for two minutes counts as dead, and then the way back has 10 s, and at least a second for each command, so that a healthy disk beside it is not called dead. One that goes on answering has seven minutes for everything together, and the way back two more. Without a count each command on the way there has two minutes from the moment somebody waits for it
func Unwritten(root string) string                // what an earlier Make could not write, or that it was killed while it wrote. The kernel tells each error once, so it is kept until the machine restarts

// internal/units: limits set through systemd. A value written into the cgroup file is lost at the next "systemctl daemon-reload".
func Set(ctx context.Context, r run.Runner, unit string, files map[string]string) error // "systemctl set-property --runtime"

// internal/weights: correct the pod slices' CPU weight before anything is saved.
func Want(milli int64) uint64                     // the kubelet's formula for pod slices; 0 means "no request"
func Fix(ctx context.Context, r run.Runner, l node.Layout, n node.Node) ([]string, error)
func WaitPublished(ctx context.Context, r run.Runner, limit, pause time.Duration) error // until no pod's status claims more CPU than it asked for

// internal/save: pause, save, and the way back.
type Options struct{ Parallel int; LogDir string } // 0: number of CPUs; LogDir keeps CRIU's log of a failed container
func Save(ctx, r, l, n, dir, o Options) error     // containers stay paused on nil; on error they run again and dir holds only the marker
func Resume(ctx, r, l, dir) error                 // wakes every container that runc calls paused, also if the pods cannot be listed; goes on after errors. First it waits for a runc or CRIU that still saves
func Room(l, n, dir) error                        // after everything is saved: have the disks room for the way back? 256 MB where the tool itself writes, and the size of the deleted files wherever a pod can write
func RoomAtAll(l, n, dir) error                   // what of that is known before the pods are paused
func SharedIPC(dir, id string) bool               // what the containers of a pod share is in the images of one of them, and that one is restored first
// Also exported for restore: Net, PodNet, Link, Bind, the file names, ResolveDest, FixDestinations, ReadJSON, WriteJSON, Replace, Each.
// Besides the images Save writes net.json (the node's own addresses, and the firewall rules of the host and of each pod network,
// from internal/firewall), binds.json, cgroups.json, settings.json, pins.json (threads tied to CPUs), conntrack, conntrack.<pod network> and the tars.
// criu.conf is CRIU's configuration for these pods: open connections, file locks, deleted files up to 2 GiB.
func Binds(l, n) ([]Bind, error)                  // refuses a volume whose disk only k3s mounts; internal/check asks it too
func BindSource(l, n, target string)              // where one of them came from

// internal/firewall: rules as iptables-save prints them, for the two kinds "nft" and "legacy", IPv4 and IPv6.
func Merge(own, loaded, now Rules) Rules          // going back: the rules of the new kernel, and what other programs wrote since. Not what the restore loaded.

// internal/netset: the settings below /proc/sys/net of a pod's own network.
func Read(ctx, r, netns string) (map[string]string, error)
func Write(ctx, r, netns string, want map[string]string) error // only those that differ and that the new kernel has

// internal/output: what containers printed while k3s was away. It waits in named pipes, which end with the kernel.
func File(id, name string) string                 // its place below the images folder
func Keep(pipe, file string) error                // copies it and leaves it waiting, for a swap that is taken back
func PutBack(pipe, file string) error             // into the pipe of the restored container, before it runs

// internal/shim
type Container struct { ID, Bundle, Image, Stdout, Stderr, KeptStdout, KeptStderr string } // Image "": a sandbox, started fresh
type Starter interface { Start(ctx, c Container) (pid int, err error) }
type Containerd struct { Bin, Socket string; Env []string; Timeout time.Duration }                  // holds the pipes open until Close()

// internal/check: why a pod cannot be swapped. What it does not know, it refuses: kinds of mounts, special files, routes, rules.
// places.go asks if the place a mount came from is there again at boot, modules.go if the new kernel has what the restore loads.
func Pods(ctx, r, l, n) ([]Verdict, error)

// internal/restore: everything a pod needs comes back first, then the containers, asleep. The last step wakes them all at once.
const ScriptPath                                  // CRIU runs this script when a container is complete. It freezes the container's cgroup before the program runs
func Restore(ctx, r, l, p *plan.Plan, dir string, s shim.Starter, log func(string)) error // log gets a step name before each step
func Abort(ctx, r, l, p, dir) error                                                       // safe after any failure, and twice. nil only if the kernel says that no process is left
func StepNames() []string

// cmd/kernel-swap
// prepare ends only when its files, their names and the links of systemd are on the disk: one "sync -f" over all folders it wrote to, also if all was in place already.
// patience.go has what asks the disk of the images and of the log while pods stand still, log.go the log. The first line of a log on a dead disk waits 10 s, the next ones not at all.
// The way back of swap (and the end of --dry-run): unload the kernel, discard the plan, only then resume.
// One of the two is enough; if both fail the pods stay paused.
// discard: the same two, then delete the images if no other kernel-swap holds the lock. Always exit 0.
// BeginWork writes "save" or "restore" to /run/kernel-swap/work, EndWork removes it. Who finds it, and the lock free, knows that a kernel-swap was killed:
// after "save" discard and "hold off" wake the pods (takeback.go), after "restore" everything ends in a restart. swap refuses then.
// boot exits 1 only if clients may still be cut off or half a pod may run. Its unit then runs "hold off", which opens the traffic or restarts.
// boot: no restore if /run/k3s exists. The compare is looked at up to 3 times, 1 s apart; the restore runs once. Only facts.Losses lead to an abort.
// verify [--json]: exit 0 only if the last swap ended in mark-done and container ids, process 1, mounts and
// the firewall inside pods are as before; 4 if not; 1 without such a swap. --json: {"result":"ok"|"...","changes":[{key,before,after}]}
// The facts for verify are in /var/lib/kernel-swap-log/result.json, outside the images folder.

// run.Real also has Env []string: added to the environment; a PATH in it is used to find the command.
```

## Step names

Each step of `swap` and `boot` writes `step <name>` when it begins, to `/var/lib/kernel-swap-log/log.txt` and as `<3>kernel-swap: step <name>` to `/dev/kmsg`. The power cut test reads these, so a name is one fixed word used for one step. A test compares this list with the code.

```steps
check weights images load begin-work stop-k3s hold reread facts save seal jump dry-compare
note undo-images undo-load undo-plan undo-begin-work undo-stop-k3s undo-hold undo-save
early-hold hold-off discard
k3s-ran boot-hold read-plan mark-used
modules settings state flannel mounts tmpfs binds network forwarding iptables conntrack sandboxes pod-settings containers cgroups wake
compare end-work abort restart wait-address open nudge mark-done delete record close-pipes
```
