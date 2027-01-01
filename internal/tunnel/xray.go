package tunnel

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/validate"
)

// XrayEngine runs a VLESS + Reality server on the foreign node's GRE address
// and a built-in TCP relay on the hub public port, so users connect only to the
// Iran server while traffic exits from the foreign server.
type XrayEngine struct{}

func (e *XrayEngine) Name() string { return model.EngineXray }

func (e *XrayEngine) Info(env Env) EngineInfo {
	ready := true
	note := ""
	if env.Role == model.RoleNode {
		if _, err := resolveBinary(env, env.Settings.XrayBinary, "xray"); err != nil {
			ready = false
			note = err.Error()
		}
	} else {
		note = "relay در پنل ایران اجرا می‌شود؛ Xray روی نود خارجی لازم است"
	}
	return EngineInfo{
		Name:        model.EngineXray,
		Label:       "Xray / VLESS Reality",
		Description: "ورودی VLESS Reality روی سرور خارج با رله TCP داخلی روی سرور ایران؛ با گزینهٔ دانلود مستقیم، ترافیک دانلود مستقیم از سرور خارج می‌آید (XHTTP + REALITY)",
		RequiresGRE: true,
		Binary:      "xray (node)",
		Protocols:   []string{"tcp"},
		Ready:       ready,
		ReadyNote:   note,
	}
}

func (e *XrayEngine) Validate(t model.Tunnel) error {
	if normalizeProtocol(t.Protocol) != "tcp" {
		return fmt.Errorf("موتور Xray فقط از TCP پشتیبانی می‌کند")
	}
	if err := validate.Port(t.PublicPort); err != nil {
		return fmt.Errorf("پورت عمومی: %w", err)
	}
	if err := validate.Port(t.TargetPort); err != nil {
		return fmt.Errorf("پورت ورودی Xray: %w", err)
	}
	if err := validateGREAddrs(t); err != nil {
		return err
	}
	return nil
}

func (e *XrayEngine) Apply(ctx context.Context, env Env, in ApplyInput) (string, error) {
	t := in.Tunnel
	if err := e.Validate(t); err != nil {
		return "", err
	}
	id, err := safeFileID(t.ID)
	if err != nil {
		return "", err
	}
	iface := tunnelIface(t)
	localPub, remotePub, localGre, remoteGre := GREParams(env, in)
	if err := EnsureGRE(ctx, env, iface, localPub, remotePub, localGre, remoteGre, t.GreKey); err != nil {
		return "", err
	}
	if env.Role == model.RoleNode {
		if XUIManaged(t) {
			// The matching inbound is served by the x-ui / 3x-ui panel on the
			// foreign server. Stop any leftover local Xray process from an
			// earlier apply so it cannot keep the old port bound (which broke
			// the hub relay target and direct download leg).
			env.Procs.Stop(procKey(env, t.ID, "xray"))
			return "Xray inbound managed by x-ui / 3x-ui on 0.0.0.0:" + strconv.Itoa(t.TargetPort), nil
		}
		bin, err := resolveBinary(env, env.Settings.XrayBinary, "xray")
		if err != nil {
			return "", err
		}
		cfg, err := buildXrayServerConfig(t, in.NodeGreIP)
		if err != nil {
			return "", err
		}
		path, err := writeConfigFile(env, []string{id, "xray.json"}, cfg, 0o600)
		if err != nil {
			return "", err
		}
		key := procKey(env, t.ID, "xray")
		logPath := env.logPath("xray-" + t.ID + ".log")
		if err := env.Procs.Start(ctx, key, logPath, bin, "run", "-config", path); err != nil {
			return "", err
		}
		if !env.DryRun {
			probeAddr := "127.0.0.1:" + strconv.Itoa(t.TargetPort)
			if !DirectDownload(t) {
				probeAddr = net.JoinHostPort(in.NodeGreIP, strconv.Itoa(t.TargetPort))
			}
			if err := waitProcListening(ctx, env, key, probeAddr, logPath, 3*time.Second); err != nil {
				env.Procs.Stop(key)
				return "", err
			}
		}
		if DirectDownload(t) {
			msg := "Xray VLESS XHTTP+Reality (Direct Download) started on 0.0.0.0:" + strconv.Itoa(t.TargetPort)
			if note := openNodeDirectPort(ctx, env, t.TargetPort); note != "" {
				msg += " (" + note + ")"
			}
			return msg, nil
		}
		return "Xray VLESS Reality started on " + net.JoinHostPort(in.NodeGreIP, strconv.Itoa(t.TargetPort)), nil
	}
	relayKey := procKey(env, t.ID, "xray-relay")
	listen := "0.0.0.0:" + strconv.Itoa(t.PublicPort)
	target := net.JoinHostPort(in.NodeGreIP, strconv.Itoa(t.TargetPort))
	if err := env.Relays.Ensure(relayKey, listen, target); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "address already in use") {
			return "", fmt.Errorf("پورت عمومی %d روی سرور ایران اشغال است (سرویس قدیمی Xray/x-ui یا تونل دیگری از آن استفاده می‌کند)؛ آن سرویس را متوقف کنید یا پورت عمومی تونل را تغییر دهید: %w", t.PublicPort, err)
		}
		return "", err
	}
	return fmt.Sprintf("relay listening on %s -> %s over GRE %s", listen, target, iface), nil
}

