package egress

import "testing"

func TestUnsafeDestinations(t *testing.T) {
	p := Policy{TrustedHosts: map[string]bool{"10.0.0.8": true}}
	for _, u := range []string{"http://provider.test", "https://127.0.0.1", "https://[::1]", "https://169.254.169.254", "https://metadata.google.internal", "https://10.0.0.9", "https://user:password@provider.test", "https://provider.test?key=secret"} {
		if p.Validate(u) == nil {
			t.Errorf("unsafe target accepted: %s", u)
		}
	}
	if e := p.Validate("https://10.0.0.8/v1"); e != nil {
		t.Fatal("trusted private target rejected", e)
	}
}
