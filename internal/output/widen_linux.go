package output

import "syscall"

const setPipeSize = 1031 // F_SETPIPE_SZ in the kernel's fcntl.h, which package syscall does not name

func widen(fd, size int) error {
	if _, _, e := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), setPipeSize, uintptr(size)); e != 0 {
		return e
	}
	return nil
}
