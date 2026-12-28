package clientip

import (
	"net/netip"
	"testing"
)

func TestParseTrustedCloudflare(t *testing.T) {
	trusted, err := ParseTrusted("2a02:220f:2000:2910::/64, Cloudflare")
	if err != nil {
		t.Fatal(err)
	}
	if len(trusted) != 1+len(cloudflareRanges) {
		t.Fatalf("got %d prefixes", len(trusted))
	}
	// Client -> Cloudflare -> Envoy (pod network) -> service.
	cases := []struct {
		name string
		xff  []string
		want string
	}{
		{"ipv4 client via cloudflare", []string{"198.51.100.7, 172.70.1.2"}, "198.51.100.7"},
		{"ipv6 client via cloudflare", []string{"2001:db8::5, 2a06:98c1:3120::3"}, "2001:db8::5"},
		{"spoofed left value ignored", []string{"203.0.113.1, 198.51.100.7, 162.158.4.4"}, "198.51.100.7"},
	}
	for _, c := range cases {
		got, ok := Resolve("[2a02:220f:2000:2910::42]:40000", c.xff, trusted)
		if !ok || got != netip.MustParseAddr(c.want) {
			t.Errorf("%s: got %v, want %s", c.name, got, c.want)
		}
	}
	// A direct peer outside the trusted list is the client, whatever it sends.
	got, _ := Resolve("[2001:db8::9]:1234", []string{"198.51.100.7"}, trusted)
	if got != netip.MustParseAddr("2001:db8::9") {
		t.Errorf("untrusted peer: got %v", got)
	}
}
