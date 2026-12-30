package system

import (
	"bufio"
	"strconv"
	"strings"
)

// virtualIfacePrefixes lists interfaces that either loop traffic back or carry
// tunnel/container traffic on top of a physical NIC. Counting them together
// with the physical NIC double-counts forwarded tunnel bytes, so server traffic
// totals only include physical (and non-tunnel) interfaces while GRE counters
// are reported separately by each tunnel.
var virtualIfacePrefixes = []string{
	"lo",
	"svp",       // SpeedVPN GRE interfaces (svp + tunnel id)
	"gre",       // GRE / gretap / gre0
	"ip6gre",    // IPv6 GRE
	"ip6tnl",    // IPv6 tunnel
	"sit",       // 6to4 tunnel
	"tun",       // TUN/TAP devices
	"tap",       // TUN/TAP devices
	"wg",        // WireGuard
	"tailscale", // Tailscale
	"docker",    // Docker bridge
	"veth",      // container veth pairs
	"br-",       // user bridges
	"virbr",     // libvirt bridges
	"cni",       // Kubernetes CNI
	"flannel",   // Kubernetes CNI
	"kube",      // Kubernetes
	"dummy",     // dummy interfaces
	"zt",        // ZeroTier
}

func skipNetIface(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return true
	}
	for _, prefix := range virtualIfacePrefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

// parseNetDev sums RX/TX bytes for non-tunnel, non-loopback interfaces from
// the contents of Linux's /proc/net/dev.
func parseNetDev(contents string) (rx, tx uint64, ok bool) {
	sc := bufio.NewScanner(strings.NewReader(contents))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.Contains(line, ":") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		name := strings.TrimSpace(parts[0])
		if skipNetIface(name) {
			continue
		}
		fields := strings.Fields(parts[1])
		if len(fields) < 16 {
			continue
		}
		rxBytes, _ := strconv.ParseUint(fields[0], 10, 64)
		txBytes, _ := strconv.ParseUint(fields[8], 10, 64)
		rx += rxBytes
		tx += txBytes
		ok = true
	}
	return rx, tx, ok
}
