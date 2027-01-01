package quiet

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

// Tests replace these two.
var (
	// answer is how long all commands together may wait for the disks. After two minutes Linux itself
	// reports a waiting task as hung.
	answer = 2 * time.Minute
	// grace is how long the way back waits for a disk that had its two minutes. All others but the pods run
	// again by then.
	grace = limit
)

// job is work that waits for a disk. Nobody can kill a process that does, so the only way to give up is
// to go on without it. If the tool waited with everything frozen, sshd too, somebody would have to
// switch the machine off.
type job struct {
	what string
	done chan struct{} // closed at the end, and then err holds what came out
	err  error
	told bool // err was returned to somebody
}

// start gives do the context of this moment: the way back has another one, and do may still run then.
func (m *maker) start(what string, do func(context.Context) error) *job {
	ctx := m.ctx
	j := &job{what: what, done: make(chan struct{})}
	m.jobs = append(m.jobs, j)
	go func() {
		defer close(j.done)
		// Outside this goroutine nobody can catch it, and then nobody would wake the others.
		defer func() {
			if p := recover(); p != nil {
				j.err = fmt.Errorf("%s: panic: %v", what, p)
			}
		}()
		j.err = do(ctx)
	}()
	return j
}

// end waits for a job, but not for ever, and not after a cancel.
func (m *maker) end(j *job) error {
	if j.ended(m.limited) {
		j.told = true
		return j.err
	}
	if err := m.ctx.Err(); err != nil {
		return err
	}
	return fmt.Errorf("%s: no answer from the disk, and all together had %s", j.what, m.limit)
}

// unanswered says whether a job still waits for a disk.
func (m *maker) unanswered() bool {
	return slices.ContainsFunc(m.jobs, func(j *job) bool {
		select {
		case <-j.done:
			return false
		default:
			return true
		}
	})
}

func (j *job) ended(ctx context.Context) bool {
	select {
	case <-j.done:
		return true
	case <-ctx.Done():
		return false
	}
}

// gather waits a little for the jobs that somebody gave up. The pods stand still until this ends. A job
// that has not ended may have taken the only word of a write error with it, so it is remembered.
func (m *maker) gather() error {
	ctx, cancel := context.WithTimeout(m.limited, grace)
	defer cancel()
	var errs []error
	for _, j := range m.jobs {
		if !j.ended(ctx) {
			err := fmt.Errorf("%s: still no answer from the disk", j.what)
			errs = append(errs, err, m.remember(err))
			m.stuck = true
		} else if !j.told {
			errs = append(errs, j.err)
		}
	}
	if !m.lost.Load() {
		errs = append(errs, m.forget())
	}
	return errors.Join(errs...)
}
