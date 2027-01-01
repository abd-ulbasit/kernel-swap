package save

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// saversLimit is how long a save that lost its kernel-swap may take to end.
var saversLimit = 15 * time.Minute

// waitForSavers waits for each runc and CRIU that still saves a container. They go on when kernel-swap
// is killed. CRIU thaws a container while it works, so runc says that it runs, and at the end CRIU
// freezes it again. Who wakes the pods before that leaves one frozen for ever, and nobody hears of it.
// They are never killed: CRIU holds the open connections in a state that only CRIU can end.
func waitForSavers(ctx context.Context, l node.Layout) error {
	for end := time.Now().Add(saversLimit); ; {
		who, err := oneSaver(l)
		if err != nil || who == "" {
			return err
		}
		if time.Now().After(end) {
			return fmt.Errorf("after %s %s still works on a container", saversLimit, who)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// oneSaver names one process that saves a container, "" if there is none.
func oneSaver(l node.Layout) (string, error) {
	entries, err := os.ReadDir(l.Path("/proc"))
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue // not a process
		}
		data, err := os.ReadFile(filepath.Join(l.Path("/proc"), e.Name(), "cmdline"))
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			continue // it just ended
		}
		if err != nil {
			return "", err
		}
		words := strings.Split(strings.TrimRight(string(data), "\x00"), "\x00")
		name := filepath.Base(words[0])
		if name == "criu" || name == "runc" && slices.Contains(words, "checkpoint") {
			return fmt.Sprintf("process %s (%s)", e.Name(), strings.Join(words, " ")), nil
		}
	}
	return "", nil
}
