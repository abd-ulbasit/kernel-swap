// Package nudge, part two: the numbers in CRIU's images.
package nudge

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
	for id, name := range map[uint64]string{2: "inq_seq", 3: "outq_len", 4: "outq_seq"} {
		if _, ok := f[id]; !ok {
			return 0, 0, fmt.Errorf("no %s field", name)
		}
	}
	return uint32(f[2]), uint32(f[4]) - uint32(f[3]), nil
}

// fields reads the numbers of an image with one entry: two magic numbers, the length of the entry, then plain protobuf.
func fields(b []byte) (map[uint64]uint64, error) {
	if len(b) < 12 {
		return nil, errors.New("file too short")
	}
	n := binary.LittleEndian.Uint32(b[8:])
	b = b[12:]
	if uint64(n) > uint64(len(b)) {
		return nil, errors.New("entry is cut off")
	}
	out := map[uint64]uint64{}
	for b = b[:n]; len(b) > 0; {
		key, k := binary.Uvarint(b)
		if k <= 0 {
			return nil, errors.New("bad field key")
		}
		b = b[k:]
		v, size, err := value(key&7, b)
		if err != nil {
			return nil, err
		}
		if size > uint64(len(b)) {
			return nil, errors.New("field is cut off")
		}
		if key&7 != 2 {
			out[key>>3] = v
		}
		b = b[size:]
	}
	return out, nil
}

// value reads one field at the start of b. size is how long it says it is, which may be more than there is.
func value(kind uint64, b []byte) (v, size uint64, err error) {
	switch kind {
	case 0:
		v, k := binary.Uvarint(b)
		if k <= 0 {
			return 0, 0, errors.New("bad number")
		}
		return v, uint64(k), nil
	case 1:
		return 0, 8, nil
	case 2:
		l, k := binary.Uvarint(b)
		if k <= 0 || l > uint64(len(b)) {
			return 0, 0, errors.New("bad length")
		}
		return 0, uint64(k) + l, nil
	case 5:
		if len(b) >= 4 {
			v = uint64(binary.LittleEndian.Uint32(b))
		}
		return v, 4, nil
	}
	return 0, 0, fmt.Errorf("unknown field type %d", kind)
}
