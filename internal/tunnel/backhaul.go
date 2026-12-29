package tunnel

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/validate"
)

var backhaulTransports = map[string]bool{
	"tcp": true, "tcpmux": true, "udp": true, "ws": true,
	"wss": true, "wsmux": true, "wssmux": true,
}

// BackhaulEngine runs Backhaul over the GRE link. The hub is the server and
// the foreign node is the client.
type BackhaulEngine struct{}

func (e *BackhaulEngine) Name() string { return model.EngineBackhaul }

func (e *BackhaulEngine) Info(env Env) EngineInfo {
	ready := true
	note := ""
	if _, err := resolveBinary(env, env.Settings.BackhaulBinary, "backhaul"); err != nil {
		ready = false
		note = err.Error()
	}
	return EngineInfo{
		Name:        model.EngineBackhaul,
		Label:       "Backhaul",
		Description: "انتشار پورت روی GRE با Backhaul (tcp، tcpmux، udp، ws، wss و mux)",
		RequiresGRE: true,
		Binary:      "backhaul",
		Protocols:   []string{"tcp", "udp"},
		Ready:       ready,
		ReadyNote:   note,
	}
}

func (e *BackhaulEngine) Validate(t model.Tunnel) error {
	if err := validate.Port(t.PublicPort); err != nil {
		return fmt.Errorf("پورت عمومی: %w", err)
	}
	if err := validate.Port(t.ControlPort); err != nil {
		return fmt.Errorf("پورت کنترل: %w", err)
	}
	if t.PublicPort == t.ControlPort {
		return fmt.Errorf("پورت عمومی و پورت کنترل نباید یکی باشند")
	}
	if err := validate.Port(t.TargetPort); err != nil {
		return fmt.Errorf("پورت مقصد: %w", err)
	}
	if len(t.Secret) < 8 {
		return fmt.Errorf("کلید تونل خیلی کوتاه است")
	}
	tr := backhaulTransport(t)
	if !backhaulTransports[tr] {
		return fmt.Errorf("ترنسپورت Backhaul نامعتبر است: %s", tr)
	}
	if tr == "udp" && normalizeProtocol(t.Protocol) != "udp" {
		return fmt.Errorf("برای ترنسپورت udp باید پروتکل تونل udp باشد")
	}
	if t.TargetHost != "" {
		if err := validate.Host(t.TargetHost); err != nil {
			return fmt.Errorf("آدرس سرویس مقصد: %w", err)
		}
	}
	return validateGREAddrs(t)
}

func (e *BackhaulEngine) Apply(ctx context.Context, env Env, in ApplyInput) (string, error) {
	t := in.Tunnel
	if err := e.Validate(t); err != nil {
		return "", err
	}
	id, err := safeFileID(t.ID)
	if err != nil {
		return "", err
	}
	bin, err := resolveBinary(env, env.Settings.BackhaulBinary, "backhaul")
	if err != nil {
		return "", err
	}
	iface := tunnelIface(t)
	localPub, remotePub, localGre, remoteGre := GREParams(env, in)
	if err := EnsureGRE(ctx, env, iface, localPub, remotePub, localGre, remoteGre, t.GreKey); err != nil {
		return "", err
	}
	tr := backhaulTransport(t)
	var cfg string
	if env.Role == model.RoleNode {
		cfg = buildBackhaulClient(t, in.HubGreIP, tr)
	} else {
		// The Backhaul server runs on the hub and dials the target through the
		// GRE link. When no explicit target host is set the target is expected
		// on the foreign node's GRE address.
		if strings.TrimSpace(t.TargetHost) == "" {
			t.TargetHost = in.NodeGreIP
		}
		certPath, keyPath := "", ""
		if tr == "wss" || tr == "wssmux" {
			certPath, keyPath, err = ensureBackhaulCert(env, id)
			if err != nil {
				return "", err
			}
		}
		cfg = buildBackhaulServer(t, in.HubGreIP, tr, certPath, keyPath)
	}
	path, err := writeConfigFile(env, []string{id, "backhaul-hub.toml"}, []byte(cfg), 0o600)
	if env.Role == model.RoleNode {
		path, err = writeConfigFile(env, []string{id, "backhaul-node.toml"}, []byte(cfg), 0o600)
	}
	if err != nil {
		return "", err
	}
	key := procKey(env, t.ID, "backhaul")
	if err := env.Procs.Start(ctx, key, env.logPath("backhaul-"+t.ID+".log"), bin, "-c", path); err != nil {
		return "", err
	}
	return "Backhaul started over GRE " + iface, nil
}

func (e *BackhaulEngine) Stop(ctx context.Context, env Env, in ApplyInput) error {
	env.Procs.Stop(procKey(env, in.Tunnel.ID, "backhaul"))
	RemoveGRE(ctx, env, tunnelIface(in.Tunnel))
	return nil
}

