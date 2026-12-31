package facts

import (
	"strconv"
	"strings"
)

// Losses keeps the changes that a program cannot have caused by going on running.
//
// Why: a restored program runs at once, before anybody can look at it. It closes connections that
// timed out during the jump, opens new ones, ends workers and writes to its memory. If that
// counted as a failed swap, all pods would lose their memory for nothing.
// What a program can close by itself is no loss here, because CRIU either restores every socket
// and process of a container or fails, and a failure stops the swap before anybody compares.
// A kind of fact that is not known here counts as a loss.
func Losses(changes []Change, after Facts) []Change {
	var out []Change
	for _, c := range changes {
		if lost(c, changes, after) {
			out = append(out, c)
		}
	}
	return out
}

func lost(c Change, all []Change, after Facts) bool {
	if pair, ok := strings.CutPrefix(c.Key, "host/nat/tcp/"); ok {
		return translationLost(pair, c, after)
	}
	pod, kind, rest := split(c.Key)
	switch kind {
	case "tcp":
		return worse(c)
	case "udp":
		return serverGone(rest, c)
	case "nat":
		return podTranslationLost(pod, strings.TrimPrefix(rest, "tcp/"), c, all)
	case "container":
		_, fact, _ := strings.Cut(rest, "/")
		if fact == "processes" {
			return c.After == "0"
		}
		if strings.HasPrefix(fact, "output/") {
			return c.After == "/dev/null" // a program may send its output elsewhere itself, but hardly there
		}
		return fact == "process/1" || !strings.HasPrefix(fact, "process/")
	case "shm":
		return strings.HasPrefix(c.After, "size=0 ") || emptied(pod+"shm/", after)
	case "volume":
		// Kubernetes fills the others and the pod only reads them.
		if folder, ok := strings.CutPrefix(rest, "kubernetes.io~empty-dir/"); ok {
			name, _, _ := strings.Cut(folder, "/")
			return emptied(pod+"volume/kubernetes.io~empty-dir/"+name+"/", after)
		}
	}
	return true
}

// split cuts "pod/<namespace>/<name>/<kind>/<rest>". Other keys have no kind.
func split(key string) (pod, kind, rest string) {
	p := strings.SplitN(key, "/", 5)
	if len(p) < 5 || p[0] != "pod" {
		return "", "", ""
	}
	return strings.Join(p[:3], "/") + "/", p[3], p[4]
}

// worse: the connection is open on both sides, but not as good as it was.
func worse(c Change) bool {
	was, isOpen := strings.CutPrefix(c.Before, "ESTAB")
	is, stillOpen := strings.CutPrefix(c.After, "ESTAB")
	return isOpen && stillOpen && is != strings.TrimSuffix(was, smallMark)
}

// emptied: a file differs and the folder has none now. A program removes some of its files, but a
// mount that was not filled again has none.
func emptied(folder string, after Facts) bool {
	for key := range after {
		if strings.HasPrefix(key, folder) {
			return false
		}
	}
	return true
}

// translationLost: the entry is gone or leads elsewhere while the pod's end is still open, so
// the pod waits for a client that cannot reach it any more.
func translationLost(pair string, c Change, after Facts) bool {
	if c.Before == missing {
		return false
	}
	if c.After != missing {
		return true
	}
	for key, value := range after {
		_, kind, socket := split(key)
		socket = plain(socket)
		if kind == "tcp" && strings.HasPrefix(value, "ESTAB") && (socket == plain(c.Before) || socket == plain(pair)) {
			return true
		}
	}
	return false
}

// plain makes one form of addresses: a socket for IPv6 that also takes IPv4 shows 10.0.0.1 as [::ffff:10.0.0.1].
func plain(pair string) string {
	return strings.NewReplacer("[::ffff:", "", "[", "", "]", "").Replace(pair)
}

// firstPassingPort: from here on the kernel gives out ports for a while, to a program that asks a DNS
// server for example. A socket below it was opened by a server, which keeps it.
const firstPassingPort = 32768

func serverGone(local string, c Change) bool {
	port, err := strconv.Atoi(local[strings.LastIndex(local, ":")+1:])
	return c.After == missing && !strings.Contains(local, ">") && (err != nil || port < firstPassingPort)
}

// podTranslationLost: the entry in the pod's own network is gone or leads elsewhere. No traffic
// reaches it while this is compared, so only a program of the pod can have closed the connection,
// and then its socket is gone as well. k3s's load balancer pods have no socket for it at all.
func podTranslationLost(pod, pair string, c Change, all []Change) bool {
	if c.Before == missing {
		return false
	}
	for _, other := range all {
		socket, ok := strings.CutPrefix(other.Key, pod+"tcp/")
		if ok && !strings.HasPrefix(other.After, "ESTAB") && (plain(socket) == plain(pair) || plain(socket) == plain(c.Before)) {
			return false
		}
	}
	return true
}
