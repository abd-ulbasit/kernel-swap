package node

import (
	"encoding/json"
	"errors"
	"fmt"
)

// spec is what Read needs from a bundle's config.json.
type spec struct {
	kind, sandboxID, namespace, pod, uid, name, netns string
}

// parseSpec reads the annotations containerd puts in config.json, and the network namespace.
func parseSpec(data []byte) (spec, error) {
	var file struct {
		Annotations map[string]string
		Linux       struct {
			Namespaces []struct{ Type, Path string }
		}
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return spec{}, err
	}
	note := func(name string) string { return file.Annotations["io.kubernetes.cri."+name] }
	s := spec{
		kind: note("container-type"), sandboxID: note("sandbox-id"),
		namespace: note("sandbox-namespace"), pod: note("sandbox-name"),
		uid: note("sandbox-uid"), name: note("container-name"),
	}
	for _, ns := range file.Linux.Namespaces {
		if ns.Type == "network" {
			s.netns = ns.Path
		}
	}
	return s, s.check()
}

func (s spec) check() error {
	if s.kind != "sandbox" && s.kind != "container" {
		return fmt.Errorf("container-type is %q, not sandbox or container", s.kind)
	}
	if s.sandboxID == "" || s.namespace == "" || s.pod == "" {
		return errors.New("no sandbox ID, namespace or pod name in the annotations")
	}
	if s.kind == "container" && s.name == "" {
		return errors.New("no container name in the annotations")
	}
	return nil
}
