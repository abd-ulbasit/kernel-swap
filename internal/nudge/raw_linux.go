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
	return func(to netip.Addr, b []byte) error {
		return syscall.Sendto(fd, b, 0, &syscall.SockaddrInet4{Addr: to.As4()})
	}, func() { syscall.Close(fd) }, nil
}
