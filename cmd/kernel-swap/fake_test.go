package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/abd-ulbasit/kernel-swap/internal/check"
	"github.com/abd-ulbasit/kernel-swap/internal/facts"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/plan"
)

var boom = errors.New("boom")

// fake is a machine that only keeps track of what state it is in. A step that is told to fail
// does its work first and then fails: the worst case for the way back.
type fake struct {
	paused, held, k3sStopped, images, loaded, restored, restarted bool

	events []string
	trace  []string // events and the step lines of the log, in order
	logged []string // every line of the log
	count  map[string]int
	fail   string // the event that fails, such as "Save" or "ReadNode#2"
	fail2  string // a second one
	k3sRan bool
	work   string
	shut   bool // the traffic can never be opened
	stuck  bool // unload and discard always fail
	only   bool // what DiscardPlan was told last
	normal bool // a boot that no swap began
	// settle: from this look at the facts on, they are as before. 0: never.
	settle   int
	panics   bool
	cancel   context.CancelFunc // called at fail instead of returning boom
	reasons  []string
	warnings []string
	later    []string // reasons of the second look
	before   facts.Facts
	after    facts.Facts
	noPlan   error

	sealed  *plan.Plan
	loadID  string
	results []result
}

func newFake() *fake {
	return &fake{count: map[string]int{}, before: facts.Facts{"a": "1"}, after: facts.Facts{"a": "1"}}
}

// do records an event and says whether it fails.
func (f *fake) do(ctx context.Context, name string) error {
	f.count[name]++
	if n := f.count[name]; n > 1 {
		name = fmt.Sprintf("%s#%d", name, n)
	}
	f.events = append(f.events, name)
	f.trace = append(f.trace, name)
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	if name == f.fail2 {
		return boom
	}
	if name != f.fail {
		return nil
	}
	if f.cancel != nil {
		f.cancel()
		return context.Canceled
	}
	if f.panics {
		panic("oh " + name)
	}
	return boom
}

func (f *fake) has(name string) bool { return slices.Contains(f.events, name) }

var oneNode = node.Node{Pods: []node.Pod{{Namespace: "default", Name: "db-0"}}}

