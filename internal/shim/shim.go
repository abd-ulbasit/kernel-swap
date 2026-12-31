// Package shim gives a restored container back to containerd: it starts the container's shim and
// asks it to create the task from a CRIU image, as containerd would have done.
// k3s finds the shim again through the bootstrap.json it leaves in the bundle.
// If it were wrong, the program would be back but k3s would not know it, and would start a second
// one beside it, or a log line written before k3s came up would be lost.
package shim

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	task "github.com/containerd/containerd/api/runtime/task/v3"
	runcopts "github.com/containerd/containerd/api/types/runc/options"
	"github.com/containerd/ttrpc"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"

	"github.com/abd-ulbasit/kernel-swap/internal/output"
)

// Container is one to start.
type Container struct {
	ID, Bundle     string
	Image          string // CRIU's folder, "" starts it fresh, as for a sandbox
	Stdout, Stderr string // its named pipes, "" for none
	// Files with what it had printed and k3s had not read, "" for none.
	KeptStdout, KeptStderr string
}

// Starter starts one container from its bundle.
type Starter interface {
	Start(ctx context.Context, c Container) (pid int, err error)
}

// Containerd starts shims the way containerd does. It holds the containers' pipes open until Close.
type Containerd struct {
	Bin, Socket string        // the shim program, and containerd's socket
	Env         []string      // added for the shim, which looks for runc and criu in PATH
	Timeout     time.Duration // for one Start, one minute if zero

	mu   sync.Mutex
	held []*os.File
}

const namespace = "k8s.io"

// Start starts the shim, creates the task and starts it. It returns the process number.
func (c *Containerd) Start(ctx context.Context, x Container) (int, error) {
	timeout := c.Timeout
	if timeout == 0 {
		timeout = time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	pid, err := c.start(ctx, x)
	if err != nil {
		return 0, fmt.Errorf("start container %s: %w%s", x.ID, err, restoreErrors(x.Bundle))
	}
	return pid, nil
}

func (c *Containerd) start(ctx context.Context, x Container) (int, error) {
	options, err := bundleOptions(x.Bundle)
	if err != nil {
		return 0, err
	}
	// The pipes are held before the shim runs, so nothing it writes finds them without a reader.
	pipes := []string{x.Stdout, x.Stderr}
	// Only the bundle that started a shim has a log pipe.
	log := filepath.Join(x.Bundle, "log")
	if _, err := os.Lstat(log); !errors.Is(err, fs.ErrNotExist) {
		pipes = append(pipes, log)
	}
	if err := c.hold(pipes...); err != nil {
		return 0, err
	}
	// Before the program runs, so that its next line comes after these.
	for pipe, file := range map[string]string{x.Stdout: x.KeptStdout, x.Stderr: x.KeptStderr} {
		if file == "" {
			continue
		}
		if err := output.PutBack(pipe, file); err != nil {
			return 0, err
		}
	}
	address, err := c.startShim(ctx, x.Bundle, x.ID)
	if err != nil {
		return 0, err
	}
	return createTask(ctx, address, &task.CreateTaskRequest{
		ID: x.ID, Bundle: x.Bundle, Checkpoint: x.Image, Stdout: x.Stdout, Stderr: x.Stderr, Options: options,
	})
}

// bundleOptions passes on what containerd wrote into the bundle, unchanged.
func bundleOptions(bundle string) (*anypb.Any, error) {
	data, err := os.ReadFile(filepath.Join(bundle, "options.json"))
	if err != nil {
		return nil, err
	}
	var o runcopts.Options
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields() // an option we do not know would be dropped
	if err := d.Decode(&o); err != nil {
		return nil, fmt.Errorf("options.json: %w", err)
	}
	value, err := proto.Marshal(&o)
	if err != nil {
		return nil, err
	}
	return &anypb.Any{TypeUrl: "containerd.runc.v1.Options", Value: value}, nil
}

// hold opens each pipe for reading and writing, which never waits, and reads nothing. What is in
// the pipe stays for k3s.
func (c *Containerd) hold(paths ...string) error {
	for _, path := range paths {
		if path == "" {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeNamedPipe == 0 {
			return fmt.Errorf("%s is not a named pipe", path)
		}
		f, err := os.OpenFile(path, os.O_RDWR|syscall.O_NONBLOCK, 0)
		if err != nil {
			return err
		}
		c.mu.Lock()
		c.held = append(c.held, f)
		c.mu.Unlock()
	}
	return nil
}

// Close lets go of the pipes.
func (c *Containerd) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	var errs []error
	for _, f := range c.held {
		errs = append(errs, f.Close())
	}
	c.held = nil
	return errors.Join(errs...)
}

// startShim runs "<shim> ... start", which leaves a shim running and prints where it listens.
func (c *Containerd) startShim(ctx context.Context, bundle, id string) (string, error) {
	cmd := exec.CommandContext(ctx, c.Bin, "-namespace", namespace, "-address", c.Socket,
		"-publish-binary", "/bin/true", "-id", id, "start")
	cmd.Dir = bundle
	cmd.Env = append(append(os.Environ(), c.Env...),
		"TTRPC_ADDRESS="+c.Socket+".ttrpc", "GRPC_ADDRESS="+c.Socket, "NAMESPACE="+namespace)
	cmd.WaitDelay = time.Second
	var out, complaint bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &complaint
	// The shim left behind may still hold the output. The answer is complete by then.
	if err := cmd.Run(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return "", fmt.Errorf("start the shim %s: %w: %s", c.Bin, err, strings.TrimSpace(complaint.String()))
	}
	address, err := parseAddress(out.Bytes())
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(bootstrap{Version: 3, Address: address, Protocol: "ttrpc"})
	if err != nil {
		return "", err
	}
	return address, os.WriteFile(filepath.Join(bundle, "bootstrap.json"), data, 0o600)
}

func createTask(ctx context.Context, address string, request *task.CreateTaskRequest) (int, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", strings.TrimPrefix(address, "unix://"))
	if err != nil {
		return 0, err
	}
	client := ttrpc.NewClient(conn)
	defer client.Close()
	service := task.NewTTRPCTaskClient(client)
	md := ttrpc.MD{}
	md.Set("containerd-namespace-ttrpc", namespace)
	ctx = ttrpc.WithMetadata(ctx, md)
	if _, err := service.Create(ctx, request); err != nil {
		return 0, fmt.Errorf("create the task: %w", err)
	}
	started, err := service.Start(ctx, &task.StartRequest{ID: request.ID})
	if err != nil {
		return 0, fmt.Errorf("start the task: %w", err)
	}
	return int(started.Pid), nil
}

// restoreErrors are the first Error lines of CRIU's restore log, if there is one.
func restoreErrors(bundle string) string {
	var out []string
	for _, name := range []string{"work/restore.log", "restore.log"} {
		data, err := os.ReadFile(filepath.Join(bundle, name))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			if strings.Contains(line, "Error") && len(out) < 4 {
				out = append(out, line)
			}
		}
	}
	if len(out) == 0 {
		return ""
	}
	return "\n" + strings.Join(out, "\n")
}
