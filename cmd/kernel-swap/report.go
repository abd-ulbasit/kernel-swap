package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/facts"
)

// checkPods prints one line per pod, and the machine's own reasons if a kernel is named.
func checkPods(ctx context.Context, m machine, kernel string, out io.Writer) int {
	n, err := m.ReadNode()
	if err != nil {
		return report(out, err)
	}
	verdicts, err := m.Verdicts(ctx, n)
	if err != nil {
		return report(out, err)
	}
	code := 0
	for _, v := range verdicts {
		if len(v.Reasons) == 0 {
			fmt.Fprintf(out, "%s: will survive\n", v.Pod)
			continue
		}
		code = 3
		fmt.Fprintf(out, "%s: will not, because %s\n", v.Pod, strings.Join(v.Reasons, "; "))
	}
	// Also without a kernel: a node with a NetworkPolicy refuses every swap, whatever its pods are like.
	reasons, err := m.MachineReasons(ctx, n, kernel)
	if err != nil {
		return report(out, err)
	}
	for _, r := range reasons {
		code = 3
		fmt.Fprintln(out, "no swap on this machine, because", r)
	}
	if kernel == "" {
		fmt.Fprintln(out, "the new kernel was not looked at: name it with --to")
	}
	return code
}

type difference struct {
	Key    string `json:"key"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type verdict struct {
	Result  string       `json:"result"`
	Changes []difference `json:"changes"`
}

// cannotChange picks the facts that stay as they are while the pods run: which containers there
// are, their first process, their mounts, and the firewall inside the pods.
func cannotChange(key string) bool {
	if !strings.HasPrefix(key, "pod/") {
		return false
	}
	if strings.Contains(key, "/net/firewall/") {
		return true
	}
	return strings.Contains(key, "/container/") &&
		(strings.HasSuffix(key, "/id") || strings.HasSuffix(key, "/process/1") || strings.Contains(key, "/mount/"))
}

// verify is part of a good run: it ends with 0 only if the last swap ended in mark-done and what
// cannot change by itself is as before the swap. It returns all differences for people to read.
func verify(ctx context.Context, m machine, asJSON bool, out io.Writer) int {
	all, err := since(ctx, m)
	v, code := verdict{Result: "ok", Changes: []difference{}}, 0
	for _, c := range all {
		if cannotChange(c.Key) {
			v.Result, code = "differences", 4
			v.Changes = append(v.Changes, difference(c))
		}
	}
	if err != nil {
		v.Result, code = err.Error(), 1
	}
	if asJSON {
		line, err := json.Marshal(v)
		if err != nil {
			return report(out, err)
		}
		fmt.Fprintf(out, "%s\n", line)
		return code
	}
	how := "well"
	if last, err := m.Last(); err == nil && last.Outcome != "ok" {
		how = last.Outcome // it may say that programs ended
	}
	switch code {
	case 0:
		fmt.Fprintln(out, "the last swap ended "+how+", and the pods it brought back are still the same")
	case 4:
		fmt.Fprintln(out, "the last swap ended "+how+", and now these pods are not the same any more:")
	default:
		fmt.Fprintln(out, strings.ReplaceAll(v.Result, "\n", " | "))
	}
	var usual []facts.Change
	for _, c := range all {
		if cannotChange(c.Key) {
			printChanges(out, []facts.Change{c})
		} else {
			usual = append(usual, c)
		}
	}
	if len(usual) > 0 {
		fmt.Fprintln(out, "changed since then, as on every node that runs:")
		inShort(out, usual)
	}
	return code
}

// inShort prints how many changes there are of one kind if there are more than two. k3s alone writes
// hundreds of firewall rules anew at each start.
func inShort(out io.Writer, changes []facts.Change) {
	kind := func(c facts.Change) string {
		parts := strings.Split(c.Key, "/")
		if parts[0] == "pod" { // pod/<namespace>/<name>/<kind>/...
			return strings.Join(parts[:min(4, len(parts))], "/")
		}
		return strings.Join(parts[:min(2, len(parts))], "/")
	}
	for len(changes) > 0 {
		n := 1
		for n < len(changes) && kind(changes[n]) == kind(changes[0]) {
			n++
		}
		if n > 2 {
			fmt.Fprintf(out, "%s: %d changes\n", kind(changes[0]), n)
		} else {
			printChanges(out, changes[:n])
		}
		changes = changes[n:]
	}
}

// since compares the node now with the facts of the last swap, if that swap ended well.
func since(ctx context.Context, m machine) ([]facts.Change, error) {
	last, err := m.Last()
	if err != nil {
		return nil, fmt.Errorf("nothing to compare with: %w", err)
	}
	if !last.Done || last.Facts == nil {
		return nil, fmt.Errorf("the last swap did not end in mark-done: %s", last.Outcome)
	}
	n, err := m.ReadRestored()
	if err != nil {
		return nil, err
	}
	now, err := m.Facts(ctx, n)
	if err != nil {
		return nil, err
	}
	return facts.Compare(last.Facts, now), nil
}

func status(m machine, out io.Writer) int {
	last, err := m.Last()
	if err != nil {
		fmt.Fprintf(out, "no result of a swap: %v\n", err)
	} else {
		fmt.Fprintf(out, "%s %s -> %s: %s\n", last.When.Format(time.RFC3339), last.From, last.To, last.Outcome)
		printChanges(out, last.Changes)
	}
	fmt.Fprint(out, m.LogTail())
	return 0
}
