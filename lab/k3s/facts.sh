#!/bin/bash
# Runs in the machine: what Kubernetes says about every pod that should be running, as JSON. Finished one-time pods are left out.
set -o pipefail
k3s kubectl get pods -A -o json | jq -c --arg k "$(uname -r)" --arg b "$(cat /proc/sys/kernel/random/boot_id)" --arg c "$(cat /sys/devices/system/cpu/online)" \
 '{kernel: $k, boot: $b, cpus: $c, pods: [.items[] | select(.status.phase != "Succeeded") | {ns: .metadata.namespace, name: .metadata.name, uid: .metadata.uid, phase: .status.phase, ip: .status.podIP,
   ready: ([.status.conditions[]? | select(.type == "Ready") | .status == "True"] | any), containers: [.status.containerStatuses[]? | [.containerID, .restartCount]]}]}'
