package validate

import (
	"errors"
	"net"
	"regexp"
	"strings"
)

var (
	ifaceRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,14}$`)
	pathRe  = regexp.MustCompile(`^[A-Za-z0-9_-]{4,64}$`)
	hostRe  = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
	hexRe   = regexp.MustCompile(`^[0-9a-fA-F]+$`)
)

func Name(s string) error {
	s = strings.TrimSpace(s)
	if len(s) < 2 || len(s) > 48 {
		return errors.New("name must be between 2 and 48 characters")
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return errors.New("name contains control characters")
		}
	}
	return nil
}

// Host accepts an IPv4/IPv6 address or a DNS hostname.
func Host(s string) error {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 253 {
		return errors.New("host is required")
	}
	if net.ParseIP(s) != nil {
		return nil
	}
	if !hostRe.MatchString(s) || strings.Contains(s, "..") || strings.HasPrefix(s, "-") {
		return errors.New("invalid host")
	}
	return nil
}

// IPv4 accepts a literal IPv4 address with optional CIDR-less form only.
func IPv4(s string) error {
	ip := net.ParseIP(strings.TrimSpace(s))
	if ip == nil || ip.To4() == nil {
		return errors.New("a valid IPv4 address is required")
	}
	return nil
}

// CIDRIPv4 accepts an IPv4 address with prefix length, e.g. 10.200.0.1/30.
func CIDRIPv4(s string) error {
	ip, _, err := net.ParseCIDR(strings.TrimSpace(s))
	if err != nil || ip.To4() == nil {
		return errors.New("a valid IPv4 CIDR is required")
	}
	return nil
}

func URL(s string) error {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
		return errors.New("URL must start with http:// or https://")
	}
	if len(s) > 512 {
		return errors.New("URL is too long")
	}
	return nil
}

func Port(n int) error {
	if n < 1 || n > 65535 {
		return errors.New("port must be between 1 and 65535")
	}
	return nil
}

// reservedIfaces lists kernel fallback devices that already exist (or are
// created by the kernel) and must never be used as tunnel interface names.
var reservedIfaces = map[string]bool{
	"lo": true, "gre0": true, "gretap0": true, "erspan0": true,
	"tunl0": true, "sit0": true, "ip6tnl0": true, "ip6gre0": true,
}

// ReservedIface reports whether name is a kernel-reserved fallback device.
func ReservedIface(s string) bool { return reservedIfaces[s] }

func Iface(s string) error {
	if !ifaceRe.MatchString(s) {
		return errors.New("interface name must match ^[a-z][a-z0-9_]{1,14}$")
	}
	if reservedIfaces[s] {
		return errors.New("interface name is reserved by the kernel")
	}
	return nil
}

func PanelPath(s string) error {
	if !pathRe.MatchString(s) {
		return errors.New("panel path must be 4-64 letters, digits, - or _")
	}
	return nil
}

func Secret(s string, min int) error {
	if len(s) < min {
		return errors.New("secret is too short")
	}
	return nil
}

func Hex(s string) error {
	if s == "" || !hexRe.MatchString(s) || len(s)%2 != 0 {
		return errors.New("invalid hex value")
	}
	return nil
}

func Engine(s string) error {
	switch s {
	case "gre-frp", "gre-link", "backhaul", "xray", "sarab":
		return nil
	default:
		return errors.New("unsupported tunnel engine")
	}
}
