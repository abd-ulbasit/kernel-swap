//go:build !linux

package nudge

import (
	"errors"
	"net/netip"
)

func rawSender() (func(netip.Addr, []byte) error, func(), error) {
	return nil, nil, errors.New("only on Linux")
}
