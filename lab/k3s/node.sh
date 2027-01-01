#!/bin/bash
# Runs inside the throwaway machine: an ordinary single-node k3s with its own services and three public Helm charts,
# plus one pod that holds MIB megabytes of random memory and can check it, with a second container that talks to the first (lab/guest/holder.py and neighbor.py, put beside this file).
# Everything is pinned. Go programs get GODEBUG=multipathtcp=0, because CRIU cannot save a multipath TCP listener (CRIU issue 2655).
set -eux
V=v1.37.4+k3s1; B=https://github.com/k3s-io/k3s/releases/download/${V/+/%2B}
case $(uname -m) in
x86_64) F=k3s I=k3s-airgap-images-amd64.tar.zst S=ad6b0a993104a25431e33689048daa021c446e0dbe084da22ab3efe4cea65107 T=9bd1081c012605c23abab108706f6b6e6a21901018c7525ae189893dbfe7dc08;;
aarch64) F=k3s-arm64 I=k3s-airgap-images-arm64.tar.zst S=01b36617b995c4f796072a711c52eb82631cb7340e0de07884b80ff6125118f0 T=4aa44e292d7f1cc3b55d9f1973dee4112302915a43f65c336ed9ae3ca021120a;; esac
mkdir -p /var/lib/rancher/k3s/agent/images /etc/rancher/k3s /var/lib/rancher/k3s/server/manifests; cd /root
get() { [ -s "$2" ] || curl -sSfL --retry 5 -o "$2" "$1"; echo "$3  $2" | sha256sum -c -; }
get "$B/$F" /usr/local/bin/k3s "$S"; chmod +x /usr/local/bin/k3s; get "$B/$I" "/var/lib/rancher/k3s/agent/images/$I" "$T"
command -v conntrack >/dev/null || dnf -y -q install conntrack-tools jq
curl -sSfL --retry 5 -o install.sh "https://raw.githubusercontent.com/k3s-io/k3s/${V/+/%2B}/install.sh"
printf 'node-ip: %s\nwrite-kubeconfig-mode: "644"\n' "$(ip -4 route get 1.1.1.1 | grep -o 'src [0-9.]*' | cut -d' ' -f2)" > /etc/rancher/k3s/config.yaml
chart() { printf 'apiVersion: helm.cattle.io/v1\nkind: HelmChart\nmetadata: { name: %s, namespace: kube-system }\nspec:\n  repo: %s\n  chart: %s\n  version: "%s"\n  targetNamespace: default\n  valuesContent: |\n%s\n---\n' "$1" "$2" "$1" "$3" "$(sed 's/^/    /')"; }
# PATIENCE: where the pods have to stand still for minutes, podinfo and the neighbor must not give up by themselves. podinfo closes a silent connection after twice this time.
slow_podinfo= slow_neighbor=
if [ -n "${PATIENCE:-}" ]; then slow_podinfo=$'\n'"extraArgs: [ --http-server-timeout=${PATIENCE}s ]"; slow_neighbor=' env: [ { name: PATIENCE, value: "'$PATIENCE'" } ],'; fi
{ chart podinfo https://stefanprodan.github.io/podinfo 7.1.0 <<< "service: { type: NodePort, nodePort: 31198 }$slow_podinfo"
  chart valkey https://valkey.io/valkey-helm/ 1.1.1 <<< 'service: { type: NodePort, nodePort: 31379 }'
  chart postgres https://groundhog2k.github.io/helm-charts/ 1.6.10 <<< 'service: { type: NodePort, nodePort: 31432 }
settings: { superuserPassword: { value: x } }
storage: { requestedSize: 1Gi, className: local-path }'
  cat <<Y
apiVersion: v1
kind: ConfigMap
metadata: { name: memory, namespace: default }
data:
  holder.py: |
$(sed 's/^/    /' /root/holder.py)
  neighbor.py: |
$(sed 's/^/    /' /root/neighbor.py)
---
apiVersion: v1
kind: Service
metadata: { name: memory, namespace: default }
spec: { type: NodePort, selector: { app: memory }, ports: [ { port: 7300, nodePort: 31300 } ] }
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata: { name: memory, namespace: default }
spec: { ingressClassName: traefik, rules: [ { http: { paths: [ { path: /push, pathType: Prefix, backend: { service: { name: memory, port: { number: 7300 } } } } ] } } ] }
---
apiVersion: apps/v1
kind: Deployment
metadata: { name: memory, namespace: default }
spec:
  selector: { matchLabels: { app: memory } }
  template:
    metadata: { labels: { app: memory }, annotations: { code: "$(cat /root/holder.py /root/neighbor.py | sha256sum | cut -c1-12)" } }   # new code, new pod
    spec:
      volumes: [ { name: code, configMap: { name: memory } } ]
      containers:              # the one that waits for the other comes first, so the first container is not the one with the shared memory
      - { name: neighbor, image: "docker.io/library/python:3.14-alpine", command: [ python3, -u, /code/neighbor.py, "7300", more ],$slow_neighbor
          livenessProbe: { exec: { command: [ "true" ] }, periodSeconds: 1, failureThreshold: 10 },   # one health check a second: it is likely that one runs while the tool looks at the pod
          volumeMounts: [ { name: code, mountPath: /code } ] }
      - { name: holder, image: "docker.io/library/python:3.14-alpine", command: [ python3, -u, /code/holder.py, "7300", "${MIB:-500}", private, more ], ports: [ { containerPort: 7300 } ],
          readinessProbe: { tcpSocket: { port: 7300 } }, volumeMounts: [ { name: code, mountPath: /code } ] }
Y
} > /var/lib/rancher/k3s/server/manifests/apps.yaml   # password x: a test machine that lives for minutes
# A second address of the node. What comes to the first one, kube-proxy sends straight to Traefik; what comes to this one takes the long way
# through the load balancer pod of k3s, which translates addresses inside its own network. The client "push" uses it.
D=$(ip -4 route get 1.1.1.1 | grep -o 'dev [^ ]*' | cut -d' ' -f2); C=$(nmcli -g GENERAL.CONNECTION device show "$D")
ip -4 -o addr show "$D" | grep -q 192.168.127.3/ || { nmcli connection modify "$C" +ipv4.addresses 192.168.127.3/24; nmcli device reapply "$D"; }
INSTALL_K3S_SKIP_DOWNLOAD=true INSTALL_K3S_SKIP_SELINUX_RPM=true INSTALL_K3S_SKIP_START=true sh install.sh; systemctl start k3s
k() { k3s kubectl "$@"; }
until_ok() { for i in $(seq 1 150); do "$@" >/dev/null 2>&1 && return; sleep 2; done; k get pods -A; echo "gave up on: $*"; exit 1; }
for d in kube-system/coredns kube-system/local-path-provisioner kube-system/metrics-server kube-system/traefik default/podinfo; do
  until_ok k -n "${d%/*}" get deploy "${d#*/}"; k -n "${d%/*}" set env "deploy/${d#*/}" GODEBUG=multipathtcp=0; done
until_ok k get deploy valkey; until_ok k get deploy memory; until_ok k get statefulset postgres
for d in kube-system/deploy/coredns kube-system/deploy/local-path-provisioner kube-system/deploy/metrics-server kube-system/deploy/traefik default/deploy/podinfo default/deploy/memory default/deploy/valkey default/statefulset/postgres; do
  k -n "${d%%/*}" rollout status "${d#*/}" --timeout=300s; done
until_ok sh -c '[ "$(k3s kubectl get pods -A --no-headers | grep -vc Completed)" = 9 ]'   # old copies of the changed pods are gone
until_ok sh -c 'curl -sN -m 3 http://192.168.127.3/push | grep -q "^2 "'; until_ok sh -c 'for n in /run/netns/*; do nsenter --net=$n conntrack -L 2>/dev/null; done | grep -q "dst=192.168.127.3\|dport=80 "'
k get pods -A -o wide; ss -tlnp | grep -c MPTCP || true; free -m; df -h / | tail -1; echo K3S-READY
