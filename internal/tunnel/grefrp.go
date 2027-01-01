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

// GREFRPEngine creates a GRE link and runs FRP (frps on the hub, frpc on the
// foreign node) to publish a foreign service on an Iran hub public port.
type GREFRPEngine struct{}

func (e *GREFRPEngine) Name() string { return model.EngineGREFRP }

func (e *GREFRPEngine) Info(env Env) EngineInfo {
	binName, configured := "frps", env.Settings.FRPSBinary
	if env.Role == model.RoleNode {
		binName, configured = "frpc", env.Settings.FRPCBinary
	}
	ready := true
	note := ""
	if _, err := resolveBinary(env, configured, binName); err != nil {
		ready = false
		note = err.Error()
	}
	return EngineInfo{
		Name:        model.EngineGREFRP,
		Label:       "GRE + FRP",
		Description: "تونل GRE به‌همراه FRP برای انتشار سرویس سرور خارج روی پورت عمومی سرور ایران",
		RequiresGRE: true,
		Binary:      binName,
		Protocols:   []string{"tcp", "udp"},
		Ready:       ready,
		ReadyNote:   note,
	}
}

func (e *GREFRPEngine) Validate(t model.Tunnel) error {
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
	if p := normalizeProtocol(t.Protocol); p != "tcp" && p != "udp" {
		return fmt.Errorf("پروتکل نامعتبر")
	}
	if len(t.Secret) < 8 {
		return fmt.Errorf("کلید تونل خیلی کوتاه است")
	}
	return validateGREAddrs(t)
}

func (e *GREFRPEngine) Apply(ctx context.Context, env Env, in ApplyInput) (string, error) {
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
	proto := normalizeProtocol(t.Protocol)

	if env.Role == model.RoleNode {
		bin, err := resolveBinary(env, env.Settings.FRPCBinary, "frpc")
		if err != nil {
			return "", err
		}
		cfg := buildFRPCConfig(t, in.HubGreIP, proto)
		path, err := writeConfigFile(env, []string{id, "frpc.toml"}, []byte(cfg), 0o600)
		if err != nil {
			return "", err
		}
		key := procKey(env, t.ID, "frpc")
		logPath := env.logPath("frpc-" + t.ID + ".log")
		if err := env.Procs.Start(ctx, key, logPath, bin, "-c", path); err != nil {
			return "", err
		}
		if !env.DryRun {
			if err := waitProcAlive(env, key, logPath, 250*time.Millisecond); err != nil {
				env.Procs.Stop(key)
				return "", fmt.Errorf("FRPC exited during startup: %w", err)
			}
		}
		return "frpc started over GRE " + iface, nil
	}

	bin, err := resolveBinary(env, env.Settings.FRPSBinary, "frps")
	if err != nil {
		return "", err
	}
	cfg := buildFRPSConfig(t, in.HubGreIP)
	path, err := writeConfigFile(env, []string{id, "frps.toml"}, []byte(cfg), 0o600)
	if err != nil {
		return "", err
	}
	key := procKey(env, t.ID, "frps")
	logPath := env.logPath("frps-" + t.ID + ".log")
	if err := env.Procs.Start(ctx, key, logPath, bin, "-c", path); err != nil {
		return "", err
	}
	if !env.DryRun {
		controlAddr := net.JoinHostPort(in.HubGreIP, strconv.Itoa(t.ControlPort))
		if err := waitProcListening(ctx, env, key, controlAddr, logPath, 3*time.Second); err != nil {
			env.Procs.Stop(key)
			return "", fmt.Errorf("FRPS did not listen on %s: %w", controlAddr, err)
		}
	}
	return "frps started over GRE " + iface, nil
}

func (e *GREFRPEngine) Stop(ctx context.Context, env Env, in ApplyInput) error {
	key := procKey(env, in.Tunnel.ID, "frps")
	if env.Role == model.RoleNode {
		key = procKey(env, in.Tunnel.ID, "frpc")
	}
	env.Procs.Stop(key)
	RemoveGRE(ctx, env, tunnelIface(in.Tunnel))
	return nil
}

