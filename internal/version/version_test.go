package version

import "testing"

func TestStringDefaultsToDev(t *testing.T) {
	if got := String(); got != "dev" {
		t.Errorf("String() = %q, want dev", got)
	}
}

func TestStringTrimsTagPrefix(t *testing.T) {
	old := Version
	t.Cleanup(func() { Version = old })
	Version = "v0.1.0"
	if got := String(); got != "0.1.0" {
		t.Errorf("String() = %q, want 0.1.0", got)
	}
}

func TestResolveFallsBackToModuleVersion(t *testing.T) {
	cases := []struct{ ldflag, module, want string }{
		{"dev", "v0.2.0", "0.2.0"},    // go install …@v0.2.0
		{"dev", "(devel)", "dev"},     // go build in a checkout
		{"dev", "", "dev"},            // no build info
		{"v0.1.0", "v0.9.0", "0.1.0"}, // ldflags win
	}
	for _, c := range cases {
		if got := resolve(c.ldflag, c.module); got != c.want {
			t.Errorf("resolve(%q, %q) = %q, want %q", c.ldflag, c.module, got, c.want)
		}
	}
}
