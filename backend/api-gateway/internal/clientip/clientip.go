// Package clientip determines the address of the real client behind trusted reverse proxies.
package clientip

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// ParseTrusted parses a comma separated list of CIDRs and single addresses. The keyword
// "cloudflare" adds the Cloudflare edge ranges, for deployments behind the Cloudflare proxy.
func ParseTrusted(list string) ([]netip.Prefix, error) {
	var prefixes []netip.Prefix
	for _, item := range strings.Split(list, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if strings.EqualFold(item, CloudflareKeyword) {
			for _, r := range cloudflareRanges {
				prefixes = append(prefixes, netip.MustParsePrefix(r))
			}
			continue
		}
		if p, err := netip.ParsePrefix(item); err == nil {
			prefixes = append(prefixes, p.Masked())
			continue
		}
		addr, err := netip.ParseAddr(item)
		if err != nil {
			return nil, fmt.Errorf("invalid proxy address %q", item)
		}
		addr = addr.Unmap()
		prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return prefixes, nil
}

func isTrusted(addr netip.Addr, prefixes []netip.Prefix) bool {
	for _, p := range prefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func parseHostAddr(s string) (netip.Addr, bool) {
	s = strings.TrimSpace(s)
	if host, _, err := net.SplitHostPort(s); err == nil {
		s = host
	}
	s = strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.WithZone("").Unmap(), true
}

// Resolve returns the client address. X-Forwarded-For is read only when the direct peer is a
// trusted proxy. The list is read from the right and the first address that is not a trusted
// proxy wins, so values added by the client on the left are ignored.
func Resolve(remoteAddr string, forwardedFor []string, trusted []netip.Prefix) (netip.Addr, bool) {
	peer, ok := parseHostAddr(remoteAddr)
	if !ok {
		return netip.Addr{}, false
	}
	if !isTrusted(peer, trusted) {
		return peer, true
	}
	var hops []string
	for _, v := range forwardedFor {
		hops = append(hops, strings.Split(v, ",")...)
	}
	for i := len(hops) - 1; i >= 0; i-- {
		addr, ok := parseHostAddr(hops[i])
		if !ok {
			return peer, true
		}
		if !isTrusted(addr, trusted) {
			return addr, true
		}
	}
	return peer, true
}

// Key returns the rate limit key of a client: the full address for IPv4 and the /64 prefix
// for IPv6, because one IPv6 client usually controls a whole /64 and can change addresses freely.
func Key(addr netip.Addr) string {
	addr = addr.Unmap()
	if addr.Is6() {
		if p, err := addr.Prefix(64); err == nil {
			return p.String()
		}
	}
	return addr.String()
}

// Resolver resolves client addresses with a fixed list of trusted proxies.
type Resolver struct {
	trusted []netip.Prefix
}

// NewResolver creates a Resolver; an empty list means that X-Forwarded-For is never trusted.
func NewResolver(trusted []netip.Prefix) *Resolver {
	return &Resolver{trusted: trusted}
}

// Addr returns the client address of the request.
func (r *Resolver) Addr(req *http.Request) (netip.Addr, bool) {
	return Resolve(req.RemoteAddr, req.Header.Values("X-Forwarded-For"), r.trusted)
}

// IP returns the client address as a string.
func (r *Resolver) IP(req *http.Request) string {
	if addr, ok := r.Addr(req); ok {
		return addr.String()
	}
	return req.RemoteAddr
}

// LimitKey returns the key to count the client's attempts under.
func (r *Resolver) LimitKey(req *http.Request) string {
	if addr, ok := r.Addr(req); ok {
		return Key(addr)
	}
	return req.RemoteAddr
}
