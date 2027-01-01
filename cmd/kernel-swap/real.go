package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/boot"
	"github.com/abd-ulbasit/kernel-swap/internal/check"
	"github.com/abd-ulbasit/kernel-swap/internal/facts"
	"github.com/abd-ulbasit/kernel-swap/internal/hold"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/plan"
	"github.com/abd-ulbasit/kernel-swap/internal/quiet"
	"github.com/abd-ulbasit/kernel-swap/internal/restore"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
	"github.com/abd-ulbasit/kernel-swap/internal/save"
	"github.com/abd-ulbasit/kernel-swap/internal/shim"
	"github.com/abd-ulbasit/kernel-swap/internal/weights"
)

// real does the steps on this machine.
type real struct {
	l           node.Layout
	r           run.Runner
	out         io.Writer
	dir, logDir string // the images, and what stays after they are gone
	sshPort     int    // 0: the one of the last swap
	patience    time.Duration
	shims       *shim.Containerd
}

var _ machine = (*real)(nil)

func newMachine(l node.Layout, r run.Runner, out io.Writer) *real {
	return &real{l: l, r: r, out: out, patience: time.Minute,
		dir: l.Path("/var/lib/kernel-swap"), logDir: l.Path("/var/lib/kernel-swap-log"),
		shims: &shim.Containerd{Bin: filepath.Join(l.Bin(), "containerd-shim-runc-v2"),
			Socket: l.Path(save.Containerd + "/containerd.sock"), Env: env(l), Timeout: restoreLimit}}
}

func (m *real) command(ctx context.Context, name string, args ...string) error {
	_, err := m.r.Run(ctx, nil, name, args...)
	return err
}

func (m *real) readLine(path string) (string, error) {
	data, err := os.ReadFile(m.l.Path(path))
	return strings.TrimSpace(string(data)), err
}

func (m *real) ReadNode() (node.Node, error)     { return node.Read(m.l) }
func (m *real) ReadRestored() (node.Node, error) { return node.ReadRestored(m.l) }
func (m *real) Kernel() (string, error)          { return m.readLine("/proc/sys/kernel/osrelease") }
func (m *real) DestroyImages() error             { return plan.Destroy(m.dir) }
func (m *real) Seal(p *plan.Plan) error          { return plan.Seal(m.dir, p) }
func (m *real) Room(n node.Node) error           { return save.Room(m.l, n, m.dir) }
func (m *real) MarkUsed() error                  { return plan.MarkUsed(m.dir) }
func (m *real) MarkDone() error                  { return plan.MarkDone(m.dir) }
func (m *real) Jump(ctx context.Context) error   { return boot.Jump(ctx, m.r, m.l.Path("/")) }
func (m *real) Unhold(ctx context.Context) error { return hold.Off(ctx, m.r) }
func (m *real) Held(ctx context.Context) bool    { return hold.Is(ctx, m.r) }
func (m *real) CloseShims() error                { return m.shims.Close() }

func (m *real) AfterJump() bool {
	line, err := m.readLine("/proc/cmdline")
	return err == nil && strings.Contains(line, "kernelswap.id=")
}

func (m *real) FixWeights(ctx context.Context, n node.Node) ([]string, error) {
	return weights.Fix(ctx, m.r, m.l, n)
}

// WaitWeights: a corrected weight shows in the pods' status after about a minute.
func (m *real) WaitWeights(ctx context.Context) error {
	return weights.WaitPublished(ctx, m.r, 4*time.Minute, 2*time.Second)
}

func (m *real) Warnings(ctx context.Context) []string { return check.Warnings(ctx, m.r) }

func (m *real) MachineReasons(ctx context.Context, n node.Node, kernel string) ([]string, error) {
	binary, err := os.Executable()
	if err != nil {
		return nil, err
	}
	reasons := check.Machine(ctx, m.r, m.l, n, kernel, m.dir)
	if lost := quiet.Unwritten(m.l.Path("/")); lost != "" {
		reasons = append(reasons, "an earlier swap met a disk that failed or did not answer, and the programs that wrote to it may not know yet: "+lost+". Only a normal reboot is safe now")
	}
	if why := plan.Real(m.dir); why != "" {
		reasons = append(reasons, why)
	}
	return append(reasons, m.notPrepared(ctx, binary)...), nil
}

func (m *real) Verdicts(ctx context.Context, n node.Node) ([]check.Verdict, error) {
	return check.Pods(ctx, m.r, m.l, n)
}

func (m *real) NewImages() error {
	if m.HasImages() {
		if err := plan.Destroy(m.dir); err != nil {
			return err
		}
	}
	return plan.Create(m.dir) // takes over an empty folder, and refuses one with files that are not ours
}

func (m *real) HasImages() bool {
	_, err := os.Lstat(filepath.Join(m.dir, ".kernel-swap"))
	return err == nil
}

