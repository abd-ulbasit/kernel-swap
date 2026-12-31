package shim

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"google.golang.org/protobuf/encoding/protowire"
)

// bootstrap is the content of bootstrap.json.
type bootstrap struct {
	Version  int    `json:"version"`
	Address  string `json:"address"`
	Protocol string `json:"protocol"`
}

var (
	plainAddress = regexp.MustCompile(`^unix:///[!-~]+$`)
	// containerd names its shim sockets with 64 hex characters.
	hashedAddress = regexp.MustCompile(`unix:///run/containerd/s/[0-9a-f]{64}`)
)

// parseAddress reads what "shim start" printed. Old shims print the address alone, others JSON,
// and k3s's prints a protobuf message with the address inside.
func parseAddress(out []byte) (string, error) {
	text := bytes.TrimSpace(out)
	if bytes.HasPrefix(text, []byte("{")) {
		var b bootstrap
		if err := json.Unmarshal(text, &b); err != nil {
			return "", fmt.Errorf("answer of the shim: %w", err)
		}
		if b.Version != 3 || b.Protocol != "ttrpc" || !plainAddress.MatchString(b.Address) {
			return "", fmt.Errorf("answer of the shim: only version 3 over ttrpc is supported, got %q", text)
		}
		return b.Address, nil
	}
	if plainAddress.Match(text) {
		return string(text), nil
	}
	if address := inProtobuf(out); address != "" {
		return address, nil
	}
	if address := hashedAddress.Find(out); address != nil {
		return string(address), nil
	}
	return "", fmt.Errorf("no shim address in the answer %q", out)
}

// inProtobuf finds a text field of the message that is an address. "" if this is no message.
func inProtobuf(data []byte) string {
	found := ""
	for len(data) > 0 {
		_, kind, n := protowire.ConsumeTag(data)
		if n < 0 {
			return ""
		}
		data = data[n:]
		n = protowire.ConsumeFieldValue(1, kind, data)
		if n < 0 {
			return ""
		}
		if kind == protowire.BytesType {
			value, _ := protowire.ConsumeBytes(data)
			if strings.HasPrefix(string(value), "unix://") && plainAddress.Match(value) {
				found = string(value)
			}
		}
		data = data[n:]
	}
	return found
}