func (e *XrayEngine) Stop(ctx context.Context, env Env, in ApplyInput) error {
	if env.Role == model.RoleNode {
		env.Procs.Stop(procKey(env, in.Tunnel.ID, "xray"))
	} else {
		env.Relays.Stop(procKey(env, in.Tunnel.ID, "xray-relay"))
	}
	RemoveGRE(ctx, env, tunnelIface(in.Tunnel))
	return nil
}

func (e *XrayEngine) Status(ctx context.Context, env Env, in ApplyInput) (Status, error) {
	t := in.Tunnel
	st := Status{CheckedAt: env.now().UTC()}
	iface := tunnelIface(t)
	if !LinkExists(env, iface) {
		st.State = model.StatusStopped
		st.Message = "GRE interface " + iface + " is not present"
		return st, nil
	}
	st.RXBytes, st.TXBytes = LinkCounters(iface)
	if env.Role == model.RoleNode {
		if XUIManaged(t) {
			if env.DryRun {
				st.Active, st.State, st.Message = true, model.StatusRunning, "x-ui / 3x-ui managed inbound (dry-run)"
				return st, nil
			}
			lat, err := dialLatency("127.0.0.1:"+strconv.Itoa(t.TargetPort), 1500*time.Millisecond)
			if err != nil {
				st.State = model.StatusDegraded
				st.Message = "x-ui / 3x-ui managed inbound is not listening on 127.0.0.1:" + strconv.Itoa(t.TargetPort) + ": " + err.Error()
				return st, nil
			}
			st.Active, st.State, st.Message, st.LatencyMS = true, model.StatusRunning, "x-ui / 3x-ui managed inbound running on port "+strconv.Itoa(t.TargetPort), lat
			return st, nil
		}
		key := procKey(env, t.ID, "xray")
		if !env.Procs.Running(key) {
			st.State = model.StatusStopped
			st.Message = "Xray process is not running"
			if le := env.Procs.LastError(key); le != "" {
				st.State = model.StatusError
				st.Message = "Xray exited: " + le
			}
			return st, nil
		}
		st.Active, st.State, st.Message = true, model.StatusRunning, "Xray running"
		if DirectDownload(t) {
			st.Message = "Xray running (XHTTP Direct Download on 0.0.0.0:" + strconv.Itoa(t.TargetPort) + ")"
		}
		return st, nil
	}
	relayKey := procKey(env, t.ID, "xray-relay")
	if !env.Relays.Active(relayKey) {
		st.State = model.StatusStopped
		st.Message = "hub relay is not running"
		return st, nil
	}
	st.Active, st.State, st.Message = true, model.StatusRunning, "relay + GRE up"
	if env.DryRun {
		st.Message = "dry-run: relay + GRE up"
		return st, nil
	}
	localRelay := net.JoinHostPort("127.0.0.1", strconv.Itoa(t.PublicPort))
	if _, err := dialLatency(localRelay, 1200*time.Millisecond); err != nil {
		st.State = model.StatusDegraded
		st.Message = "رلهٔ محلی روی پورت عمومی " + strconv.Itoa(t.PublicPort) + " پاسخ نمی‌دهد: " + err.Error()
		return st, nil
	}
	target := net.JoinHostPort(in.NodeGreIP, strconv.Itoa(t.TargetPort))
	if lat, err := dialLatency(target, 1800*time.Millisecond); err == nil {
		st.LatencyMS = lat
	} else {
		st.State = model.StatusDegraded
		st.Message = "Xray endpoint unreachable over GRE: " + err.Error()
		return st, nil
	}
	if DirectDownload(t) {
		if in.NodePublicIP == "" {
			st.Message = "relay + GRE up; warning: foreign public IP is missing, Direct Download endpoint cannot be checked"
			return st, nil
		}
		publicAddr := net.JoinHostPort(in.NodePublicIP, strconv.Itoa(t.TargetPort))
		if _, err := dialLatency(publicAddr, 1800*time.Millisecond); err != nil {
			st.Message = "relay + GRE up; warning: Direct Download endpoint " + publicAddr + " is unreachable from outside (open TCP " + strconv.Itoa(t.TargetPort) + " in the foreign firewall): " + err.Error()
			return st, nil
		}
		st.Message = "relay + GRE up; Direct Download endpoint " + publicAddr + " reachable"
	}
	return st, nil
}

