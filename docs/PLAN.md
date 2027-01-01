# Build plan

How [DESIGN.md](DESIGN.md) becomes one Go program. Written 31 December 2026, before the code.
Each package can be built and tested without a virtual machine, except the last step.

## Commands

| Command | Does | Touches the pods? |
|---|---|---|
| `kernel-swap check` | One line per pod: "will survive" or "will not, because", and what stops a swap on this machine. Exit 0 only if nothing does | No |
| `kernel-swap prepare` | Installs the two boot units and the firewall table file, checks the second kernel | No |
| `kernel-swap swap --to <kernel>` | Steps 1 to 4 of the design. `--dry-run` stops after the seal, resumes the pods and deletes the images | Yes |
| `kernel-swap hold` | Called by the early boot unit after a jump. Blocks pod traffic before the network is up | Their traffic only |
| `kernel-swap boot` | Called by the boot unit before k3s. Restores, or destroys the images | Yes |
| `kernel-swap discard` | Runs before every start of k3s: unloads a loaded kernel, ends a sealed plan, deletes its images | No |
| `kernel-swap verify [--json]` | Part of a good run: exit 0 only if the last swap ended in mark-done and containers, process 1, mounts and pod firewall rules are as before it | No |
| `kernel-swap status` | Last swap: when, which kernels, how long, what differed | No |

## Packages

| Package | One job | Tested by |
|---|---|---|
| `internal/run` | Run a command, with a time limit and its output in the error. Everything else gets it as an interface | A fake that records calls and can fail the Nth one |
| `internal/node` | Read what runs: sandboxes, containers, bundles, mounts, namespaces, from k3s's folders | Folder trees copied from a real node, with names changed; fuzz |
| `internal/facts` | Take facts per pod and compare two sets: container ID, process start marks, restart count, sockets with their windows, CPU and memory settings of every cgroup level, mounts, shared memory, NAT entries | Each silent trap of the design planted as one changed fact; fuzz for every parser |
| `internal/plan` | The plan file: write last, checksums, one-time ID, states *sealed*, *used*, *done* | Every order of crash and restart; cut and changed files; fuzz |
| `internal/hold` | Block and open pod traffic with one nftables table | Exact rules; opened again on every way out |
| `internal/save` | Pause all, save all, resume all on failure | Fail each command in turn; after each, every container is running and nothing is left behind |
| `internal/restore` | Mounts, shared memory, pod networks, NAT entries, then processes, then cgroup settings | Order of steps; fail each in turn; then everything restored is stopped and k3s may start |
| `internal/weights` | Put the pod slices' CPU weight right before the save | The weights a fresh node has |
| `internal/shim` | Give each restored container back to containerd: start its shim, create the task from the image | A fake shim that speaks the same protocol |
| `internal/boot` | Load the kernel, build its command line with the ID and `panic=10`, write the units | Golden files; odd command lines; fuzz |
| `internal/quiet` | No disk request on its way at the jump | A small kernel in a folder that moves on when somebody waits |
| `internal/output` | What containers printed while k3s was away | Real named pipes |
| `internal/firewall`, `internal/netset`, `internal/units` | Rules, network settings and limits: read, write, compare | Texts from a real node; fuzz |
| `internal/nudge` | Tell waiting clients and pods to try again once traffic is open | Packet bytes; the addresses as they were on a real node; only ends that wait; broken CRIU images; fuzz; on a node: two pods that talk |
| `cmd/kernel-swap` | Flags, words, and the order of steps with the way back from each | Every step failed in turn with fakes |

## Rules that are easy to get wrong

1. **One use.** `boot` marks the plan *used* and syncs before any process runs. If it finds *used*, it destroys the images and lets k3s start normally.
2. **The ID on the kernel's command line must match the plan.** A power cut and a normal boot have no ID, so they never restore.
3. **k3s starts only after `boot` ended**, whatever the result. `boot` never fails the start of the machine.
4. **Processes come after** mounts, shared memory, networks and NAT entries. Traffic opens last, after the comparison.
5. **Failure after the jump is all or nothing.** Stop everything that was restored, remove its pod networks and firewall tables, start k3s normally.
6. **Leaked firewall tables** of CRIU inside pod networks are removed after every save and every failed restore ([CRIU issue 2828](https://github.com/checkpoint-restore/criu/issues/2828)).
7. **CPU settings** are read before and written back at every cgroup level, because kubelet reads them when it starts.
8. **Images hold secrets.** Folder mode 0700, deleted after use.

## Order of work

1. `run`, `plan`, `hold`, `boot`: no Kubernetes needed.
2. `node`, `facts`, `check`: read only, run against a real node early.
3. `save` with `--dry-run`: pods pause and go on. Safe to try many times.
4. `restore`, `shim`, `swap`.
5. The proof in the design: ten swaps in a row with a fixed pod list, power cuts at every step, both baselines.

## Test node

k3s 1.37.4 with its own CoreDNS, metrics-server, local-path, Traefik and load balancer pod, plus podinfo, Valkey and Postgres. Clients outside the machine hold connections through the swap.
It will run on x86 on GitHub's runners with KVM, and on ARM on a Mac.
