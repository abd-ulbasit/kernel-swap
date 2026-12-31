//go:build !linux

package output

import "errors"

func widen(int, int) error { return errors.New("only on Linux") }
