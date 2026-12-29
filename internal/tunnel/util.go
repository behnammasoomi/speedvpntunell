package tunnel

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/randutil"
)

var safePathRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}$`)

func safeFileID(id string) (string, error) {
	if !safePathRe.MatchString(id) {
		return "", errors.New("invalid tunnel id for filesystem path")
	}
	return id, nil
}

func writeConfigFile(env Env, parts []string, content []byte, mode os.FileMode) (string, error) {
	all := append([]string{env.DataDir, "configs"}, parts...)
	path := filepath.Join(all...)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, content, mode); err != nil {
		return "", err
	}
	return path, nil
}

func resolveBinary(env Env, configured, fallback string) (string, error) {
	name := strings.TrimSpace(configured)
	if name == "" {
		name = fallback
	}
	if filepath.IsAbs(name) {
		if _, err := os.Stat(name); err == nil {
			return name, nil
		}
		if env.DryRun {
			return name, nil
		}
		return "", fmt.Errorf("binary not found: %s", name)
	}
	if p, err := env.Runner.LookPath(name); err == nil && p != "" {
		return p, nil
	}
	if env.DryRun {
		return name, nil
	}
	return "", fmt.Errorf("%s binary not found in PATH (install it or set its path in Settings)", name)
}

func procKey(env Env, tunnelID, component string) string {
	return env.Role + ":" + tunnelID + ":" + component
}

func dialLatency(addr string, timeout time.Duration) (float64, error) {
	if timeout <= 0 {
		timeout = 1500 * time.Millisecond
	}
	start := time.Now()
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return 0, err
	}
	elapsed := float64(time.Since(start).Microseconds()) / 1000.0
	_ = conn.Close()
	return elapsed, nil
}

func tomlString(s string) string { return strconv.Quote(s) }

func normalizeProtocol(p string) string {
	p = strings.ToLower(strings.TrimSpace(p))
	if p == "" {
		return "tcp"
	}
	if p != "tcp" && p != "udp" {
		return "tcp"
	}
	return p
}

func defaultTargetHost(host string) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return "127.0.0.1"
	}
	return host
}

// EnsureEngineDefaults fills generated secrets/keys into a tunnel so all sides
// and clients share the same values. It is safe to call repeatedly.
func EnsureEngineDefaults(t *model.Tunnel) {
	if t.Protocol == "" {
		t.Protocol = "tcp"
	}
	if t.Secret == "" {
		t.Secret = randutil.Token(24)
	}
	if t.Engine == model.EngineXray {
		if t.EngineConfig == nil {
			t.EngineConfig = map[string]any{}
		}
		if str(t.EngineConfig["uuid"]) == "" {
			t.EngineConfig["uuid"] = randutil.UUIDv4()
		}
		if str(t.EngineConfig["server_name"]) == "" {
			t.EngineConfig["server_name"] = "www.cloudflare.com"
		}
		if str(t.EngineConfig["short_id"]) == "" {
			t.EngineConfig["short_id"] = randutil.Hex(4)
		}
		if _, exists := t.EngineConfig["flow"]; !exists {
			t.EngineConfig["flow"] = "xtls-rprx-vision"
		}
		if str(t.EngineConfig["private_key"]) == "" || str(t.EngineConfig["public_key"]) == "" {
			priv, pub, err := GenerateX25519KeyPair()
			if err == nil {
				t.EngineConfig["private_key"] = priv
				t.EngineConfig["public_key"] = pub
			}
		}
		if str(t.EngineConfig["dest"]) == "" {
			t.EngineConfig["dest"] = str(t.EngineConfig["server_name"]) + ":443"
		}
	}
}

func str(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

// XrayClientLink builds a vless:// share URI for an Xray Reality tunnel.
func XrayClientLink(t model.Tunnel, hubPublicIP string) string {
	cfg := t.EngineConfig
	uuid := str(cfg["uuid"])
	if uuid == "" {
		return ""
	}
	pbk := str(cfg["public_key"])
	sid := str(cfg["short_id"])
	sni := str(cfg["server_name"])
	flow := str(cfg["flow"])
	port := t.PublicPort
	if port == 0 {
		port = t.TargetPort
	}
	host := hubPublicIP
	if host == "" {
		host = t.HubPublicIP
	}
	q := "encryption=none&security=reality&sni=" + sni + "&fp=chrome&pbk=" + pbk + "&sid=" + sid + "&type=tcp"
	if flow != "" {
		q += "&flow=" + flow
	}
	name := strings.ReplaceAll(strings.TrimSpace(t.Name), "#", "")
	if name == "" {
		name = t.ID
	}
	return "vless://" + uuid + "@" + net.JoinHostPort(host, strconv.Itoa(port)) + "?" + q + "#" + name
}

// QuickTCPProbe checks whether a TCP endpoint accepts connections.
func QuickTCPProbe(ctx context.Context, addr string, timeout time.Duration) error {
	d := net.Dialer{Timeout: timeout}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	return c.Close()
}
