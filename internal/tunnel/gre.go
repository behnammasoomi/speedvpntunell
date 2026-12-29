package tunnel

import (
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/system"
)

const greMTU = 1400

// IfaceName converts a tunnel ID into a stable Linux interface name (<= 15 chars).
func IfaceName(tunnelID string) string {
	var b strings.Builder
	for _, r := range tunnelID {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if r >= 'A' && r <= 'Z' {
			b.WriteRune(r + 32)
		}
	}
	s := b.String()
	s = strings.TrimPrefix(s, "tun")
	if len(s) > 8 {
		s = s[:8]
	}
	if s == "" {
		s = "00000000"
	}
	return "svp" + s
}

// EnsureGRE creates (or recreates) a GRE tunnel with a point-to-point /30.
func EnsureGRE(ctx context.Context, env Env, iface, localPublicIP, remotePublicIP, localGreIP, remoteGreIP string, key int) error {
	if err := system.ValidateArg(iface); err != nil {
		return fmt.Errorf("invalid interface: %w", err)
	}
	for _, ip := range []string{localPublicIP, remotePublicIP, localGreIP, remoteGreIP} {
		if err := system.ValidateArg(ip); err != nil {
			return fmt.Errorf("invalid GRE address %q: %w", ip, err)
		}
	}
	// Best-effort cleanup to keep apply idempotent.
	_, _ = env.Runner.Run(ctx, 8*time.Second, "ip", "link", "del", iface)
	addArgs := []string{"tunnel", "add", iface, "mode", "gre", "remote", remotePublicIP, "local", localPublicIP, "ttl", "255"}
	if key > 0 {
		addArgs = append(addArgs, "key", strconv.Itoa(key))
	}
	out, err := env.Runner.Run(ctx, 10*time.Second, "ip", addArgs...)
	if err != nil {
		if strings.Contains(strings.ToLower(out+" "+err.Error()), "file exists") {
			return fmt.Errorf("create GRE interface: another GRE tunnel with the same local/remote IP and GRE key %d (0 = no key) already exists on this server; each tunnel to the same server needs its own GRE key: %w", key, err)
		}
		return fmt.Errorf("create GRE interface: %w", err)
	}
	if _, err := env.Runner.Run(ctx, 8*time.Second, "ip", "addr", "add", localGreIP+"/30", "dev", iface); err != nil {
		return fmt.Errorf("assign GRE address: %w", err)
	}
	if _, err := env.Runner.Run(ctx, 8*time.Second, "ip", "link", "set", "dev", iface, "mtu", strconv.Itoa(greMTU), "up"); err != nil {
		return fmt.Errorf("bring GRE up: %w", err)
	}
	return nil
}

func RemoveGRE(ctx context.Context, env Env, iface string) {
	if err := system.ValidateArg(iface); err != nil {
		return
	}
	_, _ = env.Runner.Run(ctx, 8*time.Second, "ip", "link", "del", iface)
}

func LinkExists(env Env, iface string) bool {
	if env.DryRun {
		return true
	}
	_, err := net.InterfaceByName(iface)
	return err == nil
}

// LinkCounters reads interface RX/TX byte counters from sysfs on Linux.
func LinkCounters(iface string) (rx, tx uint64) {
	read := func(name string) uint64 {
		b, err := os.ReadFile("/sys/class/net/" + iface + "/statistics/" + name)
		if err != nil {
			return 0
		}
		v, _ := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
		return v
	}
	return read("rx_bytes"), read("tx_bytes")
}

// GREParams returns the expected local/remote public and GRE addresses for a role.
func GREParams(env Env, in ApplyInput) (localPub, remotePub, localGre, remoteGre string) {
	if env.Role == model.RoleNode {
		return in.NodePublicIP, in.HubPublicIP, in.NodeGreIP, in.HubGreIP
	}
	return in.HubPublicIP, in.NodePublicIP, in.HubGreIP, in.NodeGreIP
}
