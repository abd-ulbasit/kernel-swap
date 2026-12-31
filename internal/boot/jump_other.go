//go:build !linux

package boot

import "errors"

func jump() error { return errors.New("there is no kexec on this system") }
