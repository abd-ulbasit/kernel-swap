package plan

import (
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

// walk calls file for every image file below dir, and folder for every folder, dir included.
// Anything that is neither is an error: a link or a pipe has no content that can be checked.
func walk(dir string, file func(name, path string) error, folder func(path string)) error {
	return filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			folder(path)
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if !entry.Type().IsRegular() {
			return fmt.Errorf("%s is not a regular file", name)
		}
		switch name {
		case planName, tmpName, usedName, doneName:
			return nil
		}
		return file(name, path)
	})
}

// sum reads the whole file. It is read in pieces, because images are as large as pod memory. beat is
// called after each.
func sum(path string, beat func()) (File, error) {
	f, err := os.Open(path)
	if err != nil {
		return File{}, err
	}
	defer f.Close()
	h := crc32.New(castagnoli)
	n, err := io.Copy(beating{h, beat}, f)
	if err != nil {
		return File{}, err
	}
	return File{Size: n, CRC: h.Sum32()}, nil
}

type beating struct {
	io.Writer
	beat func()
}

func (b beating) Write(p []byte) (int, error) {
	defer b.beat()
	return b.Writer.Write(p)
}
