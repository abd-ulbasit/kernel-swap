package facts

import "testing"

const p = "pod/default/web-0/"

func TestLosses(t *testing.T) {
	const nat, reply = "host/nat/tcp/192.168.127.1:5000>192.168.127.2:31198", "10.42.0.16:9898>10.42.0.1:31001"
	const podNAT, podReply = p + "nat/tcp/192.168.127.1:5000>10.42.0.9:7300", "10.43.0.7:7300>10.42.0.9:5000"
	ends := Facts{p + "container/a/id": "77", p + "container/a/process/1": `"job"`, p + "container/a/processes": "1",
		p + "container/a/mount/data": "type=xfs", p + "container/a/output/stdout": "pipe", p + "listen/*:80": "LISTEN",
		p + "cgroup/kubepods.slice/cri-containerd-77.scope/pids.max": "9"}
	for name, c := range map[string]struct {
		before, after Facts
		loss          bool
	}{
		// Seen on a real node: pods go on by themselves as soon as they run.
		"a pod tries the API again":                {Facts{}, Facts{p + "tcp/10.42.0.4:59866>10.43.0.1:443": "SYN-SENT"}, false},
		"a health check inside the pod came round": {Facts{p + "tcp/127.0.0.1:52360>127.0.0.1:8080": "ESTAB wscale:9,9"}, Facts{p + "tcp/127.0.0.1:40540>127.0.0.1:8080": "ESTAB wscale:9,9"}, false},
		"a program closed a connection":            {Facts{p + "tcp/1.1.1.1:5>2.2.2.2:6": "ESTAB wscale:7,7"}, Facts{p + "tcp/1.1.1.1:5>2.2.2.2:6": "FIN-WAIT-1"}, false},
		"a DNS client asks from another port":      {Facts{p + "udp/*:32768": "UNCONN"}, Facts{p + "udp/*:40001": "UNCONN"}, false},
		"a DNS server lost its own socket":         {Facts{p + "udp/[::]:53": "UNCONN"}, Facts{}, true},
		"so did a server on the last such port":    {Facts{p + "udp/*:32767": "UNCONN"}, Facts{}, true},
		"it now has two of them":                   {Facts{p + "udp/*:53": "UNCONN"}, Facts{p + "udp/*:53": "UNCONN x2"}, false},
		"a DNS client got its answer":              {Facts{p + "udp/10.42.0.4:5353>10.43.0.10:53": "ESTAB"}, Facts{}, false},
		"the output goes nowhere now":              {Facts{p + "container/a/output/stdout": "pipe"}, Facts{p + "container/a/output/stdout": "/dev/null"}, true},
		"a program opened its own log":             {Facts{p + "container/a/output/stdout": "pipe"}, Facts{p + "container/a/output/stdout": "/var/log/x"}, false},
		"no process is left":                       {Facts{p + "container/a/processes": "1"}, Facts{p + "container/a/processes": "0"}, true},
		"load balancer pod lost its translation":   {Facts{podNAT: podReply}, Facts{}, true},
		"it leads elsewhere":                       {Facts{podNAT: podReply}, Facts{podNAT: "10.43.0.8:7300>10.42.0.9:5000"}, true},
		"a new one in the pod":                     {Facts{}, Facts{podNAT: podReply}, false},
		"the proxy closed the connection":          {Facts{podNAT: podReply, p + "tcp/10.43.0.7:7300>10.42.0.9:5000": "ESTAB wscale:7,7"}, Facts{}, false},
		"the caller closed the connection":         {Facts{podNAT: podReply, p + "tcp/[::ffff:192.168.127.1]:5000>[::ffff:10.42.0.9]:7300": "ESTAB wscale:7,7"}, Facts{}, false},
		"the caller is in another pod":             {Facts{podNAT: podReply, "pod/default/web-1/tcp/192.168.127.1:5000>10.42.0.9:7300": "ESTAB wscale:7,7"}, Facts{}, true},
		"the caller's window grew":                 {Facts{podNAT: podReply, p + "tcp/192.168.127.1:5000>10.42.0.9:7300": "ESTAB wscale:7,7 window small"}, Facts{p + "tcp/192.168.127.1:5000>10.42.0.9:7300": "ESTAB wscale:7,7"}, true},
		"another connection closed":                {Facts{podNAT: podReply, p + "tcp/10.43.0.7:7300>10.42.0.9:5001": "ESTAB wscale:7,7"}, Facts{}, true},
		"a setting of the machine is lost":         {Facts{"host/sysctl/vm.max_map_count": "262144"}, Facts{"host/sysctl/vm.max_map_count": "65530"}, true},
		"the window became small":                  {Facts{p + "tcp/1.1.1.1:5>2.2.2.2:6": "ESTAB wscale:7,7"}, Facts{p + "tcp/1.1.1.1:5>2.2.2.2:6": "ESTAB wscale:7,7 window small"}, true},
		"the window scale changed":                 {Facts{p + "tcp/1.1.1.1:5>2.2.2.2:6": "ESTAB wscale:7,7"}, Facts{p + "tcp/1.1.1.1:5>2.2.2.2:6": "ESTAB wscale:7,9"}, true},
		"the window grew":                          {Facts{p + "tcp/1.1.1.1:5>2.2.2.2:6": "ESTAB wscale:7,7 window small"}, Facts{p + "tcp/1.1.1.1:5>2.2.2.2:6": "ESTAB wscale:7,7"}, false},
		"a server stopped listening":               {Facts{p + "listen/*:80": "LISTEN"}, Facts{}, true},
		"a child ended":                            {Facts{p + "container/a/process/9": `"w"`, p + "container/a/processes": "2"}, Facts{p + "container/a/processes": "1"}, false},
		"the first process of a nested namespace":  {Facts{p + "container/a/process/9.1": `"w"`}, Facts{}, false},
		"another container":                        {Facts{p + "container/a/id": "1"}, Facts{p + "container/a/id": "2"}, true},
		"a mount is gone":                          {Facts{p + "container/a/mount/data/tcp/x": "type=xfs"}, Facts{}, true},
		"a mount is new":                           {Facts{}, Facts{p + "container/a/mount/data": "type=xfs"}, true},
		"a program wrote to its shared memory":     {Facts{p + "shm/x": "size=1"}, Facts{p + "shm/x": "size=2"}, false},
		"it removed one of two files there":        {Facts{p + "shm/x": "size=1", p + "shm/y": "size=1"}, Facts{p + "shm/y": "size=1"}, false},
		"a program wrote to its folder in memory":  {Facts{p + "volume/kubernetes.io~empty-dir/c/x": "size=1"}, Facts{p + "volume/kubernetes.io~empty-dir/c/x": "size=2"}, false},
		"a secret changed":                         {Facts{p + "volume/kubernetes.io~secret/s/key": "size=1"}, Facts{p + "volume/kubernetes.io~secret/s/key": "size=2"}, true},
		"a weight changed":                         {Facts{p + "cgroup/kubepods.slice/x/cpu.weight": "4"}, Facts{p + "cgroup/kubepods.slice/x/cpu.weight": "100"}, true},
		"a setting changed":                        {Facts{p + "sysctl/net.ipv4.ip_forward": "1"}, Facts{p + "sysctl/net.ipv4.ip_forward": "0"}, true},
		// restore counts these files before any program runs, see restore.fill.
		"a program removed its shared memory":        {Facts{p + "shm/x": "size=1"}, Facts{}, false},
		"it made a new file there":                   {Facts{}, Facts{p + "shm/x": "size=1"}, false},
		"a program emptied its folder in memory":     {Facts{p + "volume/kubernetes.io~empty-dir/c/x": "size=1"}, Facts{}, false},
		"the first process is gone":                  {Facts{p + "container/a/process/1": `"w"`}, Facts{}, true},
		"the first process has another title":        {Facts{p + "container/a/process/1": `"w"`}, Facts{p + "container/a/process/1": `"w: ready"`}, false},
		"a program ended by itself":                  {ends, Facts{p + "container/a/ended": "77"}, false},
		"it was never restored":                      {ends, Facts{}, true},
		"another one is gone without a word":         {Facts{p + "container/b/id": "78"}, Facts{p + "container/a/ended": "77"}, true},
		"so are its limits":                          {Facts{p + "cgroup/kubepods.slice/cri-containerd-78.scope/pids.max": "9"}, Facts{p + "container/a/ended": "77"}, true},
		"the end of one in another pod":              {ends, Facts{"pod/default/web-1/container/a/ended": "77"}, true},
		"one ended, and the pod lost its address":    {Facts{p + "net/addr": "10.0.0.1"}, Facts{p + "container/a/ended": "77"}, true},
		"a program that was starting opens a port":   {Facts{}, Facts{p + "listen/*:80": "LISTEN"}, false},
		"one of two servers on a port is left":       {Facts{p + "listen/*:80": "LISTEN x2"}, Facts{p + "listen/*:80": "LISTEN"}, false},
		"the new kernel has one more limit":          {Facts{}, Facts{p + "cgroup/kubepods.slice/x/memory.zswap.max": "max"}, false},
		"also for all pods":                          {Facts{}, Facts{"host/cgroup/kubepods.slice/memory.zswap.max": "max"}, false},
		"a limit for all pods is gone":               {Facts{"host/cgroup/kubepods.slice/cpu.weight": "4"}, Facts{}, true},
		"the new kernel has one more setting":        {Facts{}, Facts{p + "sysctl/net.ipv4.new": "1"}, false},
		"and one less":                               {Facts{p + "sysctl/net.ipv4.old": "1"}, Facts{}, false},
		"a realtime kernel has no huge pages":        {Facts{"host/sysctl//sys/kernel/mm/transparent_hugepage/enabled": "madvise"}, Facts{}, false},
		"and the way back from it":                   {Facts{}, Facts{"host/sysctl//sys/kernel/mm/transparent_hugepage/enabled": "madvise"}, false},
		"small, and the old kernel did not tell":     {Facts{p + "tcp/a:1>b:2": "ESTAB wscale:7,7 window unknown"}, Facts{p + "tcp/a:1>b:2": "ESTAB wscale:7,7 window small"}, false},
		"it was small, and the new kernel is silent": {Facts{p + "tcp/a:1>b:2": "ESTAB wscale:7,7 window small"}, Facts{p + "tcp/a:1>b:2": "ESTAB wscale:7,7 window unknown"}, false},
		"good, and the new kernel does not tell":     {Facts{p + "tcp/a:1>b:2": "ESTAB wscale:7,7"}, Facts{p + "tcp/a:1>b:2": "ESTAB wscale:7,7 window unknown"}, false},
		"the scale is lost on an old kernel":         {Facts{p + "tcp/a:1>b:2": "ESTAB wscale:7,7 window unknown"}, Facts{p + "tcp/a:1>b:2": "ESTAB window small"}, true},
		"the scale is another one":                   {Facts{p + "tcp/a:1>b:2": "ESTAB wscale:7,7 window unknown"}, Facts{p + "tcp/a:1>b:2": "ESTAB wscale:0,7 window small"}, true},
		"a mount called ended, and the port is gone": {Facts{p + "container/app/mount/srv/ended": "x", p + "listen/0.0.0.0:80": "LISTEN"}, Facts{p + "container/app/mount/srv/ended": "x"}, true},
		"the program that ended had this socket":     {Facts{p + "udp/*:53": "UNCONN"}, Facts{p + "container/app/ended": "id"}, false},
		"another pod has one that ended":             {Facts{p + "listen/0.0.0.0:80": "LISTEN"}, Facts{"pod/other/x/container/app/ended": "id"}, true},
		"a rule inside the pod is gone":              {Facts{p + "net/firewall/iptables-nft nat/PREROUTING -j X": "there"}, Facts{}, true},
		"a rule of the machine is gone":              {Facts{"host/firewall/iptables-nft nat/PREROUTING -j X": "there"}, Facts{}, true},
		"fail2ban wrote a rule":                      {Facts{}, Facts{"host/firewall/iptables-nft filter/INPUT -s 1.2.3.4/32 -j DROP": "there"}, false},
		"a policy is another":                        {Facts{"host/firewall/iptables-nft filter/INPUT": "policy=DROP"}, Facts{"host/firewall/iptables-nft filter/INPUT": "policy=ACCEPT"}, true},
		"a CPU is gone":                              {Facts{"host/cpus": "0-3"}, Facts{"host/cpus": "0"}, true},
		"translation gone, connection still open":    {Facts{nat: reply}, Facts{p + "tcp/[::ffff:10.42.0.16]:9898>[::ffff:10.42.0.1]:31001": "ESTAB wscale:7,7"}, true},
		"translation gone, connection closed":        {Facts{nat: reply}, Facts{p + "tcp/10.42.0.16:9898>10.42.0.1:31001": "LAST-ACK"}, false},
		"translation gone, no such connection":       {Facts{nat: reply}, Facts{p + "tcp/10.42.0.16:9898>10.42.0.1:3100": "ESTAB"}, false},
		"translation of a pod's own call gone":       {Facts{"host/nat/tcp/10.42.0.5:4000>1.2.3.4:443": "1.2.3.4:443>192.168.127.2:4000"}, Facts{p + "tcp/10.42.0.5:4000>1.2.3.4:443": "ESTAB wscale:7,7"}, true},
		"translated to somebody else":                {Facts{nat: reply}, Facts{nat: "10.42.0.17:9898>10.42.0.1:31001"}, true},
		"a new translation":                          {Facts{}, Facts{nat: reply}, false},
		"something this code does not know":          {Facts{"new/kind": "1"}, Facts{}, true},
		"something this code does not know, in pod":  {Facts{p + "new": "1"}, Facts{}, true},
	} {
		t.Run(name, func(t *testing.T) {
			changes := Compare(c.before, c.after)
			if len(changes) == 0 {
				t.Fatal("the test changes nothing")
			}
			if got := Losses(changes, c.after); (len(got) > 0) != c.loss {
				t.Errorf("losses %v of %v", got, changes)
			}
		})
	}
}
