// Package facts is a flat list of facts about the pods, so one silent fault is one changed line.
// The plan stores it; a fact lost on the way would hide a fault after the jump.
package facts

// Facts maps a name such as "pod/default/postgres-0/cgroup/<path>/cpu.weight" to its value.
type Facts map[string]string

// Change is one line that differs.
type Change struct{ Key, Before, After string }
