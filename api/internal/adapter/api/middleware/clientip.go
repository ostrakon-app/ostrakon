package middleware

import (
	"net/netip"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// ClientIPKey is the Fiber locals key holding the resolved client IP.
const ClientIPKey = "client_ip"

// ClientIP returns a middleware that resolves the real client IP once per
// request. The proxy header (e.g. X-Forwarded-For) is honoured only when the
// TCP peer is one of trustedProxies; the retained address is the rightmost
// entry that is not itself a trusted proxy. The leftmost entries are
// client-controlled and forgeable, so they are never picked. An empty
// proxyHeader disables header parsing: the client IP is always the TCP peer.
//
// Fiber's own c.IP() with ProxyHeader returns the leftmost entry, so every
// consumer must call GetClientIP instead of c.IP().
func ClientIP(proxyHeader string, trustedProxies []string) fiber.Handler {
	trusted := parseTrustedProxies(trustedProxies)
	proxyHeader = strings.TrimSpace(proxyHeader)

	return func(c *fiber.Ctx) error {
		c.Locals(ClientIPKey, resolveClientIP(c, proxyHeader, trusted))
		return c.Next()
	}
}

// GetClientIP returns the client IP resolved by the ClientIP middleware. When
// the middleware did not run it falls back to the TCP peer address, never to a
// header value.
func GetClientIP(c *fiber.Ctx) string {
	if ip, ok := c.Locals(ClientIPKey).(string); ok && ip != "" {
		return ip
	}
	return c.Context().RemoteIP().String()
}

func resolveClientIP(c *fiber.Ctx, header string, trusted []netip.Prefix) string {
	peer, ok := netip.AddrFromSlice(c.Context().RemoteIP())
	if !ok {
		return c.Context().RemoteIP().String()
	}
	peer = normalizeAddr(peer)
	if header == "" || !isTrusted(peer, trusted) {
		return peer.String()
	}

	var entries []string
	for _, v := range c.Request().Header.PeekAll(header) {
		entries = append(entries, strings.Split(string(v), ",")...)
	}
	for i := len(entries) - 1; i >= 0; i-- {
		addr, ok := parseForwardedAddr(entries[i])
		if !ok {
			// Malformed hop: nothing further left can be vouched for.
			return peer.String()
		}
		if isTrusted(addr, trusted) {
			continue
		}
		return addr.String()
	}
	return peer.String()
}

// parseForwardedAddr parses one X-Forwarded-For entry: a bare IPv4/IPv6, an
// "ip:port", or a bracketed "[v6]" / "[v6]:port".
func parseForwardedAddr(s string) (netip.Addr, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return netip.Addr{}, false
	}
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return normalizeAddr(ap.Addr()), true
	}
	s = strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}, false
	}
	return normalizeAddr(addr), true
}

func normalizeAddr(a netip.Addr) netip.Addr {
	return a.Unmap().WithZone("")
}

func isTrusted(a netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// parseTrustedProxies parses CIDRs and bare IPs. Invalid entries are dropped:
// trusting less is the safe failure mode.
func parseTrustedProxies(entries []string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(entries))
	for _, e := range entries {
		e = strings.TrimSpace(e)
		if p, err := netip.ParsePrefix(e); err == nil {
			out = append(out, p.Masked())
			continue
		}
		if a, err := netip.ParseAddr(e); err == nil {
			a = normalizeAddr(a)
			out = append(out, netip.PrefixFrom(a, a.BitLen()))
		}
	}
	return out
}
