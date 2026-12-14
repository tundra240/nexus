// Package ipintel performs passive IP registration, routing and reputation checks.
package ipintel

import (
	"errors"
	"net/netip"
	"strings"
)

func Parse(input string) (netip.Addr, error) {
	a, err := netip.ParseAddr(strings.TrimSpace(input))
	if err != nil || a.Zone() != "" {
		return netip.Addr{}, errors.New("Enter one IPv4 or IPv6 address, without a URL, port, CIDR suffix or zone ID")
	}
	return a.Unmap(), nil
}

type Classification struct {
	Label   string `json:"label"`
	Public  bool   `json:"public"`
	Version int    `json:"ip_version"`
}
type special struct {
	prefix netip.Prefix
	label  string
	public bool
}

func block(prefix, label string, public bool) special {
	return special{netip.MustParsePrefix(prefix), label, public}
}

// IANA special-purpose registry snapshot checked 2026-12-05. Longest prefix wins.
var specials = []special{
	block("0.0.0.0/8", "This-network/reserved", false), block("100.64.0.0/10", "Shared address space (CGNAT)", false),
	block("192.0.0.0/24", "IETF protocol assignment", false), block("192.0.0.9/32", "Public protocol anycast", true), block("192.0.0.10/32", "Public protocol anycast", true),
	block("192.0.2.0/24", "Documentation", false), block("198.51.100.0/24", "Documentation", false), block("203.0.113.0/24", "Documentation", false),
	block("192.88.99.0/24", "Deprecated 6to4 relay space", false), block("198.18.0.0/15", "Benchmarking", false), block("240.0.0.0/4", "Reserved", false), block("255.255.255.255/32", "Limited broadcast", false),
	block("64:ff9b::/96", "Public NAT64 translation prefix", true), block("64:ff9b:1::/48", "Local NAT64 translation prefix", false),
	block("100::/64", "Discard-only", false), block("100:0:0:1::/64", "Dummy prefix", false), block("2001::/23", "IETF protocol assignment", false),
	block("2001::/32", "Teredo (special-purpose)", false), block("2001:1::1/128", "Public protocol anycast", true), block("2001:1::2/128", "Public protocol anycast", true), block("2001:1::3/128", "Public protocol anycast", true),
	block("2001:2::/48", "Benchmarking", false), block("2001:3::/32", "Public AMT", true), block("2001:4:112::/48", "Public AS112", true), block("2001:20::/28", "Public ORCHIDv2", true), block("2001:30::/28", "Public DET prefix", true),
	block("2001:db8::/32", "Documentation", false), block("2002::/16", "6to4 (special-purpose)", false), block("3fff::/20", "Documentation", false), block("5f00::/16", "Segment routing SIDs", false),
}

func Classify(a netip.Addr) Classification {
	a = a.Unmap()
	v := 6
	if a.Is4() {
		v = 4
	}
	c := Classification{Version: v}
	switch {
	case !a.IsValid():
		c.Label = "Invalid"
	case a.IsUnspecified():
		c.Label = "Unspecified"
	case a.IsLoopback():
		c.Label = "Loopback"
	case a.IsPrivate():
		c.Label = "Private / unique-local"
	case a.IsLinkLocalUnicast():
		c.Label = "Link-local"
	case a.IsMulticast():
		c.Label = "Multicast"
	default:
		bits := -1
		for _, s := range specials {
			if s.prefix.Contains(a) && s.prefix.Bits() > bits {
				bits = s.prefix.Bits()
				c.Label, c.Public = s.label, s.public
			}
		}
		if bits < 0 {
			if a.Is6() && !netip.MustParsePrefix("2000::/3").Contains(a) {
				c.Label = "Reserved / outside global unicast allocation"
			} else {
				c.Label, c.Public = "Public unicast", true
			}
		}
	}
	return c
}
