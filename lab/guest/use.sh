#!/bin/bash
# In the guest, after a swap: go on using the restored pods as people do. One line for each use, "ok" or "BAD". Exit 1 if one is bad.
# A restored container is known to k3s only through the shim that kernel-swap started. If that were wrong, it would show here: in exec, in logs,
# when a container ends and has to start again, and when a pod is deleted and must leave nothing behind.
set -u; K=${K:-k3s kubectl}; bad=0   # K=false: every line must be BAD, to see that each of them can be
want() { local got; got=$("${@:3}" 2>&1); if [[ $got == *"$2"* ]]; then echo "ok   $1"; else echo "BAD  $1: wanted '$2', got '${got:0:300}'"; bad=1; fi; }
until_ready() { for _ in $(seq 1 60); do [ "$($K get pod "$1" -o 'jsonpath={.status.containerStatuses[0].ready}' 2>/dev/null)" = true ] && echo ready && return; sleep 1; done; echo "not there after 60 s"; }
for _ in $(seq 1 90); do $K top pod -n default > /dev/null 2>&1 && break; sleep 2; done      # metrics come last after a start of k3s, about a minute after the pods
marks=$(jq -r .Outcome /var/lib/kernel-swap-log/result.json); want "a swap came before this" ok echo "$marks"
podinfo=$($K get pod -l app.kubernetes.io/name=podinfo -o 'jsonpath={.items[0].metadata.name}')
sql() { $K exec postgres-0 -- psql -U postgres -Atc "$1"; }
want "exec in postgres" 42 sql 'select 6*7'
want "exec in the memory pod" fine $K exec deploy/memory -c holder -- python3 -c 'print("fine")'
want "exec in its second container" fine $K exec deploy/memory -c neighbor -- echo fine
find='import socket; socket.create_connection(("kubernetes.default.svc.cluster.local", 443), 10); print("connected")'
want "a restored pod finds a Service by its name" connected $K exec deploy/memory -c holder -- python3 -c "$find"
want "exec with input" "from outside" bash -c "echo from outside | $K exec -i $podinfo -- cat"
sql "select 'mark $$' / 1" > /dev/null 2>&1; sleep 1
want "a new line in the log" "mark $$" $K logs postgres-0 --tail=5
want "metrics" postgres-0 $K top pod -n default
restarts() { $K get pod "$podinfo" -o 'jsonpath={.status.containerStatuses[0].restartCount}'; }
n=$(restarts); $K exec "$podinfo" -- kill 1 > /dev/null 2>&1; sleep 5
want "a container that ended starts again" "ready, restarts $((n + 1))." echo "$(until_ready "$podinfo"), restarts $(restarts)."
sql 'create table if not exists use_sh(n int); insert into use_sh values(1)' > /dev/null; rows=$(sql 'select count(*) from use_sh')
uid=$($K get pod postgres-0 -o 'jsonpath={.metadata.uid}'); ns=$(ip netns list | wc -l)
$K delete pod postgres-0 --timeout=60s > /dev/null 2>&1; sleep 3; until_ready postgres-0 > /dev/null
want "a deleted pod comes back with its data" "rows ${rows:-none}" bash -c "echo rows \$($K exec postgres-0 -- psql -U postgres -Atc 'select count(*) from use_sh')"
want "a new pod finds a Service by its name" 10.43.0.1 $K exec postgres-0 -- getent hosts kubernetes.default.svc.cluster.local
want "the deleted pod left no mount" "mounts 0" bash -c "echo mounts \$(grep -c $uid /proc/self/mountinfo)"
want "the deleted pod left no network" "networks $ns" bash -c "echo networks \$(ip netns list | wc -l)"
exit $bad
