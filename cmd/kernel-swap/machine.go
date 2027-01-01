package main

import (
	"context"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/check"
	"github.com/abd-ulbasit/kernel-swap/internal/facts"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
	"github.com/abd-ulbasit/kernel-swap/internal/plan"
)

// result is what stays of the last swap, beside the log.
type result struct {
	When     time.Time
	From, To string
	Outcome  string
	Done     bool // the swap ended in mark-done
	Changes  []facts.Change
	Facts    facts.Facts // as they were before the swap
}

// machine is everything the steps do to the node. It is an interface so that the order of the
// steps and every way back can be tested with each step failing in turn.
type machine interface {
	ReadNode() (node.Node, error)
	ReadRestored() (node.Node, error) // also when a program has ended since
	Kernel() (string, error)
	MachineReasons(context.Context, node.Node, string) ([]string, error)
	Verdicts(context.Context, node.Node) ([]check.Verdict, error)
	FixWeights(context.Context, node.Node) ([]string, error)
	WaitWeights(context.Context) error
	Warnings(context.Context) []string
	NewImages() error
	DestroyImages() error
	HasImages() bool
	LoadKernel(ctx context.Context, kernel, id string) error
	UnloadKernel(context.Context) error
	StopK3s(context.Context) error
	StartK3s(context.Context) error
	AfterJump() bool // this kernel was started by a swap
	Hold(context.Context) error
	Held(context.Context) bool
	Unhold(context.Context) error
	Facts(context.Context, node.Node) (facts.Facts, error)
	Save(context.Context, node.Node) error
	Resume(context.Context) error
	Seal(context.Context, *plan.Plan) error
	Room(context.Context, node.Node) error // for the way back
	Jump(context.Context) error
	DiscardPlan(only bool) error // only: the loaded kernel is still there, so the plan is all that can be taken away
	K3sRan() bool
	BeginWork(string) error
	EndWork() error
	Work() string // what was begun and did not end
	Restart(context.Context) error
	OpenPlan() (*plan.Plan, error)
	MarkUsed() error
	Restore(context.Context, *plan.Plan) error
	Abort(context.Context, *plan.Plan) error
	WaitAddress(context.Context) error
	MarkDone() error
	DropImages() error
	CloseShims() error
	Nudge(context.Context) (int, error)
	Record(result) error
	Last() (result, error)
	Log(string, ...any)
	LogTail() string
}
