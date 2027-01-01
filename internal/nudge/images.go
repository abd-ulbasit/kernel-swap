// Package nudge, part two: the numbers in CRIU's images.
package nudge

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"google.golang.org/protobuf/encoding/protowire"
)

// Numbers collects two numbers from every saved TCP connection: theirs is what the other end waits to have confirmed,
// ours what the saved end waits to have confirmed.
func Numbers(folders []string) (theirs, ours []uint32, err error) {
	for _, f := range folders {
		files, err := filepath.Glob(filepath.Join(f, "tcp-stream-*.img"))
		if err != nil {
			return nil, nil, fmt.Errorf("look for saved connections in %s: %w", f, err)
		}
		for _, p := range files {
			b, err := os.ReadFile(p)
			if err != nil {
				return nil, nil, fmt.Errorf("read saved connection: %w", err)
			}
			in, un, err := queueNumbers(b)
			if err != nil {
				return nil, nil, fmt.Errorf("read saved connection %s: %w", p, err)
			}
			theirs, ours = append(theirs, in), append(ours, un)
		}
	}
	slices.Sort(theirs)
	slices.Sort(ours)
	return slices.Compact(theirs), slices.Compact(ours), nil
}

// queueNumbers reads CRIU's tcp_stream_entry. received is inq_seq. unconfirmed is outq_seq less outq_len: CRIU's
// outq_seq is the end of the send queue, and the queue begins with the oldest byte that nobody confirmed.
func queueNumbers(b []byte) (received, unconfirmed uint32, err error) {
	f, err := fields(b)
	if err != nil {
		return 0, 0, err
	}
	for id, name := range map[protowire.Number]string{2: "inq_seq", 3: "outq_len", 4: "outq_seq"} {
		if _, ok := f[id]; !ok {
			return 0, 0, fmt.Errorf("no %s field", name)
		}
	}
	return uint32(f[2]), uint32(f[4]) - uint32(f[3]), nil
}

// fields reads the numbers of an image with one entry: two magic numbers, the length of the entry, then plain protobuf.
func fields(b []byte) (map[protowire.Number]uint64, error) {
	if len(b) < 12 {
		return nil, errors.New("file too short")
	}
	n := binary.LittleEndian.Uint32(b[8:])
	b = b[12:]
	if uint64(n) > uint64(len(b)) {
		return nil, errors.New("entry is cut off")
	}
	out := map[protowire.Number]uint64{}
	for b = b[:n]; len(b) > 0; {
		id, kind, k := protowire.ConsumeTag(b)
		if k < 0 {
			return nil, fmt.Errorf("field key: %w", protowire.ParseError(k))
		}
		b = b[k:]
		size := protowire.ConsumeFieldValue(id, kind, b)
		if size < 0 {
			return nil, fmt.Errorf("field %d: %w", id, protowire.ParseError(size))
		}
		if kind == protowire.VarintType {
			out[id], _ = protowire.ConsumeVarint(b)
		}
		b = b[size:]
	}
	return out, nil
}
