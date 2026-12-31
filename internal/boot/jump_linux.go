package boot

import "syscall"

// jump asks the kernel to start the loaded one. It comes back only with an error.
func jump() error { return syscall.Reboot(syscall.LINUX_REBOOT_CMD_KEXEC) }
