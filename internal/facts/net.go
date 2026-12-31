package facts

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// network takes what is inside the pod's network: one command each for sockets, addresses and routes.
func (t taker) network(out Facts, prefix, netns string) error {
	enter := "--net=" + netns
	if err := t.command(out, prefix, parseSS, "nsenter", enter, "ss", "-H", "-O", "-t", "-a", "-n", "-i"); err != nil {
		return err
	}
	if err := t.command(out, prefix+"net/", parseAddr, "nsenter", enter, "ip", "-j", "addr"); err != nil {
		return err
	}
	return t.command(out, prefix+"net/", parseRoute, "nsenter", enter, "ip", "-j", "route")
}

// smallWindow: an open connection that offers less than this crawls.
const smallWindow = 2048

// parseSS reads "ss -H -O -t -a -n -i": state, two queues, local, peer, then details.
// Only LISTEN and ESTAB count. The other states pass by themselves.
func parseSS(data []byte) (map[string]string, error) {
	out := map[string]string{}
	listening := map[string]int{}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if len(f) < 5 {
			return nil, fmt.Errorf("not a socket line: %q", line)
		}
		switch f[0] {
		case "LISTEN":
			listening[f[3]]++
		case "ESTAB":
			value, err := established(f[5:])
			if err != nil {
				return nil, fmt.Errorf("%w in %q", err, line)
			}
			out["tcp/"+f[3]+">"+f[4]] = value
		}
	}
	for local, n := range listening {
		out["listen/"+local] = "LISTEN"
		if n > 1 {
			out["listen/"+local] += " x" + strconv.Itoa(n)
		}
	}
	return out, nil
}

func established(details []string) (string, error) {
	value, small := "ESTAB", ""
	for _, d := range details {
		if strings.HasPrefix(d, "wscale:") {
			value += " " + d
		}
		if rest, ok := strings.CutPrefix(d, "rcv_wnd:"); ok {
			n, err := strconv.ParseUint(rest, 10, 64)
			if err != nil {
				return "", fmt.Errorf("bad %s", d)
			}
			if n < smallWindow {
				small = " window small"
			}
		}
	}
	return value + small, nil
}

// parseAddr puts every interface of "ip -j addr" on one line, by name. Index numbers are left out.
func parseAddr(data []byte) (map[string]string, error) {
	var links []struct {
		Name string `json:"ifname"`
		MAC  string `json:"address"`
		MTU  int    `json:"mtu"`
		Info []struct {
			Local  string `json:"local"`
			Prefix int    `json:"prefixlen"`
		} `json:"addr_info"`
	}
	if err := json.Unmarshal(data, &links); err != nil {
		return nil, err
	}
	var all []string
	for _, l := range links {
		var addrs []string
		for _, a := range l.Info {
			addrs = append(addrs, a.Local+"/"+strconv.Itoa(a.Prefix))
		}
		slices.Sort(addrs)
		all = append(all, fmt.Sprintf("%s mac=%s mtu=%d addr=%s", l.Name, l.MAC, l.MTU, strings.Join(addrs, ",")))
	}
	slices.Sort(all)
	return map[string]string{"addr": strings.Join(all, "; ")}, nil
}

// parseRoute gives one line per route of "ip -j route", in the kernel's order, without its flags.
func parseRoute(data []byte) (map[string]string, error) {
	var routes []map[string]any
	if err := json.Unmarshal(data, &routes); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for i, r := range routes {
		delete(r, "flags") // "linkdown" and such come and go
		var words []string
		for name, value := range r {
			words = append(words, fmt.Sprintf("%s=%v", name, value))
		}
		slices.Sort(words)
		out["route/"+strconv.Itoa(i)] = strings.Join(words, " ")
	}
	return out, nil
}