// DropImages deletes the pods' memory and keeps the plan and its marks.
func (m *real) DropImages() error {
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		if !slices.Contains([]string{".kernel-swap", "plan.json", "used", "done"}, e.Name()) {
			errs = append(errs, os.RemoveAll(filepath.Join(m.dir, e.Name())))
		}
	}
	return errors.Join(errs...)
}

func (m *real) LoadKernel(ctx context.Context, kernel, id string) error {
	current, err := m.readLine("/proc/cmdline")
	if err != nil {
		return err
	}
	line, err := boot.Cmdline(current, id)
	if err != nil {
		return err
	}
	return boot.Load(ctx, m.r, m.l.Path("/"), kernel, line)
}

func (m *real) UnloadKernel(ctx context.Context) error { return boot.Unload(ctx, m.r) }
func (m *real) StopK3s(ctx context.Context) error      { return m.command(ctx, "systemctl", "stop", "k3s") }
func (m *real) StartK3s(ctx context.Context) error {
	return m.command(ctx, "systemctl", "start", "k3s")
}

// Hold blocks pod traffic and remembers the SSH port: the boot units get no flags, and the
// wrong port would lock the owner out.
func (m *real) Hold(ctx context.Context) error {
	port := m.sshPort
	file := filepath.Join(m.logDir, "ssh-port")
	if port == 0 {
		data, err := os.ReadFile(file)
		switch {
		case errors.Is(err, os.ErrNotExist):
			port = 22
		case err != nil:
			return err
		default:
			if _, err := fmt.Sscan(string(data), &port); err != nil {
				return fmt.Errorf("read the SSH port from %s: %w", file, err)
			}
		}
	}
	if err := hold.On(ctx, m.r, port, []string{"cni0"}); err != nil {
		return err
	}
	// Written only for a new port, and only one that was accepted. The boot after the jump just reads it:
	// a full disk must not end in lost pods then.
	if m.sshPort == 0 {
		return nil
	}
	if err := os.MkdirAll(m.logDir, 0o700); err != nil {
		return err
	}
	return save.Replace(file, fmt.Appendln(nil, port))
}

// asRestored shows facts.Take only the connections a restore loads: TCP. A UDP entry that was
// not loaded would make every swap look different.
type asRestored struct{ run.Runner }

func (a asRestored) Run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	out, err := a.Runner.Run(ctx, stdin, name, args...)
	if name == "conntrack" || name == "nsenter" && slices.Contains(args, "conntrack") {
		var tcp strings.Builder
		for line := range strings.Lines(string(out)) {
			if strings.Contains(line, "-p tcp ") {
				tcp.WriteString(line)
			}
		}
		out = []byte(tcp.String())
	}
	return out, err
}

func (m *real) Facts(ctx context.Context, n node.Node) (facts.Facts, error) {
	return facts.Take(ctx, asRestored{m.r}, m.l, n)
}

func (m *real) Save(ctx context.Context, n node.Node) error {
	return save.Save(ctx, m.r, m.l, n, m.dir, save.Options{LogDir: m.logDir})
}

func (m *real) Resume(ctx context.Context) error { return save.Resume(ctx, m.r, m.l, m.dir) }

func (m *real) OpenPlan() (*plan.Plan, error) {
	cmdline, err := m.readLine("/proc/cmdline")
	if err != nil {
		return nil, err
	}
	kernel, err := m.Kernel()
	if err != nil {
		return nil, err
	}
	return plan.Open(m.dir, cmdline, kernel)
}

func (m *real) Restore(ctx context.Context, p *plan.Plan) error {
	return restore.Restore(ctx, m.r, m.l, p, m.dir, m.shims, func(step string) { begin(m, step) })
}

func (m *real) Abort(ctx context.Context, p *plan.Plan) error {
	return restore.Abort(ctx, m.r, m.l, p, m.dir)
}

func (m *real) DiscardPlan() error { return plan.Discard(m.dir) }

// K3sRan reports whether k3s ran since this kernel started. /run is empty after a boot. If it
// cannot be looked at, the answer is yes: restoring over a running k3s is the worse mistake.
func (m *real) K3sRan() bool {
	_, err := os.Lstat(m.l.Path("/run/k3s"))
	return !errors.Is(err, os.ErrNotExist)
}

// Restart does not wait for programs that cannot be stopped: one of them is why it is called. The
// second way skips even the disks. It keeps trying, because k3s must not start instead.
func (m *real) Restart(ctx context.Context) error {
	for {
		for _, args := range [][]string{{"reboot", "--force"}, {"reboot", "--force", "--force"}} {
			err := m.command(ctx, "systemctl", args...)
			if stop := wait(ctx, m.patience); stop != nil {
				return errors.Join(stop, err)
			}
		}
	}
}
