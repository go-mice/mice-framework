// Package httpserver contains transport-independent HTTP server helpers.
package server

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// TrustedProxies represents the addresses allowed to supply X-Forwarded-For.
type TrustedProxies struct {
	networks []netip.Prefix
}

func ParseTrustedProxies(values []string) (TrustedProxies, error) {
	var proxies TrustedProxies
	for _, value := range values {
		value = strings.TrimSpace(value)
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			addr, addrErr := netip.ParseAddr(value)
			if addrErr != nil {
				return TrustedProxies{}, fmt.Errorf("http server: invalid trusted proxy %q", value)
			}
			addr = addr.Unmap()
			prefix = netip.PrefixFrom(addr, addr.BitLen())
		}
		proxies.networks = append(proxies.networks, prefix.Masked())
	}
	return proxies, nil
}

func (p TrustedProxies) trusted(addr netip.Addr) bool {
	for _, network := range p.networks {
		if network.Contains(addr.Unmap()) {
			return true
		}
	}
	return false
}

// ClientIP accepts a forwarded chain only from a trusted immediate peer.
// It walks from right to left until the first untrusted address.
func (p TrustedProxies) ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil || !p.trusted(peer) {
		return host
	}
	chain := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(chain) - 1; i >= 0; i-- {
		addr, err := netip.ParseAddr(strings.TrimSpace(chain[i]))
		if err != nil {
			return host
		}
		addr = addr.Unmap()
		if i == 0 || !p.trusted(addr) {
			return addr.String()
		}
	}
	return host
}
