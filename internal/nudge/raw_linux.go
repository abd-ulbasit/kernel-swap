package nudge

import (
	"net/netip"
	"syscall"
)

// rawSender sends ICMP messages. The kernel adds the outer IP header with our own address.
func rawSender() (send func(netip.Addr, []byte) error, done func(), err error) {
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, syscall.IPPROTO_ICMP)
	if err != nil {
		return nil, nil, err
	}
	// A client that is gone can fill the queue until the kernel gives up asking for its address. Do not wait for that.
	if err := syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_SNDTIMEO, &syscall.Timeval{Usec: 100_000}); err != nil {
		syscall.Close(fd)
		return nil, nil, err
	}
	return func(to netip.Addr, b []byte) error {
		return syscall.Sendto(fd, b, 0, &syscall.SockaddrInet4{Addr: to.As4()})
	}, func() { syscall.Close(fd) }, nil
}
