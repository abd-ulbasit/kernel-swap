package units

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

type recorder struct {
	lines []string
	err   error
}

func (r *recorder) Run(_ context.Context, _ []byte, name string, args ...string) ([]byte, error) {
	r.lines = append(r.lines, name+" "+strings.Join(args, " "))
	return nil, r.err
}

func TestSet(t *testing.T) {
	r := &recorder{}
	err := Set(t.Context(), r, "kubepods-pod1.slice", map[string]string{
		"cpu.weight": "4", "cpu.max": "50000 100000", "memory.max": "178257920", "memory.high": "max", "memory.low": "0", "memory.min": "73400320",
		"memory.swap.max": "max", "pids.max": "4096", "cpuset.cpus": "0-1", "cpuset.mems": "0", "memory.oom.group": "0", "cpu.idle": "0"})
	want := []string{"systemctl set-property --runtime -- kubepods-pod1.slice CPUQuota=50.00% CPUQuotaPeriodSec=100000us CPUWeight=4 AllowedCPUs=0-1 AllowedMemoryNodes=0 " +
		"MemoryHigh=infinity MemoryLow=0 MemoryMax=178257920 MemoryMin=73400320 MemorySwapMax=infinity TasksMax=4096"}
	if err != nil || !slices.Equal(r.lines, want) {
		t.Errorf("%v\ngot  %q\nwant %q", err, r.lines, want)
	}
	boom := errors.New("boom")
	if err := Set(t.Context(), &recorder{err: boom}, "a.slice", map[string]string{"cpu.weight": "1"}); !errors.Is(err, boom) {
		t.Errorf("got %v", err)
	}
	// systemctl without a property would be an error, and there is nothing to do.
	r = &recorder{}
	if err := Set(t.Context(), r, "a.slice", map[string]string{"cpu.idle": "0", "cpuset.cpus": "", "cpuset.mems": ""}); err != nil || r.lines != nil {
		t.Errorf("%v %q", err, r.lines)
	}
}

func TestQuota(t *testing.T) {
	for in, want := range map[string]string{
		"max 100000": "CPUQuota=", "100000 100000": "CPUQuota=100.00%", "250000 100000": "CPUQuota=250.00%", "1000 100000": "CPUQuota=1.00%",
		"1005 100000": "CPUQuota=1.01%", "1 1000000": "CPUQuota=0.01%", "10000 50000": "CPUQuota=20.00%",
	} {
		got, err := Properties(map[string]string{"cpu.max": in})
		if err != nil || len(got) != 2 || got[0] != want {
			t.Errorf("%s: %q %v, want %s", in, got, err, want)
		}
	}
}

func TestUnreadableValues(t *testing.T) {
	for _, files := range []map[string]string{{"cpu.max": ""}, {"cpu.max": "max"}, {"cpu.max": "1 0"}, {"cpu.max": "x 1"}, {"cpu.max": "1 x"}, {"cpu.weight": ""}, {"memory.max": "-1"}, {"pids.max": "many"}} {
		r := &recorder{}
		if err := Set(t.Context(), r, "a.slice", files); err == nil || r.lines != nil {
			t.Errorf("%v: %v %q", files, err, r.lines)
		}
	}
}

func FuzzProperties(f *testing.F) {
	f.Add("cpu.max", "1 2")
	f.Fuzz(func(t *testing.T, file, value string) { _, _ = Properties(map[string]string{file: value}) }) // must not panic
}