func (f *fake) ReadNode() (node.Node, error)     { return oneNode, f.do(nil, "ReadNode") }
func (f *fake) ReadRestored() (node.Node, error) { return oneNode, f.do(nil, "ReadRestored") }
func (f *fake) Kernel() (string, error)          { return "7.2-old", f.do(nil, "Kernel") }
func (f *fake) MachineReasons(ctx context.Context, _ node.Node, _ string) ([]string, error) {
	err := f.do(ctx, "MachineReasons")
	if f.count["MachineReasons"] > 1 {
		return f.later, err
	}
	return f.reasons, err
}
func (f *fake) Verdicts(ctx context.Context, _ node.Node) ([]check.Verdict, error) {
	return []check.Verdict{{Pod: "default/db-0"}}, f.do(ctx, "Verdicts")
}
func (f *fake) FixWeights(ctx context.Context, _ node.Node) ([]string, error) {
	return nil, f.do(ctx, "FixWeights")
}
func (f *fake) WaitWeights(ctx context.Context) error { return f.do(ctx, "WaitWeights") }
func (f *fake) Warnings(context.Context) []string     { return f.warnings }
func (f *fake) NewImages() error                      { f.images = true; return f.do(nil, "NewImages") }
func (f *fake) DestroyImages() error                  { f.images = false; return f.do(nil, "DestroyImages") }
func (f *fake) HasImages() bool                       { return f.images }
func (f *fake) LoadKernel(ctx context.Context, _, id string) error {
	f.loaded, f.loadID = true, id
	return f.do(ctx, "LoadKernel")
}
func (f *fake) UnloadKernel(ctx context.Context) error {
	if f.stuck {
		return boom
	}
	f.loaded = false
	return f.do(ctx, "UnloadKernel")
}
func (f *fake) StopK3s(ctx context.Context) error {
	f.k3sStopped = true
	return f.do(ctx, "StopK3s")
}
func (f *fake) StartK3s(ctx context.Context) error {
	err := f.do(ctx, "StartK3s")
	if ctx.Err() == nil {
		f.k3sStopped = false
	}
	return err
}
func (f *fake) Hold(ctx context.Context) error { f.held = true; return f.do(ctx, "Hold") }
func (f *fake) Held(context.Context) bool      { return f.held }
func (f *fake) AfterJump() bool                { return !f.normal }
func (f *fake) Unhold(ctx context.Context) error {
	err := f.do(ctx, "Unhold")
	if ctx.Err() == nil && !f.shut {
		f.held = false
	}
	if f.shut {
		return boom
	}
	return err
}
func (f *fake) Facts(ctx context.Context, _ node.Node) (facts.Facts, error) {
	err := f.do(ctx, "Facts")
	if f.settle > 0 && f.count["Facts"] >= f.settle {
		return f.before, err
	}
	if f.sealed != nil || f.has("Restore") {
		return f.after, err
	}
	return f.before, err
}
func (f *fake) Save(ctx context.Context, _ node.Node) error {
	f.paused = true
	return f.do(ctx, "Save")
}
func (f *fake) Resume(ctx context.Context) error {
	err := f.do(ctx, "Resume")
	if ctx.Err() == nil {
		f.paused = false
	}
	return err
}
func (f *fake) DiscardPlan(only bool) error {
	f.only = only
	if f.stuck {
		return boom
	}
	return f.do(nil, "DiscardPlan")
}
func (f *fake) Work() string                { return f.work }
func (f *fake) BeginWork(kind string) error { f.work = kind; return f.do(nil, "BeginWork") }
func (f *fake) EndWork() error              { f.work = ""; return f.do(nil, "EndWork") }
func (f *fake) Restart(ctx context.Context) error {
	f.restarted = true
	return f.do(ctx, "Restart")
}
func (f *fake) K3sRan() bool { return f.k3sRan }
func (f *fake) Seal(ctx context.Context, p *plan.Plan) error {
	f.sealed = p
	return f.do(ctx, "Seal")
}
func (f *fake) Room(ctx context.Context, _ node.Node) error { return f.do(ctx, "Room") }
func (f *fake) Jump(ctx context.Context) error              { return f.do(ctx, "Jump") }
func (f *fake) OpenPlan() (*plan.Plan, error) {
	if err := f.do(nil, "OpenPlan"); err != nil {
		return nil, err
	}
	if f.noPlan != nil {
		return nil, f.noPlan
	}
	return &plan.Plan{From: "7.2-old", To: "7.3", Node: oneNode, Facts: f.before}, nil
}
func (f *fake) MarkUsed() error { return f.do(nil, "MarkUsed") }
func (f *fake) Restore(ctx context.Context, _ *plan.Plan) error {
	f.restored = true
	return f.do(ctx, "Restore")
}
func (f *fake) Abort(ctx context.Context, _ *plan.Plan) error {
	err := f.do(ctx, "Abort")
	if ctx.Err() == nil {
		f.restored = false
	}
	return err
}
func (f *fake) WaitAddress(ctx context.Context) error { return f.do(ctx, "WaitAddress") }
func (f *fake) MarkDone() error                       { return f.do(nil, "MarkDone") }
func (f *fake) DropImages() error                     { f.images = false; return f.do(nil, "DropImages") }
func (f *fake) CloseShims() error                     { return f.do(nil, "CloseShims") }
func (f *fake) Record(r result) error {
	f.results = append(f.results, r)
	return f.do(nil, "Record")
}
func (f *fake) Last() (result, error) {
	if len(f.results) == 0 {
		return result{}, errors.New("no result")
	}
	return f.results[len(f.results)-1], nil
}
func (f *fake) Log(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	f.logged = append(f.logged, line)
	if strings.HasPrefix(line, "step ") {
		f.trace = append(f.trace, line)
	}
}
func (f *fake) Nudge(ctx context.Context) (int, error) { return 1, f.do(ctx, "Nudge") }
func (f *fake) LogTail() string                        { return "" }