func (e *GREFRPEngine) Status(ctx context.Context, env Env, in ApplyInput) (Status, error) {
	t := in.Tunnel
	st := Status{CheckedAt: env.now().UTC()}
	iface := tunnelIface(t)
	key := procKey(env, t.ID, "frps")
	if env.Role == model.RoleNode {
		key = procKey(env, t.ID, "frpc")
	}
	if !LinkExists(env, iface) {
		st.State = model.StatusStopped
		st.Message = "GRE interface " + iface + " is not present"
		return st, nil
	}
	running := env.Procs.Running(key)
	if !running {
		st.State = model.StatusStopped
		st.Message = "FRP process is not running"
		if le := env.Procs.LastError(key); le != "" {
			st.State = model.StatusError
			st.Message = "FRP exited: " + le
		}
		return st, nil
	}
	st.Active = true
	st.State = model.StatusRunning
	st.Message = "FRP running"
	st.RXBytes, st.TXBytes = LinkCounters(iface)
	if env.DryRun {
		st.Message = "dry-run: FRP running"
		return st, nil
	}
	addr := net.JoinHostPort(in.HubGreIP, strconv.Itoa(t.ControlPort))
	if lat, err := dialLatency(addr, 1500*time.Millisecond); err == nil {
		st.LatencyMS = lat
	} else {
		st.State = model.StatusDegraded
		st.Message = "GRE/FRP control port unreachable: " + err.Error()
		return st, nil
	}
	if normalizeProtocol(t.Protocol) == "tcp" {
		if env.Role == model.RoleNode {
			targetAddr := net.JoinHostPort(defaultTargetHost(t.TargetHost), strconv.Itoa(t.TargetPort))
			if _, err := dialLatency(targetAddr, 1500*time.Millisecond); err != nil {
				st.State = model.StatusDegraded
				st.Message = "سرویس مقصد روی سرور خارج (" + targetAddr + ") در دسترس نیست: " + err.Error()
				return st, nil
			}
			st.Message = "FRP running; target " + targetAddr + " reachable"
		} else {
			pubAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(t.PublicPort))
			if _, err := dialLatency(pubAddr, 1200*time.Millisecond); err != nil {
				st.State = model.StatusDegraded
				st.Message = "پورت عمومی " + strconv.Itoa(t.PublicPort) + " روی سرور ایران توسط FRP باز نشده است (frpc وصل نشده یا پورت اشغال است): " + err.Error()
				return st, nil
			}
			st.Message = "FRP running; public port " + strconv.Itoa(t.PublicPort) + " open"
		}
	}
	return st, nil
}

func buildFRPSConfig(t model.Tunnel, hubGreIP string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "bindAddr = %s\n", tomlString(hubGreIP))
	fmt.Fprintf(&b, "bindPort = %d\n", t.ControlPort)
	b.WriteString("proxyBindAddr = \"0.0.0.0\"\n")
	b.WriteString("auth.method = \"token\"\n")
	fmt.Fprintf(&b, "auth.token = %s\n", tomlString(t.Secret))
	b.WriteString("log.to = \"console\"\n")
	b.WriteString("log.level = \"info\"\n")
	fmt.Fprintf(&b, "allowPorts = [{ start = %d, end = %d }]\n", t.PublicPort, t.PublicPort)
	return b.String()
}

func buildFRPCConfig(t model.Tunnel, hubGreIP, proto string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "serverAddr = %s\n", tomlString(hubGreIP))
	fmt.Fprintf(&b, "serverPort = %d\n", t.ControlPort)
	b.WriteString("auth.method = \"token\"\n")
	fmt.Fprintf(&b, "auth.token = %s\n", tomlString(t.Secret))
	b.WriteString("loginFailExit = false\n")
	b.WriteString("log.to = \"console\"\n")
	b.WriteString("log.level = \"info\"\n\n")
	b.WriteString("[[proxies]]\n")
	fmt.Fprintf(&b, "name = %s\n", tomlString(t.ID))
	fmt.Fprintf(&b, "type = %s\n", tomlString(proto))
	fmt.Fprintf(&b, "localIP = %s\n", tomlString(defaultTargetHost(t.TargetHost)))
	fmt.Fprintf(&b, "localPort = %d\n", t.TargetPort)
	fmt.Fprintf(&b, "remotePort = %d\n", t.PublicPort)
	return b.String()
}
