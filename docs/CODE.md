# Code map

The contract between the packages of [PLAN.md](PLAN.md). Change it here first, then in the code.

```go
// internal/run: run a command with a time limit. An error names the command, its exit code and the last lines it wrote.
type Runner interface { Run(ctx context.Context, stdin []byte, name string, args ...string) (stdout []byte, err error) }
type Real struct{ Limit time.Duration }      // zero Limit: one minute. Kills the whole process group when time is up.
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

// internal/facts: a flat list of facts, so one silent fault is one changed line.
type Facts map[string]string                 // "pod/default/postgres-0/cgroup/<path>/cpu.weight" -> "79"
type Change struct{ Key, Before, After string }
func Take(ctx context.Context, r run.Runner, l node.Layout, n node.Node) (Facts, error)
func Compare(before, after Facts) []Change   // sorted; a missing line is a change

// internal/plan: the plan file and its life: sealed -> used -> done. Seal writes plan.json last.
// plan.json is that struct as JSON, then a last line "crc32c:<8 hex>" over all before it: any changed byte is ErrDamaged.
type Plan struct { Version int; ID, From, To string; Created time.Time; Node node.Node; Facts facts.Facts; Files map[string]File }
type File struct { Size int64; CRC uint32 }  // CRC-32C: finds damage, and is fast enough to run during the pause. Not a defence against an attacker with root.
func NewID() string                          // 32 hex characters from crypto/rand
func Create(dir string) error                // the images folder, mode 0700, with the marker ".kernel-swap"; takes over an empty folder
func Seal(dir string, p *Plan) error         // needs the marker of Create; sums and syncs every file, then plan.json.tmp, sync, rename, sync folder
func Open(dir, cmdline, kernel string) (*Plan, error) // errors: ErrNone, ErrNoID, ErrWrongID, ErrWrongKernel, ErrUsed, ErrDamaged
func MarkUsed(dir string) error              // synced before it returns; fails if already used
func MarkDone(dir string) error
func Destroy(dir string) error               // plan.json first, so a half-deleted folder can never be restored

// internal/hold: one nftables table that lets only loopback, SSH, DHCP and neighbour discovery through.
func Rules(sshPort int, podLinks []string) string // drops all through the pod bridges (k3s: "cni0") before the exceptions; panics on a name On would reject
func On(ctx context.Context, r run.Runner, sshPort int, podLinks []string) error // atomic: replaces an older table; link names are [A-Za-z0-9_.-]{1,15}
func Off(ctx context.Context, r run.Runner) error               // fine if the table is not there

// internal/boot: the second kernel and the units.
func Cmdline(current, id string) (string, error)  // drops BOOT_IMAGE, an older kernelswap.id and panic=, adds "kernelswap.id=<id> panic=10"
func ID(cmdline string) string                    // "" if none
func Load(ctx context.Context, r run.Runner, root, kernel, cmdline string) error // kexec -s -l; fails if kernel or initramfs is missing
func Jump(ctx context.Context, r run.Runner) error // sync, then kexec -e
func Units(binary string) map[string]string       // file name -> text: kernel-swap-hold.service, kernel-swap-boot.service

// internal/save, internal/restore, internal/shim: see PLAN.md. Written after the ones above.
```