func (e *BackhaulEngine) Status(ctx context.Context, env Env, in ApplyInput) (Status, error) {
	t := in.Tunnel
	st := Status{CheckedAt: env.now().UTC()}
	iface := tunnelIface(t)
	key := procKey(env, t.ID, "backhaul")
	if !LinkExists(env, iface) {
		st.State = model.StatusStopped
		st.Message = "GRE interface " + iface + " is not present"
		return st, nil
	}
	if !env.Procs.Running(key) {
		st.State = model.StatusStopped
		st.Message = "Backhaul process is not running"
		if le := env.Procs.LastError(key); le != "" {
			st.State = model.StatusError
			st.Message = "Backhaul exited: " + le
		}
		return st, nil
	}
	st.Active = true
	st.State = model.StatusRunning
	st.Message = "Backhaul running"
	st.RXBytes, st.TXBytes = LinkCounters(iface)
	if env.DryRun {
		st.Message = "dry-run: Backhaul running"
		return st, nil
	}
	if tr := backhaulTransport(t); tr != "udp" {
		addr := net.JoinHostPort(in.HubGreIP, strconv.Itoa(t.ControlPort))
		if lat, err := dialLatency(addr, 1500*time.Millisecond); err == nil {
			st.LatencyMS = lat
		} else if env.Role == model.RoleNode {
			st.State = model.StatusDegraded
			st.Message = "Backhaul server unreachable: " + err.Error()
		}
	}
	return st, nil
}

func backhaulTransport(t model.Tunnel) string {
	v := "tcp"
	if t.EngineConfig != nil {
		if s := strings.ToLower(strings.TrimSpace(str(t.EngineConfig["transport"]))); s != "" {
			v = s
		}
	}
	return v
}

func validateGREAddrs(t model.Tunnel) error {
	if t.GreLocalIP != "" && validate.IPv4(t.GreLocalIP) != nil {
		return fmt.Errorf("آی‌پی GRE سرور ایران نامعتبر است")
	}
	if t.GreRemoteIP != "" && validate.IPv4(t.GreRemoteIP) != nil {
		return fmt.Errorf("آی‌پی GRE سرور خارج نامعتبر است")
	}
	if t.GreLocalIP != "" && t.GreLocalIP == t.GreRemoteIP {
		return fmt.Errorf("آی‌پی GRE دو طرف نباید یکی باشد")
	}
	return nil
}

func tunnelIface(t model.Tunnel) string {
	if strings.TrimSpace(t.HubIface) != "" {
		return t.HubIface
	}
	return IfaceName(t.ID)
}

func buildBackhaulServer(t model.Tunnel, hubGreIP, transport, certPath, keyPath string) string {
	var b strings.Builder
	b.WriteString("[server]\n")
	fmt.Fprintf(&b, "bind_addr = %s\n", tomlString(net.JoinHostPort(hubGreIP, strconv.Itoa(t.ControlPort))))
	fmt.Fprintf(&b, "transport = %s\n", tomlString(transport))
	fmt.Fprintf(&b, "accept_udp = %t\n", normalizeProtocol(t.Protocol) == "udp")
	fmt.Fprintf(&b, "token = %s\n", tomlString(t.Secret))
	b.WriteString("keepalive_period = 75\n")
	b.WriteString("heartbeat = 40\n")
	b.WriteString("channel_size = 2048\n")
	b.WriteString("nodelay = true\n")
	b.WriteString("web_port = 0\n")
	b.WriteString("log_level = \"info\"\n")
	b.WriteString("skip_optz = true\n")
	if certPath != "" {
		fmt.Fprintf(&b, "tls_cert = %s\n", tomlString(certPath))
		fmt.Fprintf(&b, "tls_key = %s\n", tomlString(keyPath))
	}
	target := defaultTargetHost(t.TargetHost)
	fmt.Fprintf(&b, "ports = [%s]\n", tomlString(fmt.Sprintf("%d=%s", t.PublicPort, net.JoinHostPort(target, strconv.Itoa(t.TargetPort)))))
	return b.String()
}

func buildBackhaulClient(t model.Tunnel, hubGreIP, transport string) string {
	var b strings.Builder
	b.WriteString("[client]\n")
	fmt.Fprintf(&b, "remote_addr = %s\n", tomlString(net.JoinHostPort(hubGreIP, strconv.Itoa(t.ControlPort))))
	fmt.Fprintf(&b, "transport = %s\n", tomlString(transport))
	fmt.Fprintf(&b, "token = %s\n", tomlString(t.Secret))
	b.WriteString("connection_pool = 8\n")
	b.WriteString("aggressive_pool = false\n")
	b.WriteString("keepalive_period = 75\n")
	b.WriteString("dial_timeout = 10\n")
	b.WriteString("retry_interval = 3\n")
	b.WriteString("nodelay = true\n")
	b.WriteString("web_port = 0\n")
	b.WriteString("log_level = \"info\"\n")
	b.WriteString("skip_optz = true\n")
	return b.String()
}
