package tunnel

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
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
		Description: "ورودی VLESS Reality روی سرور خارج با رله TCP داخلی روی سرور ایران (ترافیک کاربر فقط از ایران وارد می‌شود)",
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
		if err := env.Procs.Start(ctx, key, env.logPath("xray-"+t.ID+".log"), bin, "run", "-config", path); err != nil {
			return "", err
		}
		return "Xray VLESS Reality started on " + net.JoinHostPort(in.NodeGreIP, strconv.Itoa(t.TargetPort)), nil
	}
	relayKey := procKey(env, t.ID, "xray-relay")
	listen := "0.0.0.0:" + strconv.Itoa(t.PublicPort)
	target := net.JoinHostPort(in.NodeGreIP, strconv.Itoa(t.TargetPort))
	if err := env.Relays.Ensure(relayKey, listen, target); err != nil {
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
	target := net.JoinHostPort(in.NodeGreIP, strconv.Itoa(t.TargetPort))
	if lat, err := dialLatency(target, 1800*time.Millisecond); err == nil {
		st.LatencyMS = lat
	} else {
		st.State = model.StatusDegraded
		st.Message = "Xray endpoint unreachable over GRE: " + err.Error()
	}
	return st, nil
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
	client := map[string]any{"id": uuid}
	if flow != "" {
		client["flow"] = flow
	}
	doc := map[string]any{
		"log": map[string]any{"loglevel": "warning"},
		"inbounds": []any{
			map[string]any{
				"tag":      "vless-in",
				"listen":   nodeGreIP,
				"port":     t.TargetPort,
				"protocol": "vless",
				"settings": map[string]any{
					"clients":    []any{client},
					"decryption": "none",
				},
				"streamSettings": map[string]any{
					"network":  "tcp",
					"security": "reality",
					"realitySettings": map[string]any{
						"show":        false,
						"dest":        dest,
						"xver":        0,
						"serverNames": []string{sni},
						"privateKey":  priv,
						"shortIds":    []string{sid},
					},
				},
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
