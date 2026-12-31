// Package plan is the plan file and its life: sealed, then used, then done.
// The plan says what was saved, under which one-time ID, and what each image file must hold.
// Seal writes it last, so a plan exists only when everything it names is on the disk.
// If it were wrong, half an image could be restored, or one image could be restored twice and
// take a database back in time.
//
// A crash after the rename of plan.json but before the sync of the folder is harmless. Open then
// accepts a complete, synced plan, and without the one-time ID on the kernel command line it is
// still never used. Seal did not return, so no kernel was started with that ID.
package plan

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/facts"
	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// The files the plan itself uses, at the top of the folder.
const (
	planName   = "plan.json"
	tmpName    = "plan.json.tmp"
	usedName   = "used"
	doneName   = "done"
	markerName = ".kernel-swap" // says the folder is ours, so Destroy may delete it
)

const version = 1

// Plan is the content of plan.json. Files is keyed by the path below the folder, with "/".
type Plan struct {
	Version      int
	ID, From, To string
	Created      time.Time
	Node         node.Node
	Facts        facts.Facts
	Files        map[string]File
}

// File is what one image file must be. CRC-32C finds damage, and is fast enough to run during
// the pause. It is not a defence against an attacker with root.
type File struct {
	Size int64
	CRC  uint32
}

// Why Open gave no plan.
var (
	ErrNone        = errors.New("there is no plan")
	ErrNoID        = errors.New("the kernel command line has no ID")
	ErrWrongID     = errors.New("the plan has another ID than the kernel command line")
	ErrWrongKernel = errors.New("the plan is for another kernel")
	ErrUsed        = errors.New("the plan was already used")
	ErrDamaged     = errors.New("the plan or its images are damaged")
)

// NewID is 32 random hex characters. rand.Read cannot fail: it stops the program instead.
func NewID() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func validID(id string) bool {
	return len(id) == 32 && strings.Trim(id, "0123456789abcdef") == ""
}

// validName accepts a file name that stays inside the folder and is not one of the plan's own.
// fs.ValidPath refuses empty and absolute names, "..", and bytes that JSON would change.
func validName(name string) bool {
	switch name {
	case ".", planName, tmpName, usedName, doneName:
		return false
	}
	return fs.ValidPath(name)
}

// plan.json is the plan as JSON, then one line with the CRC-32C of everything before that line.
// The line is compared as text, so a changed byte anywhere in the file is found.
const checksumLine = "\ncrc32c:%08x"

var checksumLen = len(fmt.Sprintf(checksumLine, 0))

func withChecksum(body []byte) []byte {
	return fmt.Appendf(body, checksumLine, crc32.Checksum(body, castagnoli))
}

// parse reads plan.json. The checksum comes first. Then the version, so a newer plan says so.
func parse(file []byte) (*Plan, error) {
	data := file[:max(len(file)-checksumLen, 0)]
	// Clip, so that appending cannot write into the caller's bytes.
	if !bytes.Equal(withChecksum(slices.Clip(data)), file) {
		return nil, errors.New("the checksum does not match")
	}
	var head struct{ Version int }
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, err
	}
	if head.Version != version {
		return nil, fmt.Errorf("unknown version %d", head.Version)
	}
	var p Plan
	// A field we do not know would be dropped without a word.
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&p); err != nil {
		return nil, err
	}
	if !validID(p.ID) {
		return nil, fmt.Errorf("ID %q is not 32 hex characters", p.ID)
	}
	for name := range p.Files {
		if !validName(name) {
			return nil, fmt.Errorf("file name %q is not allowed", name)
		}
	}
	return &p, nil
}
