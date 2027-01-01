package tunnel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/randutil"
)

const (
	// XrayXHTTPMode is the XHTTP mode used by both the tunnel share links and
	// the auto-created x-ui / 3x-ui inbound. "auto" is compatible with
	// downloadSettings (stream-one is not).
	XrayXHTTPMode = "auto"
	// xrayDefaultXHTTPPath is the default XHTTP path for new direct-download
	// tunnels; existing tunnels keep their stored path.
	xrayDefaultXHTTPPath = "/"
)

var safePathRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}$`)

// DirectDownload reports whether an Xray tunnel uses XHTTP + REALITY with a
// separate direct download leg from the foreign server's public address.
func DirectDownload(t model.Tunnel) bool {
	return t.Engine == model.EngineXray && truthy(t.EngineConfig["direct_download"])
}

// XUIManaged reports whether the tunnel's Xray inbound is served by 3x-ui
// instead of the node agent's own Xray process.
func XUIManaged(t model.Tunnel) bool {
	return t.Engine == model.EngineXray && truthy(t.EngineConfig["xui_managed"])
}

// XrayXHTTPTransport reports whether the tunnel's client link must use the
// XHTTP transport. Direct Download tunnels always use XHTTP; a tunnel bound to
// an existing XHTTP inbound in the x-ui / 3x-ui panel uses XHTTP even when the
// separate direct-download leg is turned off.
func XrayXHTTPTransport(t model.Tunnel) bool {
	if t.Engine != model.EngineXray {
		return false
	}
	return truthy(t.EngineConfig["direct_download"]) || truthy(t.EngineConfig["xhttp"])
}

// XUIInboundSelected reports whether the operator explicitly selected an
// existing x-ui / 3x-ui inbound for this tunnel (created manually in the panel
// management page). In this mode the panel never creates a new inbound; it
// binds to the selected one and adopts its REALITY keys/client settings.
func XUIInboundSelected(t model.Tunnel) bool {
	if t.Engine != model.EngineXray || !truthy(t.EngineConfig["xui_inbound_selected"]) {
		return false
	}
	id, ok := engineConfigInt64(t.EngineConfig["xui_inbound_id"])
	return ok && id > 0
}

func engineConfigInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, x > 0
	case int:
		return int64(x), x > 0
	case float64:
		return int64(x), x > 0
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n, err == nil && n > 0
	}
	return 0, false
}

func truthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "1", "true", "yes", "on":
			return true
		}
	case float64:
		return x != 0
	case int:
		return x != 0
	}
	return false
}

func xrayXHTTPPath(t model.Tunnel) string {
	p := strings.TrimSpace(str(t.EngineConfig["path"]))
	if p == "" {
		return xrayDefaultXHTTPPath
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p
}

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
		if XrayXHTTPTransport(*t) {
			p := strings.TrimSpace(str(t.EngineConfig["path"]))
			if p == "" {
				p = xrayDefaultXHTTPPath
			} else if !strings.HasPrefix(p, "/") {
				p = "/" + p
			}
			t.EngineConfig["path"] = p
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

func xrayHubEndpoint(t model.Tunnel, hubPublicIP string) (string, int) {
	host := strings.TrimSpace(hubPublicIP)
	if host == "" {
		host = strings.TrimSpace(t.HubPublicIP)
	}
	port := t.PublicPort
	if port == 0 {
		port = t.TargetPort
	}
	return host, port
}

func xrayShareLink(t model.Tunnel, host string, port int, includeDownload bool, nodePublicIP string) string {
	cfg := t.EngineConfig
	uuid := str(cfg["uuid"])
	host = strings.TrimSpace(host)
	if uuid == "" || host == "" || port < 1 || port > 65535 {
		return ""
	}
	pbk := str(cfg["public_key"])
	sid := str(cfg["short_id"])
	sni := str(cfg["server_name"])
	q := url.Values{}
	q.Set("encryption", "none")
	q.Set("security", "reality")
	q.Set("sni", sni)
	q.Set("fp", "chrome")
	q.Set("pbk", pbk)
	q.Set("sid", sid)
	if XrayXHTTPTransport(t) {
		path := xrayXHTTPPath(t)
		xhttpHost := strings.TrimSpace(str(cfg["xui_domain"]))
		if xhttpHost == "" {
			xhttpHost = sni
		}
		// The XHTTP host must match the server inbound's xhttpSettings.host.
		// Without it clients fall back to the REALITY serverName and the panel
		// inbound answers 404 on the wrong host.
		if xhttpHost != "" {
			q.Set("host", xhttpHost)
		}
		q.Set("type", "xhttp")
		q.Set("path", path)
		q.Set("mode", XrayXHTTPMode)
		extra := map[string]any{"mode": XrayXHTTPMode}
		if includeDownload && DirectDownload(t) {
			addr := strings.TrimSpace(nodePublicIP)
			if addr == "" {
				return ""
			}
			downloadPort := t.TargetPort
			if downloadPort == 0 {
				downloadPort = 10443
			}
			downloadXHTTP := map[string]any{
				"path": path,
				"mode": XrayXHTTPMode,
			}
			if xhttpHost != "" {
				downloadXHTTP["host"] = xhttpHost
			}
			extra["downloadSettings"] = map[string]any{
				"address":  addr,
				"port":     downloadPort,
				"network":  "xhttp",
				"security": "reality",
				"realitySettings": map[string]any{
					"serverName":  sni,
					"fingerprint": "chrome",
					"password":    pbk,
					"shortId":     sid,
					"spiderX":     "/",
				},
				"xhttpSettings": downloadXHTTP,
			}
		}
		if b, err := json.Marshal(extra); err == nil {
			q.Set("extra", string(b))
		}
	} else {
		q.Set("type", "tcp")
		if flow := str(cfg["flow"]); flow != "" {
			q.Set("flow", flow)
		}
	}
	name := strings.ReplaceAll(strings.TrimSpace(t.Name), "#", "")
	if name == "" {
		name = t.ID
	}
	return "vless://" + uuid + "@" + net.JoinHostPort(host, strconv.Itoa(port)) + "?" + q.Encode() + "#" + name
}

// XrayClientLink builds the through-Iran share URI for an Xray Reality tunnel.
// For Direct Download tunnels this is the spare link that sends both legs over
// the Iran tunnel (XHTTP + REALITY without downloadSettings).
func XrayClientLink(t model.Tunnel, hubPublicIP string) string {
	host, port := xrayHubEndpoint(t, hubPublicIP)
	return xrayShareLink(t, host, port, false, "")
}

// XrayDirectClientLink builds the Direct Download share URI: the upload leg
// goes through the Iran tunnel and the download leg goes straight to the
// foreign server's public address (XHTTP downloadSettings). It returns an
// empty string unless the tunnel is an Xray Direct Download tunnel and the
// foreign public IP is set.
func XrayDirectClientLink(t model.Tunnel, hubPublicIP, nodePublicIP string) string {
	if !DirectDownload(t) {
		return ""
	}
	host, port := xrayHubEndpoint(t, hubPublicIP)
	return xrayShareLink(t, host, port, true, nodePublicIP)
}

// PortIsFree reports whether a TCP listener can bind 0.0.0.0:port right now.
// Binding the wildcard address catches services listening on localhost, the
// public interface, or a GRE address as well.
func PortIsFree(port int) bool {
	if port < 1 || port > 65535 {
		return false
	}
	ln, err := net.Listen("tcp", "0.0.0.0:"+strconv.Itoa(port))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

// ChooseDirectDownloadPort returns requested when it is usable. Otherwise it
// picks the first free port from the documented Xray range (10443-10463) and
// finally lets the kernel assign a free ephemeral port. excluded contains
// ports reserved by the agent or assigned to other tunnels on the same node.
func ChooseDirectDownloadPort(requested int, excluded map[int]bool) (int, bool) {
	available := func(p int) bool {
		return p >= 1 && p <= 65535 && !excluded[p] && PortIsFree(p)
	}
	if available(requested) {
		return requested, true
	}
	for p := 10443; p <= 10463; p++ {
		if p != requested && available(p) {
			return p, true
		}
	}
	for i := 0; i < 8; i++ {
		ln, err := net.Listen("tcp", "0.0.0.0:0")
		if err != nil {
			return 0, false
		}
		addr, ok := ln.Addr().(*net.TCPAddr)
		_ = ln.Close()
		if ok && addr.Port >= 1 && addr.Port <= 65535 && !excluded[addr.Port] {
			return addr.Port, true
		}
	}
	return 0, false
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
