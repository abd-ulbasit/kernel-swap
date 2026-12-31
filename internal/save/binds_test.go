package save

import (
	"testing"

	"github.com/abd-ulbasit/kernel-swap/internal/node"
)

// A wrong source puts another folder into the pod after the jump, and nothing fails.
func TestBindSource(t *testing.T) {
	at := func(target, root string) mounted {
		return mounted{"8:1", node.Mount{Target: target, Root: root}}
	}
	for name, c := range map[string]struct {
		all  []mounted
		want string
	}{
		"of equal places the first":     {[]mounted{at("/", "/"), at("/mnt/again", "/"), at("/b", "/var/data")}, "/var/data"},
		"the closest one, not any one":  {[]mounted{at("/", "/"), at("/mnt/var", "/var"), at("/b", "/var/data")}, "/mnt/var/data"},
		"the mount on top of the stack": {[]mounted{at("/", "/"), at("/b", "/old"), at("/b", "/new")}, "/new"},
	} {
		n := node.Node{Binds: []node.Mount{{Target: "/b"}}}
		got, err := bindSource(c.all, n, "/b")
		if err != nil || got != c.want {
			t.Errorf("%s: %q %v, want %q", name, got, err, c.want)
		}
	}
}
