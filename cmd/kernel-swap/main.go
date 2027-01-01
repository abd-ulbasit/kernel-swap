// Command kernel-swap changes the kernel under a running k3s node and keeps the pods' memory.
// This package is the flags, the order of the steps and the way back from each of them.
// If the order or a way back were wrong, a failed swap would leave pods frozen, the network
// blocked or k3s stopped, or an old image would be restored over newer files.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

const usage = `usage: kernel-swap <command>
  check [--to KERNEL]                              say which pods will survive
  prepare                                          install the boot units
  swap --to KERNEL [--dry-run] [--ssh-port 22]     change the kernel
  hold [--ssh-port 22]                             block pod traffic (the early boot unit)
  hold off                                         open the traffic again
  discard                                          end a plan and a loaded kernel (runs before k3s)
  boot                                             restore the pods (the boot unit)
  verify [--json]                                  did the last swap end well, and is it still so
  status                                           the last swap
`

func main() {
	// A lost SSH connection must not end a swap half way.
	signal.Ignore(syscall.SIGHUP, syscall.SIGPIPE)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	code := command(ctx, os.Args[1:], os.Stdout)
	stop()
	os.Exit(code)
}

type arguments struct {
	name, to string
	dryRun   bool
	off      bool
	json     bool
	sshPort  int
}

func parse(args []string) (arguments, error) {
	var a arguments
	if len(args) == 0 {
		return a, errors.New("no command")
	}
	a.name = args[0]
	set := flag.NewFlagSet(a.name, flag.ContinueOnError)
	set.SetOutput(io.Discard)
	switch a.name {
	case "swap":
		set.StringVar(&a.to, "to", "", "")
		set.BoolVar(&a.dryRun, "dry-run", false, "")
		set.IntVar(&a.sshPort, "ssh-port", 22, "")
	case "check":
		set.StringVar(&a.to, "to", "", "")
	case "hold":
		set.IntVar(&a.sshPort, "ssh-port", 0, "")
	case "boot": // whatever follows, the pods have to be seen to
		return a, nil
	case "verify":
		set.BoolVar(&a.json, "json", false, "")
	case "prepare", "status", "discard":
	default:
		return a, fmt.Errorf("unknown command %q", a.name)
	}
	rest := args[1:]
	if a.name == "hold" && len(rest) > 0 && rest[0] == "off" {
		a.off, rest = true, rest[1:]
	}
	if err := set.Parse(rest); err != nil {
		return a, err
	}
	if set.NArg() > 0 || a.name == "swap" && a.to == "" {
		return a, errors.New("wrong arguments")
	}
	return a, nil
}

// env is what the k3s programs need: k3s brings its own runc and iptables. Its folder comes last,
// because it also has a small tar, which CRIU cannot work with.
func env(l node.Layout) []string {
	path := strings.Join([]string{cmp.Or(os.Getenv("PATH"), systemPath), filepath.Join(l.Bin(), "aux"), l.Bin()}, ":")
	// The new mount interface refuses some of the old option strings.
	return []string{"PATH=" + path, "LIBMOUNT_FORCE_MOUNT2=always"}
}

// systemPath is for a caller without a PATH.
const systemPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin"

// saveLimit is how long one command may take, also the save of one container. restoreLimit is longer:
// after the jump there is no way back.
const (
	saveLimit    = 10 * time.Minute
	restoreLimit = 15 * time.Minute
)

func command(ctx context.Context, args []string, out io.Writer) int {
	a, err := parse(args)
	if err != nil {
		fmt.Fprintf(out, "%v\n%s", err, usage)
		return 2
	}
	l := node.Layout{Root: "/"}
	return runCommand(ctx, newMachine(l, run.Real{Limit: saveLimit, Env: env(l)}, out), a, out)
}

func runCommand(ctx context.Context, m *real, a arguments, out io.Writer) int {
	m.sshPort = a.sshPort
	defer m.close()
	switch a.name {
	case "check":
		return checkPods(ctx, m, a.to, out)
	case "verify":
		return verify(ctx, m, a.json, out)
	case "status":
		return status(m, out)
	}
	return change(ctx, m, a, out)
}

// change runs the commands that change the machine, one at a time: a second swap would delete
// the images of the first.
func change(ctx context.Context, m *real, a arguments, out io.Writer) int {
	switch {
	case a.off:
		begin(m, "hold-off")
		unlock, err := m.lock()
		if errors.Is(err, errBusy) {
			return report(out, err)
		}
		if err == nil { // on a disk that cannot be written it still has to work
			defer unlock()
		}
		return report(out, holdOff(ctx, m, out))
	case a.name == "hold": // runs before the others can, and must not wait
		begin(m, "early-hold")
		return report(out, m.Hold(ctx))
	case a.name == "discard":
		unlock, err := m.lock()
		if err == nil {
			defer unlock()
		}
		discard(ctx, m, !errors.Is(err, errBusy), out)
		return 0
	}
	take := m.lock
	if a.name == "boot" {
		take = func() (func(), error) { return m.lockForBoot(ctx) }
	}
	unlock, err := take()
	if err != nil {
		return report(out, err) // after "boot" systemd then runs "hold off"
	}
	defer unlock()
	switch a.name {
	case "boot":
		return bootSteps(ctx, m, out)
	case "swap":
		return swap(ctx, m, a.to, a.dryRun, out)
	}
	binary, err := os.Executable()
	if err == nil {
		err = m.prepare(ctx, binary)
	}
	return report(out, err)
}

func report(out io.Writer, err error) int {
	if err != nil {
		fmt.Fprintln(out, err)
		return 1
	}
	return 0
}