// waitProcListening verifies that a freshly started helper process stayed
// alive and is accepting TCP connections on addr. Without this check a bind
// failure (for example another panel already using the port) was reported as a
// successful start until the process was noticed to have exited later.
func waitProcListening(ctx context.Context, env Env, key, addr, logPath string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		if !env.Procs.Running(key) {
			detail := xrayLogTail(logPath)
			if detail == "" {
				detail = env.Procs.LastError(key)
			}
			if detail == "" {
				detail = "process exited"
			}
			return fmt.Errorf("Xray exited before listening on %s: %s", addr, detail)
		}
		dctx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
		conn, err := (&net.Dialer{}).DialContext(dctx, "tcp", addr)
		cancel()
		if err == nil {
			_ = conn.Close()
			return nil
		}
		lastErr = err
		if time.Now().After(deadline) {
			return fmt.Errorf("Xray did not start listening on %s within %s: %v", addr, timeout, lastErr)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// waitProcAlive gives a freshly started helper process a short moment to
// either fail fast (bad config, occupied port, missing dependency) or settle,
// then reports the last log line when it has already exited.
func waitProcAlive(env Env, key, logPath string, wait time.Duration) error {
	if wait > 0 {
		time.Sleep(wait)
	}
	if env.Procs.Running(key) {
		return nil
	}
	detail := xrayLogTail(logPath)
	if detail == "" {
		detail = env.Procs.LastError(key)
	}
	if detail == "" {
		detail = "process exited"
	}
	return fmt.Errorf("process exited during startup: %s", detail)
}

// xrayLogTail returns the last non-empty line from an Xray log file.
func xrayLogTail(path string) string {
	const maxBytes = 512
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > maxBytes {
		_, _ = f.Seek(-maxBytes, io.SeekEnd)
	}
	raw, _ := io.ReadAll(f)
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if len(line) > 240 {
			line = line[len(line)-240:]
		}
		return line
	}
	return ""
}

// openNodeDirectPort makes a best-effort attempt to allow the Direct Download
// port through the foreign server's local firewall (ufw or firewalld). Cloud
// provider firewalls still have to be opened by the operator manually.
func openNodeDirectPort(ctx context.Context, env Env, port int) string {
	if env.Runner == nil || env.DryRun {
		return ""
	}
	portSpec := strconv.Itoa(port) + "/tcp"
	if out, err := env.Runner.Run(ctx, 3*time.Second, "ufw", "status"); err == nil && strings.Contains(strings.ToLower(out), "status: active") {
		if _, err := env.Runner.Run(ctx, 5*time.Second, "ufw", "allow", portSpec); err == nil {
			return "ufw allowed " + portSpec
		}
		return "warning: ufw could not allow " + portSpec
	}
	if _, err := env.Runner.Run(ctx, 3*time.Second, "firewall-cmd", "--state"); err == nil {
		if _, err := env.Runner.Run(ctx, 5*time.Second, "firewall-cmd", "--permanent", "--add-port="+portSpec); err == nil {
			_, _ = env.Runner.Run(ctx, 5*time.Second, "firewall-cmd", "--reload")
			return "firewalld allowed " + portSpec
		}
		return "warning: firewalld could not allow " + portSpec
	}
	return "no local ufw/firewalld; open TCP " + strconv.Itoa(port) + " in the foreign firewall"
}

func buildXrayServerConfig(t model.Tunnel, nodeGreIP string) ([]byte, error) {
	cfg := t.EngineConfig
	uuid := str(cfg["uuid"])
	priv := str(cfg["private_key"])
	sid := str(cfg["short_id"])
	sni := str(cfg["server_name"])
	flow := str(cfg["flow"])
	dest := str(cfg["dest"])
	if uuid == "" || priv == "" || sid == "" || sni == "" {
		return nil, fmt.Errorf("کلیدهای Xray کامل نیستند؛ تونل را دوباره بسازید")
	}
	if dest == "" {
		dest = sni + ":443"
	}
	direct := DirectDownload(t)
	client := map[string]any{"id": uuid}
	stream := map[string]any{
		"security": "reality",
		"realitySettings": map[string]any{
			"show":        false,
			"dest":        dest,
			"xver":        0,
			"serverNames": []string{sni},
			"privateKey":  priv,
			"shortIds":    []string{sid},
		},
	}
	listen := nodeGreIP
	if direct {
		// XHTTP + REALITY serves both legs (upload through the Iran tunnel and
		// download straight from the foreign public IP) on the same inbound.
		// The server config never carries downloadSettings; that belongs only
		// in the client share link. Flow is not valid for XHTTP.
		listen = "0.0.0.0"
		stream["network"] = "xhttp"
		stream["xhttpSettings"] = map[string]any{
			"path": xrayXHTTPPath(t),
			"mode": XrayXHTTPMode,
		}
	} else {
		if flow != "" {
			client["flow"] = flow
		}
		stream["network"] = "tcp"
	}
	doc := map[string]any{
		"log": map[string]any{"loglevel": "warning"},
		"inbounds": []any{
			map[string]any{
				"tag":      "vless-in",
				"listen":   listen,
				"port":     t.TargetPort,
				"protocol": "vless",
				"settings": map[string]any{
					"clients":    []any{client},
					"decryption": "none",
				},
				"streamSettings": stream,
				"sniffing": map[string]any{
					"enabled":      true,
					"destOverride": []string{"http", "tls", "quic"},
				},
			},
		},
		"outbounds": []any{
			map[string]any{"protocol": "freedom", "tag": "direct"},
		},
	}
	return json.MarshalIndent(doc, "", "  ")
}
