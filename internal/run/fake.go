package run

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Call is one command a Fake was asked to run.
type Call struct {
	Name  string
	Args  []string
	Stdin []byte
}

// Line is the command line, with one space between words.
func (c Call) Line() string { return strings.Join(append([]string{c.Name}, c.Args...), " ") }

type answer struct {
	prefix string
	stdout []byte
	err    error
}

// Fake is a Runner for tests. It runs nothing. The zero value is ready to use.
type Fake struct {
	mu      sync.Mutex
	calls   []Call
	answers []answer
	failAt  int
	failErr error
}

// Answer sets the result for command lines that start with prefix. The longest prefix wins.
func (f *Fake) Answer(prefix string, stdout []byte, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers = append(f.answers, answer{prefix, stdout, err})
}

// FailNth makes the nth call, counted from 1, fail with err.
func (f *Fake) FailNth(n int, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failAt, f.failErr = n, err
}

// Calls returns what was asked for, in order.
func (f *Fake) Calls() []Call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

// Run records the call and gives the prepared answer, or nothing and no error.
func (f *Fake) Run(_ context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	call := Call{name, slices.Clone(args), slices.Clone(stdin)}
	f.calls = append(f.calls, call)
	line := call.Line()
	if len(f.calls) == f.failAt {
		return nil, fmt.Errorf("run %s: %w", line, f.failErr)
	}
	var best *answer
	for i, a := range f.answers {
		if strings.HasPrefix(line, a.prefix) && (best == nil || len(a.prefix) >= len(best.prefix)) {
			best = &f.answers[i]
		}
	}
	if best == nil {
		return nil, nil
	}
	return slices.Clone(best.stdout), best.err
}
