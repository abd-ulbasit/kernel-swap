package boot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/quiet"
	"github.com/abd-ulbasit/kernel-swap/internal/run"
)

// Load puts the second kernel in memory with kexec. Nothing changes until Jump.
func Load(ctx context.Context, r run.Runner, root, kernel, cmdline string) error {
	// The name goes into a path, so it must not be able to leave <root>/boot.
	if kernel == "" || strings.Contains(kernel, "/") || strings.Contains(kernel, "..") {
		return fmt.Errorf("load kernel: %q is not a kernel release", kernel)
	}
	dir := filepath.Join(root, "boot")
	vmlinuz, err := firstFile(dir, "vmlinuz-"+kernel)
	if err != nil {
		return fmt.Errorf("load kernel %s: %w", kernel, err)
	}
	initrd, err := firstFile(dir, "initramfs-"+kernel+".img", "initrd.img-"+kernel)
	if err != nil {
		return fmt.Errorf("load kernel %s: %w", kernel, err)
	}
	for i := 1; ; i++ {
		_, err = r.Run(ctx, nil, "kexec", "-s", "-l", vmlinuz, "--initrd="+initrd, "--command-line="+cmdline)
		if err == nil {
			return nil
		}
		if i == loadTries || !strings.Contains(err.Error(), noMemory) || ctx.Err() != nil {
			return fmt.Errorf("load kernel %s: %w", kernel, err)
		}
		time.Sleep(loadPause)
	}
}

// The kernel asks for the pages of the second one with __GFP_NORETRY: it gives up at the first page
// that is not free at once, also when most of the memory is only a copy of files. By asking it has
// told the kernel to make room, so a moment later it works. The pods still run undisturbed then.
const (
	noMemory  = "Cannot allocate memory"
	loadTries = 4
)

var loadPause = time.Second

// firstFile is the first of the names that is a regular file in dir.
func firstFile(dir string, names ...string) (string, error) {
	for _, name := range names {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path, nil
		}
	}
	return "", fmt.Errorf("no file %s in %s", strings.Join(names, " or "), dir)
}

// Unload forgets the loaded kernel. It is fine if none is loaded. -s as in Load: a locked down
// kernel refuses the older call.
func Unload(ctx context.Context, r run.Runner) error {
	if _, err := r.Run(ctx, nil, "kexec", "-s", "-u"); err != nil {
		return fmt.Errorf("unload the loaded kernel: %w", err)
	}
	return nil
}

// jumpNow is replaced in tests.
var jumpNow = jump

// Jump makes the disks quiet and starts the loaded kernel at once. No service is stopped. It comes
// back only with an error, and then the machine runs on as before.
//
// Why not "kexec -e": that program first takes all network interfaces down, and nobody brings them up
// again if the kernel then refuses. And it is read from the disk that was just made quiet.
func Jump(ctx context.Context, r run.Runner, root string) error {
	back, err := quiet.Make(ctx, r, root)
	if err == nil {
		if err = jumpNow(); err == nil {
			err = errors.New("the kernel took the call, and still runs")
		}
		err = errors.Join(err, back())
	}
	return fmt.Errorf("jump to the loaded kernel: %w", err)
}
