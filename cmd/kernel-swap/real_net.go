package main

// The network part of the real machine: it waits for the node's address, and wakes the senders.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/abd-ulbasit/kernel-swap/internal/nudge"
	"github.com/abd-ulbasit/kernel-swap/internal/save"
)

// WaitAddress waits until the node has the addresses it had. Clients cannot reach it before.
func (m *real) WaitAddress(ctx context.Context) error {
	saved, err := m.savedNet()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, m.patience)
	defer cancel()
	for {
		missing, err := m.missingAddresses(ctx, saved.NodeAddrs)
		if err == nil && len(missing) == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the node still has no address %v after %v (%w)", missing, m.patience, errors.Join(ctx.Err(), err))
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (m *real) missingAddresses(ctx context.Context, want []string) ([]string, error) {
	data, err := m.r.Run(ctx, nil, "ip", "-j", "addr", "show")
	if err != nil {
		return want, err
	}
	var links []struct {
		Info []struct {
			Local  string `json:"local"`
			Prefix int    `json:"prefixlen"`
		} `json:"addr_info"`
	}
	if err := json.Unmarshal(data, &links); err != nil {
		return want, err
	}
	have := map[string]bool{}
	for _, l := range links {
		for _, a := range l.Info {
			have[fmt.Sprintf("%s/%d", a.Local, a.Prefix)] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(want), func(a string) bool { return have[a] }), nil
}

// addresses takes the length of the network off each.
func addresses(prefixes []string) ([]netip.Addr, error) {
	var out []netip.Addr
	for _, a := range prefixes {
		p, err := netip.ParsePrefix(a)
		if err != nil {
			return nil, err
		}
		out = append(out, p.Addr())
	}
	return out, nil
}

// sendNudge is a variable so that a test can see who is nudged.
var sendNudge = nudge.Send

// Nudge tells the clients that came in through the node's own addresses, and the pods that wait, to try again now.
func (m *real) Nudge(ctx context.Context) (int, error) {
	saved, err := m.savedNet()
	if err != nil {
		return 0, err
	}
	own, err := addresses(saved.NodeAddrs)
	if err != nil {
		return 0, fmt.Errorf("address of the node: %w", err)
	}
	var pods []nudge.Pod
	for _, p := range saved.Pods {
		of, err := addresses(p.Eth.Addrs)
		if err != nil {
			return 0, fmt.Errorf("address of the pod in %s: %w", p.NetNS, err)
		}
		pods = append(pods, nudge.Pod{NetNS: p.NetNS, Addrs: of})
	}
	images, err := filepath.Glob(filepath.Join(m.dir, "images", "*"))
	if err != nil {
		return 0, err
	}
	return sendNudge(ctx, m.r, own, pods, images)
}

// savedNet reads the network as it was saved, which is part of the sealed plan.
func (m *real) savedNet() (save.Net, error) {
	var saved save.Net
	data, err := os.ReadFile(filepath.Join(m.dir, save.NetFile))
	if err != nil {
		return saved, err
	}
	return saved, json.Unmarshal(data, &saved)
}
