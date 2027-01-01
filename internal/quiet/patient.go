package quiet

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync/atomic"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/patient"
)

// Tests replace these three.
var (
	// answer is how long a disk may complete nothing at all while somebody waits for it. After two minutes
	// Linux itself reports a waiting task as hung.
	answer = 2 * time.Minute
	// longest is for a disk that goes on answering and does not get done. Everything is frozen, sshd too,
	// so this cannot be for ever. Seven minutes is what the limits of the single commands once made together.
	longest = 7 * time.Minute
	// grace is how long the way back waits when a disk seems to be dead. All others but the pods run again
	// by then.
	grace = limit
)

const look = time.Second

// moment is what each command on the way back gets in any case. Its disk may be fine and only another one dead.
const moment = time.Second

// job is work that waits for a disk. Nobody can kill a process that does, so the only way to give up is
// to go on without it. If the tool waited with everything frozen, sshd too, somebody would have to
// switch the machine off.
type job struct {
	what string
	done chan struct{} // closed at the end, and then err holds what came out
	err  error
	told bool // err was returned to somebody

	waits atomic.Pointer[waiting]
	// What silent saw last.
	on       *waiting
	answered uint64
	since    time.Time
}

// waiting is for which disks a job waits now, and what they had completed when it began to.
type waiting struct {
	answered func() uint64
	counted  bool
	before   uint64
	from     time.Time
}

// waitsFor is called before each command. A disk that nobody counts seems silent from there on.
func (j *job) waitsFor(answered func() uint64, err error) {
	if err != nil {
		answered = func() uint64 { return 0 }
	}
	j.waits.Store(&waiting{answered, err == nil, answered(), time.Now()})
}

// counted says whether silence means anything: does somebody count what this disk completes?
func (j *job) counted() bool { return j.waits.Load().counted }

// silent is how long the job has waited since its disk completed something. If nobody asked for a while it
// says too little, never too much.
func (j *job) silent() time.Duration {
	on := j.waits.Load()
	if on != j.on {
		j.on, j.answered, j.since = on, on.before, on.from
	}
	if n := on.answered(); n != j.answered {
		j.answered, j.since = n, time.Now()
	}
	return time.Since(j.since)
}

// over does not look at a clock. A select over both would leave it to chance, once the time is over.
func (j *job) over() bool {
	select {
	case <-j.done:
		return true
	default:
		return false
	}
}

// start gives do the context of this moment: the way back has another one, and do may still run then.
func (m *maker) start(what string, do func(context.Context, *job) error) *job {
	ctx := m.ctx
	j := &job{what: what, done: make(chan struct{})}
	j.waitsFor(nil, errors.New("it has not begun"))
	m.jobs = append(m.jobs, j)
	go func() {
		defer close(j.done)
		// Outside this goroutine nobody can catch it, and then nobody would wake the others.
		defer func() {
			if p := recover(); p != nil {
				j.err = fmt.Errorf("%s: panic: %v", what, p)
			}
		}()
		j.err = do(ctx, j)
	}()
	return j
}

// end waits for a job, but not for ever, and not after a cancel.
func (m *maker) end(j *job) error {
	from := time.Now()
	ticks := time.NewTicker(min(look, answer))
	defer ticks.Stop()
	for {
		if j.over() {
			j.told = true
			return j.err
		}
		if err := m.ctx.Err(); err != nil {
			return err
		}
		began, silent := time.Since(m.began), j.silent()
		if !j.counted() {
			silent = min(silent, time.Since(from)) // only the clock is left, so it starts late
		}
		switch {
		case silent >= answer:
			return fmt.Errorf("%s: no answer from the disk for %s", j.what, answer)
		case !m.goingBack && m.other(j, func(o *job) bool { return o.counted() && o.silent() >= answer }):
			return fmt.Errorf("%s: another command had no answer from its disk for %s", j.what, answer)
		case m.goingBack && began >= grace && silent >= moment && m.other(j, (*job).seemsDead):
			return fmt.Errorf("%s: no answer from the disk, and another command waits for one already", j.what)
		case began >= m.longest && time.Since(from) >= moment: // one before may have used up all the time
			return fmt.Errorf("%s: the disk is too slow, it was not done after %s", j.what, m.longest)
		}
		select {
		case <-j.done:
		case <-m.ctx.Done():
		case <-ticks.C:
		}
	}
}

// other says whether one of the other jobs that have not ended is like that.
func (m *maker) other(than *job, like func(*job) bool) bool {
	return slices.ContainsFunc(m.jobs, func(j *job) bool { return j != than && !j.over() && like(j) })
}

// seemsDead is enough on the way back, where the pods need no disk. It may be wrong for a slow one.
func (j *job) seemsDead() bool { return j.silent() >= grace }

// gather waits a little for the jobs that somebody gave up. The pods stand still until this ends. A job
// that has not ended may have taken the only word of a write error with it, so it is remembered.
func (m *maker) gather() error {
	from := time.Now()
	if m.other(nil, (*job).seemsDead) {
		from = m.began // the way back waited for it already
	}
	late := time.After(grace - time.Since(from))
	var errs []error
	for _, j := range m.jobs {
		select {
		case <-j.done:
		case <-late:
			late = closed // for the next one the time is over too
		}
		if !j.over() {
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

var closed = func() <-chan time.Time { c := make(chan time.Time); close(c); return c }()

func (m *maker) layout() node.Layout { return node.Layout{Root: m.root} }

// disk is what the disks of a mount have completed.
func (m *maker) disk(mount node.Mount) (func() uint64, error) {
	return patient.DiskOf(m.layout(), mount.Source)
}
