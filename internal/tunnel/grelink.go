package tunnel

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/validate"
)

// GRELinkEngine creates a GRE link and a lightweight built-in TCP relay on the
// hub for a service reachable via the foreign node's GRE address.
type GRELinkEngine struct{}

func (e *GRELinkEngine) Name() string { return model.EngineGRELink }

func (e *GRELinkEngine) Info(env Env) EngineInfo {
	return EngineInfo{
		Name:        model.EngineGRELink,
		Label:       "GRE Link (رله TCP داخلی)",
		Description: "تونل خالص GRE به‌همراه رله TCP داخلی پنل روی سرور ایران؛ بدون نیاز به باینری اضافه",
		RequiresGRE: true,
		Binary:      "built-in",
		Protocols:   []string{"tcp"},
		Ready:       true,
	}
}

func (e *GRELinkEngine) Validate(t model.Tunnel) error {
	if normalizeProtocol(t.Protocol) != "tcp" {
		return fmt.Errorf("موتور GRE Link فقط از TCP پشتیبانی می‌کند")
	}
	if err := validate.Port(t.PublicPort); err != nil {
		return fmt.Errorf("پورت عمومی: %w", err)
	}
	if err := validate.Port(t.TargetPort); err != nil {
		return fmt.Errorf("پورت مقصد: %w", err)
	}
	if t.TargetHost != "" {
		if err := validate.Host(t.TargetHost); err != nil {
			return fmt.Errorf("آدرس مقصد: %w", err)
		}
	}
	return validateGREAddrs(t)
}

func (e *GRELinkEngine) Apply(ctx context.Context, env Env, in ApplyInput) (string, error) {
	t := in.Tunnel
	if err := e.Validate(t); err != nil {
		return "", err
	}
	iface := tunnelIface(t)
	localPub, remotePub, localGre, remoteGre := GREParams(env, in)
	if err := EnsureGRE(ctx, env, iface, localPub, remotePub, localGre, remoteGre, t.GreKey); err != nil {
		return "", err
	}
	if env.Role == model.RoleHub {
		relayKey := procKey(env, t.ID, "link-relay")
		listen := "0.0.0.0:" + strconv.Itoa(t.PublicPort)
		host := t.TargetHost
		if host == "" {
			host = in.NodeGreIP
		}
		target := net.JoinHostPort(host, strconv.Itoa(t.TargetPort))
		if err := env.Relays.Ensure(relayKey, listen, target); err != nil {
			return "", err
		}
		return fmt.Sprintf("GRE %s up; relay %s -> %s", iface, listen, target), nil
	}
	// On the node there is no local process to run. In dry-run mode a synthetic
	// process entry records that the link is "up" so stop/status previews behave
	// like the real thing (where LinkExists checks the kernel interface).
	if env.DryRun {
		if err := env.Procs.Start(ctx, procKey(env, t.ID, "link"), env.logPath("gre-link-"+t.ID+".log"), "ip", "link", "set", "dev", iface, "up"); err != nil {
			return "", err
		}
	}
	return "GRE " + iface + " up", nil
}

func (e *GRELinkEngine) Stop(ctx context.Context, env Env, in ApplyInput) error {
	if env.Role == model.RoleHub {
		env.Relays.Stop(procKey(env, in.Tunnel.ID, "link-relay"))
	} else if env.DryRun {
		env.Procs.Stop(procKey(env, in.Tunnel.ID, "link"))
	}
	RemoveGRE(ctx, env, tunnelIface(in.Tunnel))
	return nil
}

func (e *GRELinkEngine) Status(ctx context.Context, env Env, in ApplyInput) (Status, error) {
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
		if env.DryRun && !env.Procs.Running(procKey(env, t.ID, "link")) {
			st.State = model.StatusStopped
			st.Message = "dry-run: GRE link is down"
			return st, nil
		}
		st.Active, st.State, st.Message = true, model.StatusRunning, "GRE link up"
		return st, nil
	}
	relayKey := procKey(env, t.ID, "link-relay")
	if !env.Relays.Active(relayKey) {
		st.State = model.StatusStopped
		st.Message = "GRE link up but relay is not running"
		return st, nil
	}
	st.Active, st.State, st.Message = true, model.StatusRunning, "GRE link + relay up"
	if env.DryRun {
		return st, nil
	}
	host := t.TargetHost
	if host == "" {
		host = in.NodeGreIP
	}
	target := net.JoinHostPort(host, strconv.Itoa(t.TargetPort))
	if lat, err := dialLatency(target, 1800*time.Millisecond); err == nil {
		st.LatencyMS = lat
	} else {
		st.State = model.StatusDegraded
		st.Message = "target unreachable over GRE: " + err.Error()
	}
	return st, nil
}
