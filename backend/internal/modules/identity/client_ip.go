package identity

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// clientIPHeader carries the browser's address from the Aluraya web proxy.
// The proxy builds outgoing headers from an allowlist, so a browser cannot set
// it; the API still trusts it only from a configured proxy address.
const clientIPHeader = "X-Aluraya-Client-IP"

// parseTrustedProxies reads TRUSTED_PROXY_CIDRS: comma-separated CIDRs or
// single addresses of the web proxy. Empty means no proxy is trusted.
func parseTrustedProxies(value string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		var p netip.Prefix
		if strings.Contains(item, "/") {
			parsed, err := netip.ParsePrefix(item)
			if err != nil {
				return nil, errors.New("TRUSTED_PROXY_CIDRS must contain CIDRs or IP addresses")
			}
			p = parsed.Masked()
		} else {
			addr, err := netip.ParseAddr(item)
			if err != nil {
				return nil, errors.New("TRUSTED_PROXY_CIDRS must contain CIDRs or IP addresses")
			}
			p = netip.PrefixFrom(addr.Unmap(), addr.Unmap().BitLen())
		}
		if p.Bits() == 0 {
			return nil, errors.New("TRUSTED_PROXY_CIDRS must not trust every address")
		}
		out = append(out, p)
	}
	return out, nil
}

// clientIP returns the address used for login limits: the connection peer, or
// the forwarded browser address when the peer is a trusted proxy.
func clientIP(r *http.Request, trusted []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	peer = peer.Unmap()
	for _, p := range trusted {
		if p.Contains(peer) {
			if forwarded, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get(clientIPHeader))); err == nil {
				return forwarded.Unmap().String()
			}
			break
		}
	}
	return peer.String()
}
