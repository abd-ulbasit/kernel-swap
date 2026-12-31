package plan

import "os"

// ops are the steps that change the disk. They are a variable so that tests can record their
// order, and stop after any one of them as a power cut would.
type ops struct {
	write  func(path string, data []byte, excl bool) error
	sync   func(path string) error // a file or a folder
	rename func(from, to string) error
	remove func(path string) error // a file or a whole folder, never following a link
}

var disk = ops{write: writeFile, sync: syncPath, rename: os.Rename, remove: os.RemoveAll}

// writeFile writes a private file. With excl it fails if the file is there already.
func writeFile(path string, data []byte, excl bool) error {
	flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if excl {
		flags |= os.O_EXCL
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// fsync is a variable so that a test can see that syncPath really calls it.
var fsync = (*os.File).Sync

// syncPath returns when the file or folder is on the disk. A folder's sync keeps its names.
func syncPath(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	if err := fsync(f); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
