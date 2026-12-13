package clientip

import "testing"

func TestResolve(t *testing.T) {
	trusted, err := ParseTrusted("10.0.0.0/8, ::1")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		remote string
		xff    []string
		want   string
	}{
		{"untrusted peer ignores header", "203.0.113.5:1234", []string{"1.2.3.4"}, "203.0.113.5"},
		{"no header", "10.0.0.1:80", nil, "10.0.0.1"},
		{"trusted peer uses forwarded client", "10.0.0.1:80", []string{"198.51.100.7"}, "198.51.100.7"},
		{"spoofed left value is ignored", "10.0.0.1:80", []string{"1.2.3.4, 198.51.100.7"}, "198.51.100.7"},
		{"trusted hops are skipped", "10.0.0.1:80", []string{"198.51.100.7, 10.0.0.2"}, "198.51.100.7"},
		{"malformed value falls back to peer", "10.0.0.1:80", []string{"garbage"}, "10.0.0.1"},
		{"ipv6 client", "[::1]:80", []string{"2001:db8::5"}, "2001:db8::5"},
		{"several header lines", "10.0.0.1:80", []string{"1.2.3.4", "198.51.100.7"}, "198.51.100.7"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := Resolve(tc.remote, tc.xff, trusted)
			if !ok || got.String() != tc.want {
				t.Fatalf("got %v (ok=%v), want %s", got, ok, tc.want)
			}
		})
	}
}

func TestKey(t *testing.T) {
	key := func(s string) string {
		addr, ok := parseHostAddr(s)
		if !ok {
			t.Fatalf("bad address %q", s)
		}
		return Key(addr)
	}
	if a, b := key("2001:db8:1:2::1"), key("2001:db8:1:2:ffff::9"); a != b {
		t.Errorf("addresses of one /64 must share a key: %s != %s", a, b)
	}
	if a, b := key("2001:db8:1:2::1"), key("2001:db8:1:3::1"); a == b {
		t.Errorf("different /64 networks must not share a key: %s", a)
	}
	if got := key("::ffff:203.0.113.5"); got != "203.0.113.5" {
		t.Errorf("mapped IPv4 key = %s", got)
	}
}
