package validate

import "testing"

func TestName(t *testing.T) {
	good := []string{"ab", "Germany 1", "سرور آلمان", "A long tunnel name well under fifty chars"}
	for _, s := range good {
		if err := Name(s); err != nil {
			t.Errorf("Name(%q) unexpected error: %v", s, err)
		}
	}
	bad := []string{"", "a", "  a  ", "bad\x00name", "bad\nname", "1234567890123456789012345678901234567890123456789"}
	for _, s := range bad {
		if err := Name(s); err == nil {
			t.Errorf("Name(%q) expected error", s)
		}
	}
}

func TestHost(t *testing.T) {
	good := []string{"1.1.1.1", "203.0.113.10", "example.com", "sub.example.co.uk", "xn--bcher-kva.example", "2606:4700:4700::1111"}
	for _, s := range good {
		if err := Host(s); err != nil {
			t.Errorf("Host(%q) unexpected error: %v", s, err)
		}
	}
	bad := []string{"", "bad host", "http://example.com", "-bad.com", "a..b", "host/path", "a_b.com"}
	for _, s := range bad {
		if err := Host(s); err == nil {
			t.Errorf("Host(%q) expected error", s)
		}
	}
}

func TestIPv4(t *testing.T) {
	for _, s := range []string{"1.2.3.4", "0.0.0.0", "255.255.255.255"} {
		if err := IPv4(s); err != nil {
			t.Errorf("IPv4(%q) unexpected error: %v", s, err)
		}
	}
	for _, s := range []string{"", "1.2.3", "1.2.3.4.5", "256.1.1.1", "::1", "example.com", "1.2.3.4/24"} {
		if err := IPv4(s); err == nil {
			t.Errorf("IPv4(%q) expected error", s)
		}
	}
}

func TestPort(t *testing.T) {
	for _, n := range []int{1, 80, 8080, 65535} {
		if err := Port(n); err != nil {
			t.Errorf("Port(%d) unexpected error: %v", n, err)
		}
	}
	for _, n := range []int{0, -1, 65536, 100000} {
		if err := Port(n); err == nil {
			t.Errorf("Port(%d) expected error", n)
		}
	}
}

func TestIface(t *testing.T) {
	for _, s := range []string{"svp0a1b2c3", "svpabc123", "a1", "tun_12345678901"} {
		if err := Iface(s); err != nil {
			t.Errorf("Iface(%q) unexpected error: %v", s, err)
		}
	}
	for _, s := range []string{"", "A1", "1abc", "a", "-bad", "this_name_is_too_long", "a-b", "a.b"} {
		if err := Iface(s); err == nil {
			t.Errorf("Iface(%q) expected error", s)
		}
	}
	// Kernel fallback devices are reserved and can never be created as tunnels.
	for _, s := range []string{"gre0", "gretap0", "erspan0", "tunl0", "sit0", "ip6tnl0", "ip6gre0", "lo"} {
		if err := Iface(s); err == nil {
			t.Errorf("Iface(%q) accepted reserved kernel name", s)
		}
		if !ReservedIface(s) {
			t.Errorf("ReservedIface(%q) = false", s)
		}
	}
	if ReservedIface("svpabc123") {
		t.Error("ReservedIface rejected a normal tunnel name")
	}
}

func TestPanelPath(t *testing.T) {
	for _, s := range []string{"panel", "my-panel_1", "abcd"} {
		if err := PanelPath(s); err != nil {
			t.Errorf("PanelPath(%q) unexpected error: %v", s, err)
		}
	}
	for _, s := range []string{"", "abc", "has space", "a/b", "a.b", "کد"} {
		if err := PanelPath(s); err == nil {
			t.Errorf("PanelPath(%q) expected error", s)
		}
	}
}

func TestURL(t *testing.T) {
	if err := URL("https://example.com/panel/"); err != nil {
		t.Errorf("https URL rejected: %v", err)
	}
	if err := URL("http://203.0.113.10:8080/"); err != nil {
		t.Errorf("http URL rejected: %v", err)
	}
	for _, s := range []string{"", "ftp://example.com", "example.com", "javascript:alert(1)"} {
		if err := URL(s); err == nil {
			t.Errorf("URL(%q) expected error", s)
		}
	}
}

func TestSecretAndHex(t *testing.T) {
	if err := Secret("12345678", 8); err != nil {
		t.Errorf("valid secret rejected: %v", err)
	}
	if err := Secret("short", 8); err == nil {
		t.Error("short secret accepted")
	}
	if err := Hex("deadBEEF01"); err != nil {
		t.Errorf("valid hex rejected: %v", err)
	}
	for _, s := range []string{"", "abc", "zz", "ab cd"} {
		if err := Hex(s); err == nil {
			t.Errorf("Hex(%q) expected error", s)
		}
	}
}

func TestEngine(t *testing.T) {
	for _, e := range []string{"gre-frp", "gre-link", "backhaul", "xray"} {
		if err := Engine(e); err != nil {
			t.Errorf("Engine(%q) rejected: %v", e, err)
		}
	}
	for _, e := range []string{"", "GRE-FRP", "wireguard", "openvpn"} {
		if err := Engine(e); err == nil {
			t.Errorf("Engine(%q) expected error", e)
		}
	}
}
