package panel

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/randutil"
	"speedvpntunell/internal/tunnel"
	"speedvpntunell/internal/validate"
)

type tunnelInput struct {
	Name         string         `json:"name"`
	NodeID       string         `json:"node_id"`
	Engine       string         `json:"engine"`
	Protocol     string         `json:"protocol"`
	Enabled      *bool          `json:"enabled"`
	AutoStart    *bool          `json:"auto_start"`
	AutoRestart  *bool          `json:"auto_restart"`
	PublicPort   int            `json:"public_port"`
	TargetHost   string         `json:"target_host"`
	TargetPort   int            `json:"target_port"`
	ControlPort  int            `json:"control_port"`
	HubIface     string         `json:"hub_iface"`
	GreLocalIP   string         `json:"gre_local_ip"`
	GreRemoteIP  string         `json:"gre_remote_ip"`
	GreKey       int            `json:"gre_key"`
	Secret       string         `json:"secret"`
	EngineConfig map[string]any `json:"engine_config"`
}

// applyResult is the outcome of building/checking a tunnel on both servers.
type applyResult struct {
	OK        bool                     `json:"ok"`
	Error     string                   `json:"error,omitempty"`
	Message   string                   `json:"message,omitempty"`
	Hub       *tunnel.Status           `json:"hub,omitempty"`
	Node      *model.AgentTunnelStatus `json:"node,omitempty"`
	NodeError string                   `json:"node_error,omitempty"`
	Warnings  []string                 `json:"warnings,omitempty"`

	// Evaluated tunnel state; persisted by the caller only after applying
	// failure hysteresis so a single slow probe never flaps the UI.
	state   string
	latency float64
	rxBytes uint64
	txBytes uint64
}

type tunnelView struct {
	model.Tunnel
	NodeName       string `json:"node_name,omitempty"`
	NodePublicIP   string `json:"node_public_ip,omitempty"`
	DirectDownload bool   `json:"direct_download,omitempty"`
	ClientLink     string `json:"client_link,omitempty"`
	DirectLink     string `json:"direct_link,omitempty"`
	SpareLink      string `json:"spare_link,omitempty"`
	XUIManaged     bool   `json:"xui_managed,omitempty"`
	XUIInboundID   int64  `json:"xui_inbound_id,omitempty"`
	XUILastError   string `json:"xui_last_error,omitempty"`
}

func (s *Server) viewOf(t model.Tunnel, nodes []model.Node) tunnelView {
	v := tunnelView{Tunnel: t, DirectDownload: tunnel.DirectDownload(t)}
	v.XUIManaged = tunnel.XUIManaged(t)
	if t.EngineConfig != nil {
		if id, ok := cfgInt64(t.EngineConfig["xui_inbound_id"]); ok {
			v.XUIInboundID = id
		}
		v.XUILastError = strVal(t.EngineConfig["xui_last_error"])
	}
	var nodeIP string
	for _, n := range nodes {
		if n.ID == t.NodeID {
			v.NodeName = n.Name
			nodeIP = strings.TrimSpace(n.PublicIP)
			v.NodePublicIP = nodeIP
			break
		}
	}
	if t.Engine == model.EngineXray && t.Enabled {
		hubIP := strings.TrimSpace(s.store.Settings().PublicIP)
		if hubIP == "" {
			hubIP = t.HubPublicIP
		}
		v.ClientLink = tunnel.XrayClientLink(t, hubIP)
		if v.DirectDownload {
			v.SpareLink = v.ClientLink
			if direct := tunnel.XrayDirectClientLink(t, hubIP, nodeIP); direct != "" {
				v.DirectLink = direct
				v.ClientLink = direct
			}
		}
	}
	return v
}

func (s *Server) viewByID(id string) (tunnelView, bool) {
	t, ok := s.store.Tunnel(id)
	if !ok {
		return tunnelView{}, false
	}
	return s.viewOf(t, s.store.Nodes()), true
}

func (s *Server) handleTunnelsList(w http.ResponseWriter, r *http.Request) {
	tunnels := s.store.Tunnels()
	nodes := s.store.Nodes()
	out := make([]tunnelView, 0, len(tunnels))
	for _, t := range tunnels {
		out = append(out, s.viewOf(t, nodes))
	}
	writeOK(w, map[string]any{"tunnels": out})
}

func (s *Server) handleTunnelGet(w http.ResponseWriter, r *http.Request) {
	v, ok := s.viewByID(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "تونل یافت نشد")
		return
	}
	writeOK(w, map[string]any{"tunnel": v})
}

func (s *Server) handleTunnelCreate(w http.ResponseWriter, r *http.Request) {
	var in tunnelInput
	if err := decodeJSON(r, &in, 64<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	base := model.Tunnel{ID: model.NewID("tun")}
	t, err := s.prepareTunnel(base, in, true)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.UpsertTunnel(t); err != nil {
		writeErr(w, http.StatusInternalServerError, "ذخیره تونل ناموفق بود")
		return
	}
	s.audit(r, sessionFrom(r).User, "tunnel.create", t.ID, t.Name+" ["+t.Engine+"]")

	var res *applyResult
	if t.Enabled && t.AutoStart {
		s.opMu.Lock()
		node, ok := s.store.Node(t.NodeID)
		if ok {
			ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
			ar := s.applyTunnelLocked(ctx, t, node)
			cancel()
			res = &ar
		}
		s.opMu.Unlock()
	}
	v, _ := s.viewByID(t.ID)
	if res != nil && res.OK {
		s.notifyEvent(t.ID, fmt.Sprintf("✅ تونل «%s» روی سرور ایران و خارج فعال شد.", t.Name), 2*time.Minute)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"tunnel": v, "apply": res})
}

func (s *Server) handleTunnelUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	old, ok := s.store.Tunnel(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "تونل یافت نشد")
		return
	}
	var in tunnelInput
	if err := decodeJSON(r, &in, 64<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := s.prepareTunnel(old, in, false)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	s.opMu.Lock()
	var warnings []string
	oldNode, oldNodeOK := s.store.Node(old.NodeID)
	if oldNodeOK && (old.Status == model.StatusRunning || old.Status == model.StatusDegraded || old.Status == model.StatusError) {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		warnings = s.stopTunnelLocked(ctx, old, oldNode)
		cancel()
	}
	if err := s.store.UpsertTunnel(updated); err != nil {
		s.opMu.Unlock()
		writeErr(w, http.StatusInternalServerError, "ذخیره تونل ناموفق بود")
		return
	}
	var res *applyResult
	if updated.Enabled && updated.AutoStart {
		node, ok := s.store.Node(updated.NodeID)
		if ok {
			ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
			ar := s.applyTunnelLocked(ctx, updated, node)
			cancel()
			res = &ar
		}
	}
	s.opMu.Unlock()

	s.audit(r, sessionFrom(r).User, "tunnel.update", updated.ID, updated.Name)
	v, _ := s.viewByID(updated.ID)
	writeOK(w, map[string]any{"tunnel": v, "apply": res, "warnings": warnings})
}

func (s *Server) handleTunnelDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	t, ok := s.store.Tunnel(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "تونل یافت نشد")
		return
	}
	s.opMu.Lock()
	var warnings []string
	if node, ok := s.store.Node(t.NodeID); ok {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		warnings = s.stopTunnelLocked(ctx, t, node)
		cancel()
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		_ = s.mgr.Stop(ctx, s.applyInputFor(t, model.Node{}))
		cancel()
	}
	s.store.DeleteTunnel(id)
	s.opMu.Unlock()
	s.audit(r, sessionFrom(r).User, "tunnel.delete", id, t.Name)
	writeOK(w, map[string]any{"ok": true, "warnings": warnings})
}

func (s *Server) handleTunnelApply(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	t, ok := s.store.Tunnel(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "تونل یافت نشد")
		return
	}
	if !t.Enabled {
		writeErr(w, http.StatusConflict, "این تونل غیرفعال است؛ ابتدا آن را ویرایش و فعال کنید")
		return
	}
	node, ok := s.store.Node(t.NodeID)
	if !ok {
		writeErr(w, http.StatusConflict, "سرور خارجی این تونل یافت نشد")
		return
	}
	s.opMu.Lock()
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	res := s.applyTunnelLocked(ctx, t, node)
	cancel()
	s.opMu.Unlock()
	s.audit(r, sessionFrom(r).User, "tunnel.apply", id, t.Name+" → "+res.Message)
	v, _ := s.viewByID(id)
	if res.OK {
		s.notifyEvent(id+":ok", fmt.Sprintf("✅ تونل «%s» با موفقیت فعال شد.", t.Name), 2*time.Minute)
	} else if res.Error != "" {
		s.notifyEvent(id+":err", fmt.Sprintf("⚠️ خطا در راه‌اندازی تونل «%s»: %s", t.Name, res.Error), 5*time.Minute)
	}
	writeOK(w, map[string]any{"apply": res, "tunnel": v})
}

func (s *Server) handleTunnelStop(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	t, ok := s.store.Tunnel(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "تونل یافت نشد")
		return
	}
	node, _ := s.store.Node(t.NodeID)
	s.opMu.Lock()
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	warnings := s.stopTunnelLocked(ctx, t, node)
	cancel()
	s.opMu.Unlock()
	s.audit(r, sessionFrom(r).User, "tunnel.stop", id, t.Name)
	v, _ := s.viewByID(id)
	writeOK(w, map[string]any{"ok": len(warnings) == 0, "warnings": warnings, "tunnel": v})
}

func (s *Server) handleTunnelRestart(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	t, ok := s.store.Tunnel(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "تونل یافت نشد")
		return
	}
	if !t.Enabled {
		writeErr(w, http.StatusConflict, "این تونل غیرفعال است")
		return
	}
	node, ok := s.store.Node(t.NodeID)
	if !ok {
		writeErr(w, http.StatusConflict, "سرور خارجی این تونل یافت نشد")
		return
	}
	s.opMu.Lock()
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	warnings := s.stopTunnelLocked(ctx, t, node)
	cancel()
	ctx2, cancel2 := context.WithTimeout(r.Context(), 35*time.Second)
	res := s.applyTunnelLocked(ctx2, t, node)
	cancel2()
	s.opMu.Unlock()
	res.Warnings = append(warnings, res.Warnings...)
	s.audit(r, sessionFrom(r).User, "tunnel.restart", id, t.Name+" → "+res.Message)
	v, _ := s.viewByID(id)
	writeOK(w, map[string]any{"apply": res, "tunnel": v})
}

func (s *Server) handleTunnelStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	t, ok := s.store.Tunnel(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "تونل یافت نشد")
		return
	}
	node, _ := s.store.Node(t.NodeID)
	s.opMu.Lock()
	ctx, cancel := context.WithTimeout(r.Context(), 18*time.Second)
	res := s.refreshTunnelLocked(ctx, t, node)
	cancel()
	s.opMu.Unlock()
	v, _ := s.viewByID(id)
	writeOK(w, map[string]any{"apply": res, "tunnel": v})
}

// ---------- tunnel preparation/validation ----------

func strVal(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func sanitizeEngineConfig(engine string, incoming map[string]any, prev model.Tunnel) (map[string]any, error) {
	switch engine {
	case model.EngineBackhaul:
		tr := "tcp"
		if incoming != nil {
			if v := strings.ToLower(strings.TrimSpace(strVal(incoming["transport"]))); v != "" {
				tr = v
			}
		}
		return map[string]any{"transport": tr}, nil
	case model.EngineXray:
		cfg := map[string]any{}
		if prev.Engine == model.EngineXray && prev.EngineConfig != nil {
			for k, v := range prev.EngineConfig {
				cfg[k] = v
			}
		}
		if incoming != nil {
			_, hadCreateNewField := incoming["create_new_inbound"]
			detachedSelected := false
			if raw, ok := incoming["inbound_id"]; ok {
				id := int64(0)
				if n, err := strconv.ParseInt(strings.TrimSpace(strVal(raw)), 10, 64); err == nil && n > 0 {
					id = n
				}
				if id > 0 {
					// The operator selected an inbound created manually in the
					// x-ui / 3x-ui panel. Never create a new inbound for this
					// tunnel; bind to the selected one and adopt its settings.
					oldID, _ := cfgInt64(cfg["xui_inbound_id"])
					wasSelected := false
					if v, ok := cfg["xui_inbound_selected"]; ok {
						wasSelected, _ = parseBoolValue(v)
					}
					cfg["xui_inbound_id"] = id
					cfg["xui_inbound_selected"] = true
					cfg["xui_managed"] = true
					cfg["xui_inbound_adopted"] = true
					cfg["create_new_inbound"] = false
					delete(cfg, "xui_last_error")
					if oldID != id || !wasSelected {
						// Newly selected (or switched) inbound: its metadata is
						// fetched from the panel on apply.
						if wasSelected && oldID > 0 && oldID != id {
							prev := cfgInt64Slice(cfg["xui_prev_selected_ids"])
							prev = append(prev, oldID)
							cfg["xui_prev_selected_ids"] = prev
						}
						delete(cfg, "xui_inbound_remark")
						delete(cfg, "xui_tag")
						delete(cfg, "xui_client_email")
						delete(cfg, "xui_domain")
					}
				} else {
					wasSelected := false
					if v, ok := cfg["xui_inbound_selected"]; ok {
						wasSelected, _ = parseBoolValue(v)
					}
					delete(cfg, "xui_inbound_selected")
					if wasSelected {
						detachedSelected = true
						// Switching an explicit existing-inbound tunnel back to
						// automatic mode: forget the borrowed inbound so the
						// panel creates/owns a fresh inbound for this tunnel,
						// and remember the old one so the tunnel's lingering
						// client there never makes auto mode hijack it.
						prev := cfgInt64Slice(cfg["xui_prev_selected_ids"])
						if oldID, ok := cfgInt64(cfg["xui_inbound_id"]); ok && oldID > 0 {
							prev = append(prev, oldID)
						}
						if len(prev) > 0 {
							cfg["xui_prev_selected_ids"] = prev
						}
						delete(cfg, "xui_inbound_id")
						delete(cfg, "xui_managed")
						delete(cfg, "xui_inbound_adopted")
						delete(cfg, "xui_inbound_remark")
						delete(cfg, "xui_tag")
						delete(cfg, "xui_client_email")
						delete(cfg, "xui_domain")
						delete(cfg, "xui_last_error")
					}
				}
			}
			if raw, ok := incoming["create_new_inbound"]; ok {
				createNew, valid := parseBoolValue(raw)
				if !valid {
					return nil, errors.New("مقدار گزینهٔ ساخت اینباند جدید نامعتبر است")
				}
				selected, _ := parseBoolValue(cfg["xui_inbound_selected"])
				if selected {
					// An explicitly selected existing inbound always wins; it
					// never creates a new inbound.
					cfg["create_new_inbound"] = false
					cfg["xui_inbound_adopted"] = true
				} else {
					wasNew := true
					if v, ok := cfg["create_new_inbound"]; ok {
						wasNew, _ = parseBoolValue(v)
					}
					cfg["create_new_inbound"] = createNew
					if createNew && !wasNew {
						// Switching to "create new inbound": detach from the
						// previous owned/adopted inbound so the next apply
						// creates a brand-new one for this tunnel. The old
						// inbound is remembered only so automatic mode never
						// hijacks it.
						if oldID, ok := cfgInt64(cfg["xui_inbound_id"]); ok && oldID > 0 {
							prevIDs := cfgInt64Slice(cfg["xui_prev_selected_ids"])
							prevIDs = append(prevIDs, oldID)
							cfg["xui_prev_selected_ids"] = prevIDs
						}
						delete(cfg, "xui_managed")
						delete(cfg, "xui_inbound_id")
						delete(cfg, "xui_inbound_adopted")
						delete(cfg, "xui_inbound_remark")
						delete(cfg, "xui_tag")
						delete(cfg, "xui_client_email")
						delete(cfg, "xui_domain")
						delete(cfg, "xui_last_error")
					}
				}
			}
			if detachedSelected && !hadCreateNewField {
				// API clients that switch a selected inbound back to automatic
				// mode without the new option keep the previous behavior and
				// get a fresh dedicated inbound.
				cfg["create_new_inbound"] = true
			}
			if raw, ok := incoming["direct_download"]; ok {
				direct, valid := parseBoolValue(raw)
				if !valid {
					return nil, errors.New("مقدار گزینهٔ دانلود مستقیم نامعتبر است")
				}
				cfg["direct_download"] = direct
			}
			if raw, ok := incoming["path"]; ok {
				p := strings.TrimSpace(strVal(raw))
				if p != "" {
					if !strings.HasPrefix(p, "/") {
						p = "/" + p
					}
					if !validXrayPath(p) {
						return nil, errors.New("مسیر XHTTP نامعتبر است؛ باید با / شروع شود و فقط حروف انگلیسی، عدد و - _ . ~ / داشته باشد (حداکثر ۶۴ کاراکتر)")
					}
					cfg["path"] = p
				}
			}
			if raw, ok := incoming["server_name"]; ok {
				sni := strings.ToLower(strings.TrimSpace(strVal(raw)))
				if sni != "" {
					if validate.Host(sni) != nil || len(sni) > 253 {
						return nil, errors.New("دامنه SNI برای Xray نامعتبر است")
					}
					cfg["server_name"] = sni
					cfg["dest"] = sni + ":443"
				}
			}
			if raw, ok := incoming["flow"]; ok {
				flow := strings.TrimSpace(strVal(raw))
				switch flow {
				case "":
					// keep existing flow (or default) when the field is omitted/blank
				case "none":
					cfg["flow"] = ""
				case "xtls-rprx-vision":
					cfg["flow"] = flow
				default:
					return nil, errors.New("مقدار flow برای Xray پشتیبانی نمی‌شود")
				}
			}
		}
		return cfg, nil
	case string(model.EngineSarab):
		cfg := map[string]any{}
		if prev.Engine == string(model.EngineSarab) && prev.EngineConfig != nil {
			for k, v := range prev.EngineConfig {
				cfg[k] = v
			}
		}
		if incoming != nil {
			if raw, ok := incoming["service_port"]; ok {
				port, valid := parsePortValue(raw)
				if !valid {
					return nil, errors.New("پورت سرویس مقصد سراب باید بین ۱ تا ۶۵۵۳۵ باشد")
				}
				cfg["service_port"] = port
			}
			if raw, ok := incoming["service_host"]; ok {
				host := strings.TrimSpace(strVal(raw))
				if host != "" {
					if err := validate.Host(host); err != nil {
						return nil, errors.New("آدرس سرویس مقصد سراب نامعتبر است")
					}
				}
				cfg["service_host"] = host
			}
			if raw, ok := incoming["sarab_paths"]; ok {
				paths, err := tunnel.ParseSarabPaths(strVal(raw))
				if err != nil {
					return nil, err
				}
				if len(paths) == 0 {
					delete(cfg, "sarab_paths")
				} else {
					cfg["sarab_paths"] = strings.Join(paths, ", ")
				}
			}
		}
		return cfg, nil
	default:
		return nil, nil
	}
}

func cfgInt64(v any) (int64, bool) {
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

// cfgInt64Slice reads a persisted list of positive inbound IDs (JSON reload
// yields []any with float64 elements).
func cfgInt64Slice(v any) []int64 {
	var out []int64
	seen := map[int64]bool{}
	add := func(id int64) {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	switch vals := v.(type) {
	case []int64:
		for _, id := range vals {
			add(id)
		}
	case []any:
		for _, raw := range vals {
			if id, ok := cfgInt64(raw); ok {
				add(id)
			}
		}
	}
	return out
}

func parsePortValue(v any) (int, bool) {
	switch x := v.(type) {
	case float64:
		if x < 1 || x > 65535 || x != float64(int(x)) {
			return 0, false
		}
		return int(x), true
	case int:
		if x < 1 || x > 65535 {
			return 0, false
		}
		return x, true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(x))
		if err != nil || n < 1 || n > 65535 {
			return 0, false
		}
		return n, true
	}
	return 0, false
}

func parseBoolValue(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	case float64:
		if x == 0 {
			return false, true
		}
		if x == 1 {
			return true, true
		}
		return false, false
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "1", "true", "yes", "on":
			return true, true
		case "0", "false", "no", "off", "":
			return false, true
		}
	}
	return false, false
}

func validXrayPath(p string) bool {
	if len(p) < 1 || len(p) > 64 || p[0] != '/' {
		return false
	}
	for _, r := range p {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '/' || r == '-' || r == '_' || r == '.' || r == '~' {
			continue
		}
		return false
	}
	return true
}

func urlPortOrDefault(raw string) int {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return 0
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.Atoi(p); err == nil {
			return n
		}
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return 443
	case "http":
		return 80
	}
	return 0
}

func (s *Server) prepareTunnel(base model.Tunnel, in tunnelInput, creating bool) (model.Tunnel, error) {
	t := base
	settings := s.store.Settings()
	if creating && t.Status == "" {
		t.Status = model.StatusStopped
	}

	t.Name = strings.TrimSpace(in.Name)
	if err := validate.Name(t.Name); err != nil {
		return t, errors.New("نام تونل باید بین ۲ تا ۴۸ کاراکتر باشد")
	}
	t.Engine = strings.TrimSpace(in.Engine)
	if err := validate.Engine(t.Engine); err != nil {
		return t, errors.New("موتور تونل نامعتبر است")
	}
	node, ok := s.store.Node(strings.TrimSpace(in.NodeID))
	if !ok {
		return t, errors.New("سرور خارجی انتخاب‌شده یافت نشد؛ ابتدا یک نود اضافه کنید")
	}
	t.NodeID = node.ID

	proto := strings.ToLower(strings.TrimSpace(in.Protocol))
	if proto == "" {
		proto = "tcp"
	}
	if proto != "tcp" && proto != "udp" {
		return t, errors.New("پروتکل تونل باید tcp یا udp باشد")
	}
	t.Protocol = proto

	if in.Enabled != nil {
		t.Enabled = *in.Enabled
	} else if creating {
		t.Enabled = true
	}
	if in.AutoStart != nil {
		t.AutoStart = *in.AutoStart
	} else if creating {
		t.AutoStart = true
	}
	if in.AutoRestart != nil {
		t.AutoRestart = *in.AutoRestart
	} else if creating {
		t.AutoRestart = true
	}

	t.PublicPort = in.PublicPort
	if t.PublicPort == 0 && !creating {
		// Editing a tunnel with the public port left blank keeps its current
		// port; new tunnels (and tunnels without one) get the first free port.
		t.PublicPort = base.PublicPort
	}
	t.TargetPort = in.TargetPort
	t.ControlPort = in.ControlPort
	t.TargetHost = strings.TrimSpace(in.TargetHost)
	t.GreKey = in.GreKey
	t.HubIface = strings.ToLower(strings.TrimSpace(in.HubIface))

	secret := strings.TrimSpace(in.Secret)
	if secret == "" {
		secret = base.Secret
	}
	if secret == "" {
		secret = randutil.Token(24)
	}
	t.Secret = secret

	if t.GreKey < 0 || int64(t.GreKey) > 4294967295 {
		return t, errors.New("کلید GRE باید بین ۰ تا ۴۲۹۴۹۶۷۲۹۵ باشد")
	}

	cfg, err := sanitizeEngineConfig(t.Engine, in.EngineConfig, base)
	if err != nil {
		return t, err
	}
	t.EngineConfig = cfg

	engine, ok := s.mgr.Engine(t.Engine)
	if !ok {
		return t, errors.New("موتور تونل پشتیبانی نمی‌شود")
	}

	if t.Engine == model.EngineXray && t.TargetPort == 0 {
		t.TargetPort = 10443
	}

	// Collect sibling tunnels for uniqueness checks.
	existing := s.store.Tunnels()
	var siblings []model.Tunnel
	for _, o := range existing {
		if o.ID != t.ID {
			siblings = append(siblings, o)
		}
	}

	if t.TargetHost != "" {
		if err := validate.Host(t.TargetHost); err != nil {
			return t, errors.New("آدرس مقصد (Target Host) نامعتبر است")
		}
	}

	if t.PublicPort == 0 {
		// Empty public_port on a new tunnel: pick the first free port on the
		// hub automatically so the operator never has to open/guess a port or
		// collide with the panel, agent or another tunnel.
		t.PublicPort = allocatePublicPort(siblings, settings)
		if t.PublicPort == 0 {
			return t, errors.New("هیچ پورت عمومی آزادی روی سرور ایران پیدا نشد؛ یک پورت خالی وارد کنید")
		}
	}
	// Reserved ports on the hub public interface.
	if err := validate.Port(t.PublicPort); err != nil {
		return t, errors.New("پورت عمومی باید بین ۱ تا ۶۵۵۳۵ باشد")
	}
	if t.PublicPort == settings.PanelPort {
		return t, fmt.Errorf("پورت عمومی نباید با پورت پنل (%d) یکی باشد", settings.PanelPort)
	}
	if t.PublicPort == settings.AgentPort {
		return t, fmt.Errorf("پورت عمومی نباید با پورت عامل نود (%d) یکی باشد", settings.AgentPort)
	}
	for _, o := range siblings {
		if o.PublicPort == t.PublicPort {
			return t, fmt.Errorf("پورت عمومی %d قبلاً توسط تونل «%s» استفاده شده است", t.PublicPort, o.Name)
		}
	}

	needControl := t.Engine == model.EngineGREFRP || t.Engine == model.EngineBackhaul
	if needControl {
		if t.ControlPort == 0 {
			t.ControlPort = allocateControlPort(siblings, settings, t.PublicPort)
		} else {
			if err := validate.Port(t.ControlPort); err != nil {
				return t, errors.New("پورت کنترل باید بین ۱ تا ۶۵۵۳۵ باشد")
			}
			if t.ControlPort == t.PublicPort {
				return t, errors.New("پورت کنترل نباید با پورت عمومی یکی باشد")
			}
			if t.ControlPort == settings.PanelPort || t.ControlPort == settings.AgentPort {
				return t, errors.New("پورت کنترل نباید با پورت پنل یا عامل نود یکی باشد")
			}
		}
	}
	// No port may be shared between tunnels: public ports listen on 0.0.0.0 and
	// control ports on the GRE address, which still collide on the same port.
	for _, o := range siblings {
		if t.ControlPort != 0 && o.ControlPort != 0 && t.ControlPort == o.ControlPort {
			return t, fmt.Errorf("پورت کنترل %d قبلاً توسط تونل «%s» استفاده شده است", t.ControlPort, o.Name)
		}
		if t.PublicPort == o.ControlPort && o.ControlPort != 0 {
			return t, fmt.Errorf("پورت عمومی %d با پورت کنترل تونل «%s» تداخل دارد", t.PublicPort, o.Name)
		}
		if t.ControlPort != 0 && t.ControlPort == o.PublicPort {
			return t, fmt.Errorf("پورت کنترل %d با پورت عمومی تونل «%s» تداخل دارد", t.ControlPort, o.Name)
		}
	}

	// Interface name uniqueness when set manually.
	if t.HubIface != "" {
		if err := validate.Iface(t.HubIface); err != nil {
			if validate.ReservedIface(t.HubIface) {
				return t, errors.New("این نام اینترفیس توسط کرنل رزرو شده است (مثل gre0)؛ نام دیگری انتخاب کنید")
			}
			return t, errors.New("نام اینترفیس GRE باید با حرف کوچک شروع شود و فقط شامل a-z، 0-9 و _ باشد (حداکثر ۱۵ کاراکتر)")
		}
		for _, o := range siblings {
			if o.HubIface == t.HubIface || (o.HubIface == "" && tunnel.IfaceName(o.ID) == t.HubIface) {
				return t, errors.New("این نام اینترفیس GRE قبلاً استفاده شده است")
			}
		}
	} else {
		auto := tunnel.IfaceName(t.ID)
		for _, o := range siblings {
			if o.HubIface == auto || (o.HubIface == "" && tunnel.IfaceName(o.ID) == auto) {
				return t, fmt.Errorf("نام اینترفیس GRE خودکار با اینترفیس تونل «%s» تداخل دارد؛ در تنظیمات پیشرفته نام دیگری انتخاب کنید", o.Name)
			}
		}
	}

	// GRE addressing: auto-allocate a unique /30 when both are empty.
	local := strings.TrimSpace(in.GreLocalIP)
	remote := strings.TrimSpace(in.GreRemoteIP)
	if local == "" && remote == "" {
		local, remote = allocateGREPair(siblings)
	} else {
		if local == "" || remote == "" {
			return t, errors.New("آی‌پی GRE سرور ایران و سرور خارج را هر دو وارد کنید یا هر دو را خالی بگذارید")
		}
		if err := validateGrePair(local, remote); err != nil {
			return t, err
		}
		for _, o := range siblings {
			if sameSlash30(local, o.GreLocalIP) {
				return t, fmt.Errorf("محدوده GRE %s/30 قبلاً توسط تونل «%s» استفاده شده است", local, o.Name)
			}
		}
	}
	t.GreLocalIP = local
	t.GreRemoteIP = remote

	// GRE keys must be unique per foreign server and should always be a
	// positive key: the Linux GRE driver keys tunnels by (local public IP,
	// remote public IP, GRE key) and mixing an unkeyed tunnel (key 0) with a
	// keyed tunnel (or reusing a key) can fail with "add tunnel ... File
	// exists". New tunnels therefore always receive a positive free key.
	if tunnelRequiresGRE(t) {
		var sameServer []model.Tunnel
		for _, o := range siblings {
			if tunnelRequiresGRE(o) && s.sameGREEndpoints(o, t) {
				sameServer = append(sameServer, o)
			}
		}
		if t.GreKey == 0 {
			t.GreKey = allocateGREKey(sameServer)
		} else {
			for _, o := range sameServer {
				if o.GreKey == t.GreKey {
					return t, fmt.Errorf("کلید GRE %d قبلاً توسط تونل «%s» روی همین سرور خارج استفاده شده است؛ کلید دیگری وارد کنید یا خالی بگذارید تا خودکار انتخاب شود", t.GreKey, o.Name)
				}
			}
		}
	}

	// Engine defaults (secrets, xray keys) and engine-specific validation.
	tunnel.EnsureEngineDefaults(&t)
	if err := engine.Validate(t); err != nil {
		return t, err
	}

	// A tunnel bound to an operator-selected inbound in x-ui / 3x-ui takes its
	// foreign port from that inbound when the tunnel is applied, so pre-flight
	// checks against a placeholder target_port would only reject valid setups.
	selectedExisting := tunnel.XUIInboundSelected(t)
	// Direct Download binds XHTTP on 0.0.0.0:<target_port> on the foreign
	// server, so that port must not collide with any other Xray inbound on the
	// same foreign server (in either direction) or with the node agent port.
	if !selectedExisting && t.Engine == model.EngineXray && tunnel.DirectDownload(t) {
		if agentPort := urlPortOrDefault(node.AgentURL); agentPort != 0 && agentPort == t.TargetPort {
			return t, fmt.Errorf("پورت Xray خارج %d با پورت عامل نود (%d) تداخل دارد؛ پورت دیگری انتخاب کنید", t.TargetPort, agentPort)
		}
	}
	if !selectedExisting && t.Engine == model.EngineXray {
		for _, o := range siblings {
			if o.Engine != model.EngineXray || !s.sameGREEndpoints(o, t) || o.TargetPort != t.TargetPort {
				continue
			}
			if tunnel.DirectDownload(t) || tunnel.DirectDownload(o) {
				return t, fmt.Errorf("پورت Xray خارج %d برای دانلود مستقیم با تونل «%s» روی همین سرور خارج تداخل دارد؛ پورت دیگری انتخاب کنید", t.TargetPort, o.Name)
			}
		}
	}
	// Sarab's node listener binds 0.0.0.0:<target_port> on the foreign server.
	if t.Engine == string(model.EngineSarab) {
		if agentPort := urlPortOrDefault(node.AgentURL); agentPort != 0 && agentPort == t.TargetPort {
			return t, fmt.Errorf("پورت ورودی سراب %d با پورت عامل نود (%d) تداخل دارد؛ پورت دیگری انتخاب کنید", t.TargetPort, agentPort)
		}
		for _, o := range siblings {
			if o.Engine == string(model.EngineSarab) && s.sameGREEndpoints(o, t) && o.TargetPort == t.TargetPort {
				return t, fmt.Errorf("پورت ورودی سراب %d قبلاً توسط تونل «%s» روی همین سرور خارج استفاده شده است", t.TargetPort, o.Name)
			}
		}
	}

	if t.HubPublicIP == "" || creating {
		if ip := strings.TrimSpace(settings.PublicIP); ip != "" {
			t.HubPublicIP = ip
		}
	}
	return t, nil
}

const maxAutoGreKey = 1<<31 - 1

// sameGREEndpoints reports whether two tunnels point at the same foreign
// server. The Linux GRE driver demultiplexes tunnels by (local IP, remote IP,
// GRE key), so tunnels that share a node (or at least its public IP) must not
// reuse the same key.
func (s *Server) sameGREEndpoints(a, b model.Tunnel) bool {
	if a.NodeID == b.NodeID {
		return true
	}
	na, okA := s.store.Node(a.NodeID)
	nb, okB := s.store.Node(b.NodeID)
	if !okA || !okB {
		return false
	}
	ipa, ipb := strings.TrimSpace(na.PublicIP), strings.TrimSpace(nb.PublicIP)
	return ipa != "" && ipa == ipb
}

// allocateGREKey picks the smallest positive GRE key not used by any of the
// sibling tunnels to the same server. Key 0 (no key) is never assigned
// automatically because an unkeyed tunnel conflicts with keyed tunnels that
// share the same public endpoints on Linux.
func allocateGREKey(siblings []model.Tunnel) int {
	used := make(map[int]bool, len(siblings))
	for _, o := range siblings {
		if o.GreKey > 0 {
			used[o.GreKey] = true
		}
	}
	for k := 1; k <= maxAutoGreKey; k++ {
		if !used[k] {
			return k
		}
	}
	return 1
}

// allocatePublicPort returns the first free TCP port on the Iran hub for a
// new tunnel's public listener. It avoids the panel/agent ports, every other
// tunnel's public/control port and ports already bound on the host. It mirrors
// the automatic foreign-port range (10443-10463) first, then common service
// ports and a wider ephemeral range.
func allocatePublicPort(siblings []model.Tunnel, settings model.Settings) int {
	used := map[int]bool{
		settings.PanelPort: true,
		settings.AgentPort: true,
	}
	for _, o := range siblings {
		if o.PublicPort > 0 {
			used[o.PublicPort] = true
		}
		if o.ControlPort > 0 {
			used[o.ControlPort] = true
		}
	}
	candidates := make([]int, 0, 25100)
	for p := 10443; p <= 10463; p++ {
		candidates = append(candidates, p)
	}
	for _, p := range []int{2083, 2087, 2096, 8443, 2053, 443} {
		candidates = append(candidates, p)
	}
	for p := 20000; p <= 45000; p++ {
		candidates = append(candidates, p)
	}
	for _, p := range candidates {
		if p < 1 || p > 65535 || used[p] {
			continue
		}
		if tunnel.PortIsFree(p) {
			return p
		}
	}
	return 0
}

func allocateControlPort(siblings []model.Tunnel, settings model.Settings, publicPort int) int {
	used := map[int]bool{settings.PanelPort: true, settings.AgentPort: true, publicPort: true}
	for _, o := range siblings {
		if o.ControlPort != 0 {
			used[o.ControlPort] = true
		}
	}
	for p := 7100; p < 65000; p++ {
		if !used[p] {
			return p
		}
	}
	return 7100
}

func grePairFor(n int) (string, string) {
	last := n * 4
	b2 := 210 + last/256
	b3 := last % 256
	return fmt.Sprintf("10.%d.%d.1", b2, b3), fmt.Sprintf("10.%d.%d.2", b2, b3)
}

func allocateGREPair(siblings []model.Tunnel) (string, string) {
	used := map[string]bool{}
	for _, o := range siblings {
		if o.GreLocalIP != "" {
			used[greNetworkKey(o.GreLocalIP)] = true
		}
	}
	for n := 0; n < 2944; n++ {
		local, remote := grePairFor(n)
		if !used[greNetworkKey(local)] {
			return local, remote
		}
	}
	return "10.200.255.1", "10.200.255.2"
}

func parseIPv4(s string) (net.IP, bool) {
	ip := net.ParseIP(strings.TrimSpace(s))
	if ip == nil {
		return nil, false
	}
	v4 := ip.To4()
	return v4, v4 != nil
}

func greNetworkKey(ipStr string) string {
	ip, ok := parseIPv4(ipStr)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d", ip[0], ip[1], ip[2]&0xfc)
}

func sameSlash30(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return greNetworkKey(a) == greNetworkKey(b)
}

func validateGrePair(local, remote string) error {
	l, ok := parseIPv4(local)
	if !ok {
		return errors.New("آی‌پی GRE سرور ایران باید یک IPv4 معتبر باشد (مثلاً 10.210.0.1)")
	}
	r, ok := parseIPv4(remote)
	if !ok {
		return errors.New("آی‌پی GRE سرور خارج باید یک IPv4 معتبر باشد (مثلاً 10.210.0.2)")
	}
	lh, rh := l[3]&0x03, r[3]&0x03
	if l[0] != r[0] || l[1] != r[1] || (l[2]&0xfc) != (r[2]&0xfc) {
		return errors.New("دو آی‌پی GRE باید در یک ساب‌نت /30 مشترک باشند (مثلاً 10.210.0.1 و 10.210.0.2)")
	}
	if lh != 1 && lh != 2 {
		return errors.New("آی‌پی GRE سرور ایران باید آدرس میزبان معتبر در /30 باشد (مثلاً .1 یا .2)")
	}
	if rh != 1 && rh != 2 {
		return errors.New("آی‌پی GRE سرور خارج باید آدرس میزبان معتبر در /30 باشد (مثلاً .1 یا .2)")
	}
	if lh == rh {
		return errors.New("آی‌پی GRE سرور ایران و سرور خارج نباید یکی باشند")
	}
	return nil
}

// ---------- apply / stop / refresh primitives (caller holds opMu) ----------

func (s *Server) applyInputFor(t model.Tunnel, node model.Node) tunnel.ApplyInput {
	settings := s.store.Settings()
	hubIP := strings.TrimSpace(settings.PublicIP)
	if hubIP == "" {
		hubIP = strings.TrimSpace(t.HubPublicIP)
	}
	return tunnel.ApplyInput{
		Tunnel:       t,
		HubPublicIP:  hubIP,
		NodePublicIP: strings.TrimSpace(node.PublicIP),
		HubGreIP:     t.GreLocalIP,
		NodeGreIP:    t.GreRemoteIP,
	}
}

func (s *Server) saveTunnelStatus(id, status, msg string, latency float64, rx, tx uint64) {
	_, _ = s.store.UpdateTunnel(id, func(t *model.Tunnel) {
		t.Status = status
		t.StatusMessage = msg
		t.LastCheck = time.Now().UTC()
		t.LatencyMS = latency
		t.RXBytes = rx
		t.TXBytes = tx
	})
}

func pickLatency(a, b float64) float64 {
	if a > 0 {
		return a
	}
	return b
}

func (s *Server) applyTunnelLocked(ctx context.Context, t model.Tunnel, node model.Node) applyResult {
	res := applyResult{}
	settings := s.store.Settings()
	s.mgr.SetSettings(settings)
	// Older Xray tunnels may predate auto-generated keys (UUID, REALITY
	// x25519 pair, short ID, SNI, path). Fill and persist them before applying
	// so both the panel inbound and the local engine see a complete config.
	if t.Engine == model.EngineXray {
		if updated, ok := s.store.UpdateTunnel(t.ID, func(tt *model.Tunnel) {
			tunnel.EnsureEngineDefaults(tt)
		}); ok {
			t = updated
		}
	}
	if t.CustomerID != "" {
		if c, ok := s.store.Customer(t.CustomerID); !ok {
			res.Error = "تونل به مشتری‌ای اختصاص دارد که دیگر وجود ندارد"
			res.Message = res.Error
			return res
		} else if reason := customerStatusReason(c, time.Now().UTC()); reason != "" || c.Suspended {
			if reason == "" {
				reason = customerStatusSuspended
			}
			res.Error = "پلن مشتری «" + c.Name + "» فعال نیست (" + customerReasonLabel(reason) + ")؛ تونل اجرا نشد"
			res.Message = res.Error
			s.saveTunnelStatus(t.ID, model.StatusStopped, res.Message, 0, 0, 0)
			return res
		}
	}
	in := s.applyInputFor(t, node)
	if !node.Enabled {
		res.Error = "سرور خارجی «" + node.Name + "» غیرفعال است؛ ابتدا آن را فعال کنید"
		res.Message = res.Error
		s.saveTunnelStatus(t.ID, model.StatusError, res.Message, 0, 0, 0)
		return res
	}
	if err := validate.IPv4(in.HubPublicIP); err != nil {
		res.Error = "آی‌پی عمومی سرور ایران نامعتبر یا خالی است؛ آن را در تنظیمات وارد کنید"
		res.Message = res.Error
		s.saveTunnelStatus(t.ID, model.StatusError, res.Message, 0, 0, 0)
		return res
	}
	if err := validate.IPv4(in.NodePublicIP); err != nil {
		res.Error = "آی‌پی عمومی سرور خارج نامعتبر است"
		res.Message = res.Error
		s.saveTunnelStatus(t.ID, model.StatusError, res.Message, 0, 0, 0)
		return res
	}

	// x-ui / 3x-ui auto-inbound: when enabled, the matching inbound is found
	// or created in the panel and the node's own Xray process is skipped. If
	// the panel is unreachable a tunnel that has never been managed falls back
	// to the built-in Xray; a tunnel that is already managed by the panel stays
	// managed (its local Xray cannot bind the same foreign port anyway).
	var xuiNote string
	if t.Engine == model.EngineXray {
		xst := settings.XUI
		selectedExisting := tunnel.XUIInboundSelected(t)
		_, explicitCreateChoice := t.EngineConfig["create_new_inbound"]
		explicitXUI := selectedExisting || explicitCreateChoice
		wasManaged := tunnel.XUIManaged(t) || selectedExisting
		if selectedExisting && (!xst.Enabled || strings.TrimSpace(xst.URL) == "" || strings.TrimSpace(xst.Username) == "" || xst.Password == "") {
			res.Error = "این تونل به اینباند انتخاب‌شده در x-ui / 3x-ui متصل است؛ ابتدا اتصال پنل x-ui را در تنظیمات فعال و ذخیره کنید"
			res.Message = res.Error
			s.saveTunnelStatus(t.ID, model.StatusError, res.Message, 0, 0, 0)
			return res
		}
		if xst.Enabled && (xst.AutoCreate || wasManaged || explicitXUI) {
			if !wasManaged && node.ID != "" && node.AgentURL != "" {
				// Free the foreign port if this tunnel was previously running its own Xray.
				sctx, scancel := context.WithTimeout(ctx, 8*time.Second)
				_ = s.nc.Stop(sctx, node, t.ID)
				scancel()
			}
			updated, xres, xerr := s.ensureXUIForTunnel(ctx, t, xst)
			if xerr != nil {
				if explicitXUI {
					res.Error = "اعمال تونل روی اینباند x-ui / 3x-ui ناموفق بود: " + xerr.Error()
					if selectedExisting {
						res.Error = "همگام‌سازی با اینباند انتخاب‌شده در x-ui / 3x-ui ناموفق بود: " + xerr.Error()
					}
					res.Message = res.Error
					_, _ = s.store.UpdateTunnel(t.ID, func(tt *model.Tunnel) {
						if tt.EngineConfig == nil {
							tt.EngineConfig = map[string]any{}
						}
						tt.EngineConfig["xui_last_error"] = xerr.Error()
					})
					s.saveTunnelStatus(t.ID, model.StatusError, res.Message, 0, 0, 0)
					return res
				}
				if wasManaged {
					res.Warnings = append(res.Warnings, "دسترسی به پنل x-ui / 3x-ui برقرار نشد؛ تونل همچنان مدیریت‌شده باقی ماند تا پورت سرور خارج دوباره اشغال نشود: "+xerr.Error())
					if kept, ok := s.store.UpdateTunnel(t.ID, func(tt *model.Tunnel) {
						if tt.EngineConfig == nil {
							tt.EngineConfig = map[string]any{}
						}
						tt.EngineConfig["xui_last_error"] = xerr.Error()
					}); ok {
						t = kept
					}
				} else {
					res.Warnings = append(res.Warnings, "ساخت/یافتن خودکار اینباند در پنل x-ui / 3x-ui ناموفق بود؛ Xray داخلی سرور خارج جایگزین شد: "+xerr.Error())
					if cleared, ok := s.store.UpdateTunnel(t.ID, func(tt *model.Tunnel) {
						if tt.EngineConfig == nil {
							tt.EngineConfig = map[string]any{}
						}
						tt.EngineConfig["xui_managed"] = false
						tt.EngineConfig["xui_last_error"] = xerr.Error()
					}); ok {
						t = cleared
					} else {
						if t.EngineConfig == nil {
							t.EngineConfig = map[string]any{}
						}
						t.EngineConfig["xui_managed"] = false
						t.EngineConfig["xui_last_error"] = xerr.Error()
					}
				}
			} else {
				t = updated
				xuiNote = xres.Message
			}
			settings = s.store.Settings()
			s.mgr.SetSettings(settings)
			in = s.applyInputFor(t, node)
		}
		// A tunnel already managed by x-ui / 3x-ui stays managed even when
		// auto-create is temporarily switched off: turning it back into a local
		// Xray process would double-bind the same port on the foreign server.
	}

	hubSt, hubErr := s.mgr.Apply(ctx, in)
	res.Hub = &hubSt
	if hubErr != nil {
		res.Error = "سرور ایران: " + hubErr.Error()
		res.Message = "راه‌اندازی روی سرور ایران ناموفق بود: " + hubErr.Error()
		s.saveTunnelStatus(t.ID, model.StatusError, res.Message, 0, 0, 0)
		return res
	}

	nctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req := model.ApplyRequest{
		Tunnel:       t,
		HubPublicIP:  in.HubPublicIP,
		HubGreIP:     in.HubGreIP,
		NodePublicIP: in.NodePublicIP,
		NodeGreIP:    in.NodeGreIP,
	}
	nodeSt, nodeErr := s.nc.Apply(nctx, node, req)
	if nodeErr != nil {
		res.NodeError = nodeErr.Error()
		res.Error = "سرور خارج («" + node.Name + "»): " + nodeErr.Error()
		res.Message = "سرور ایران فعال شد اما اعمال روی سرور خارجی ناموفق بود: " + nodeErr.Error()
		s.saveTunnelStatus(t.ID, model.StatusDegraded, res.Message, hubSt.LatencyMS, hubSt.RXBytes, hubSt.TXBytes)
		_, _ = s.store.UpdateNode(node.ID, func(n *model.Node) {
			n.Online = false
			n.LastError = nodeErr.Error()
		})
		return res
	}
	res.Node = &nodeSt
	_, _ = s.store.UpdateNode(node.ID, func(n *model.Node) {
		n.Online = true
		n.LastSeen = time.Now().UTC()
		n.LastError = ""
	})

	// For Direct Download, the node agent may have moved the Xray listener to
	// a free foreign port when the configured target port was already used by
	// another service. Adopt the effective port, persist it, and re-point the
	// hub relay + regenerated share links at it.
	var portChangeNote string
	if !tunnel.XUIManaged(t) && !tunnel.XUIInboundSelected(t) && tunnel.DirectDownload(t) && nodeSt.TargetPort > 0 && nodeSt.TargetPort != t.TargetPort {
		oldPort, newPort := t.TargetPort, nodeSt.TargetPort
		if _, ok := s.store.UpdateTunnel(t.ID, func(tt *model.Tunnel) { tt.TargetPort = newPort }); !ok {
			msg := "ذخیرهٔ پورت جدید سرور خارج ناموفق بود"
			res.Error = msg
			res.Message = msg
			s.saveTunnelStatus(t.ID, model.StatusError, msg, 0, 0, 0)
			return res
		}
		t.TargetPort = newPort
		s.mgr.SetSettings(settings)
		hubSt2, hubErr2 := s.mgr.Apply(ctx, s.applyInputFor(t, node))
		if hubErr2 != nil {
			msg := "پورت جدید سرور خارج ذخیره شد اما به‌روزرسانی رله ایران ناموفق بود: " + hubErr2.Error()
			res.Error = msg
			res.Message = msg
			s.saveTunnelStatus(t.ID, model.StatusError, msg, 0, 0, 0)
			return res
		}
		hubSt = hubSt2
		res.Hub = &hubSt
		portChangeNote = fmt.Sprintf("پورت سرور خارج از %d به %d تغییر کرد چون پورت قبلی اشغال بود", oldPort, newPort)
		res.Warnings = append(res.Warnings, portChangeNote+"؛ لینک‌ها با پورت جدید به‌روزرسانی شدند")
	}

	if !nodeSt.Active || (nodeSt.Status != "" && nodeSt.Status != model.StatusRunning) {
		state := model.StatusDegraded
		switch nodeSt.Status {
		case model.StatusError:
			state = model.StatusError
		case model.StatusStopped:
			state = model.StatusStopped
		}
		msg := nodeSt.Message
		if msg == "" {
			msg = nodeSt.Status
		}
		res.Message = "سرور ایران فعال است؛ وضعیت سرور خارج: " + msg
		res.Error = res.Message
		// Persist only the hub GRE counters: they match the user-visible
		// direction on the Iran side (RX = downloads returning from abroad,
		// TX = uploads going to the foreign node) and avoid mixing in the
		// node's mirrored counters.
		s.saveTunnelStatus(t.ID, state, res.Message, pickLatency(hubSt.LatencyMS, nodeSt.LatencyMS), hubSt.RXBytes, hubSt.TXBytes)
		return res
	}

	if tunnel.DirectDownload(t) {
		if in.NodePublicIP == "" {
			res.Warnings = append(res.Warnings, "آی‌پی عمومی سرور خارج خالی است؛ لینک دانلود مستقیم ساخته نمی‌شود")
		} else {
			addr := net.JoinHostPort(in.NodePublicIP, strconv.Itoa(t.TargetPort))
			pctx, pcancel := context.WithTimeout(context.Background(), 3*time.Second)
			perr := tunnel.QuickTCPProbe(pctx, addr, 1800*time.Millisecond)
			pcancel()
			if perr != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("پورت دانلود مستقیم روی سرور خارج (%s) از بیرون در دسترس نیست؛ TCP %d را در فایروال محلی و ابری سرور خارج باز کنید (%v)", addr, t.TargetPort, perr))
			}
		}
	}

	res.OK = true
	res.Message = "تونل روی سرور ایران و سرور خارج فعال است"
	if tunnel.DirectDownload(t) {
		res.Message = "تونل فعال است؛ دانلود مستقیم از سرور خارج (XHTTP + REALITY) و لینک یدک از ایران آماده است"
		if portChangeNote != "" {
			res.Message += "؛ " + portChangeNote
		}
	}
	if xuiNote != "" && tunnel.XUIManaged(t) {
		res.Message += "؛ " + xuiNote
	}
	s.saveTunnelStatus(t.ID, model.StatusRunning, res.Message, pickLatency(hubSt.LatencyMS, nodeSt.LatencyMS), hubSt.RXBytes, hubSt.TXBytes)
	return res
}

func (s *Server) stopTunnelLocked(ctx context.Context, t model.Tunnel, node model.Node) []string {
	var warnings []string
	settings := s.store.Settings()
	s.mgr.SetSettings(settings)
	in := s.applyInputFor(t, node)
	if err := s.mgr.Stop(ctx, in); err != nil {
		warnings = append(warnings, "سرور ایران: "+err.Error())
	}
	if node.ID != "" && node.AgentURL != "" {
		nctx, cancel := context.WithTimeout(ctx, 12*time.Second)
		if err := s.nc.Stop(nctx, node, t.ID); err != nil {
			warnings = append(warnings, "سرور خارج («"+node.Name+"»): "+err.Error())
		}
		cancel()
	}
	s.saveTunnelStatus(t.ID, model.StatusStopped, "تونل متوقف شد", 0, 0, 0)
	return warnings
}

// refreshTunnelLocked probes the hub side locally and asks the node agent for
// its view, then persists the merged state. It never starts or stops tunnels.
func (s *Server) refreshTunnelLocked(ctx context.Context, t model.Tunnel, node model.Node) applyResult {
	res := s.evaluateTunnelLocked(ctx, t, node, nil, "")
	if res.state != "" {
		s.saveTunnelStatus(t.ID, res.state, res.Message, res.latency, res.rxBytes, res.txBytes)
	}
	return res
}

// evaluateTunnelLocked probes the hub side and merges the node view. When
// polled is non-nil the agent status gathered during the health pass is reused
// instead of making another network round-trip per tunnel. It never persists
// the result or starts/stops tunnels; the caller decides whether the new state
// should be saved (after failure hysteresis).
func (s *Server) evaluateTunnelLocked(ctx context.Context, t model.Tunnel, node model.Node, polled *model.AgentStatus, nodePollErr string) applyResult {
	res := applyResult{}
	settings := s.store.Settings()
	s.mgr.SetSettings(settings)
	in := s.applyInputFor(t, node)
	hubSt := s.mgr.Status(ctx, in)
	res.Hub = &hubSt

	var nodeSt *model.AgentTunnelStatus
	switch {
	case polled != nil:
		if ts, ok := polled.Tunnels[t.ID]; ok {
			tsCopy := ts
			nodeSt = &tsCopy
			res.Node = nodeSt
		}
	case nodePollErr != "":
		res.NodeError = nodePollErr
	case node.ID != "" && node.AgentURL != "":
		nctx, cancel := context.WithTimeout(ctx, 8*time.Second)
		ast, _, err := s.nc.Status(nctx, node)
		cancel()
		if err != nil {
			res.NodeError = err.Error()
		} else if ts, ok := ast.Tunnels[t.ID]; ok {
			tsCopy := ts
			nodeSt = &tsCopy
			res.Node = nodeSt
		}
	default:
		res.NodeError = "سرور خارجی برای این تونل تنظیم نشده است"
	}

	state := model.StatusRunning
	var msg string
	switch {
	case hubSt.State != model.StatusRunning && hubSt.State != model.StatusDegraded:
		state = hubSt.State
		if state == "" {
			state = model.StatusStopped
		}
		msg = "سرور ایران: " + firstNonEmptyStr(hubSt.Message, "وضعیت نامشخص")
		if nodeSt != nil && nodeSt.Active {
			msg += " (سرور خارج فعال است)"
		}
	case res.NodeError != "":
		state = model.StatusDegraded
		msg = "سرور ایران: " + firstNonEmptyStr(hubSt.Message, "فعال") + "؛ ارتباط با عامل سرور خارج برقرار نشد: " + res.NodeError
	case nodeSt == nil:
		state = model.StatusDegraded
		msg = "سرور ایران: " + firstNonEmptyStr(hubSt.Message, "فعال") + "؛ تونل روی سرور خارج اعمال نشده است"
	case !nodeSt.Active:
		state = nodeSt.Status
		if state != model.StatusError && state != model.StatusStopped {
			state = model.StatusDegraded
		}
		msg = "سرور خارج: " + firstNonEmptyStr(nodeSt.Message, firstNonEmptyStr(nodeSt.Status, "غیرفعال"))
	case nodeSt.Status != "" && nodeSt.Status != model.StatusRunning:
		// The backup engine process may still be running while its end-to-end
		// checks (FRP public/listener, target service, managed inbound, ...)
		// report a problem. Propagate that degraded state instead of treating
		// the tunnel as fully active just because Active stayed true.
		state = nodeSt.Status
		if state != model.StatusError && state != model.StatusStopped {
			state = model.StatusDegraded
		}
		msg = "سرور خارج: " + firstNonEmptyStr(nodeSt.Message, nodeSt.Status)
	case tunnel.DirectDownload(t) && nodeSt.TargetPort > 0 && nodeSt.TargetPort != t.TargetPort:
		state = model.StatusDegraded
		msg = fmt.Sprintf("پورت مؤثر Xray روی سرور خارج (%d) با پورت ذخیره‌شدهٔ تونل (%d) متفاوت است؛ تونل را دوباره اعمال کنید تا لینک‌ها و رله به‌روزرسانی شوند", nodeSt.TargetPort, t.TargetPort)
	case hubSt.State == model.StatusDegraded:
		state = model.StatusDegraded
		msg = "سرور ایران: " + hubSt.Message + "؛ سرور خارج فعال است"
	default:
		state = model.StatusRunning
		msg = "هر دو طرف فعال هستند"
		if strings.Contains(hubSt.Message, "Direct Download") {
			msg = hubSt.Message + "؛ سرور خارج فعال است"
		}
	}
	res.OK = state == model.StatusRunning
	res.Message = msg
	if !res.OK {
		res.Error = msg
	}
	lat := hubSt.LatencyMS
	if nodeSt != nil {
		lat = pickLatency(lat, nodeSt.LatencyMS)
	}
	// Hub-side GRE counters only: RX is the download returning from the
	// foreign node and TX is the upload heading out.
	res.state = state
	res.latency = lat
	res.rxBytes = hubSt.RXBytes
	res.txBytes = hubSt.TXBytes
	return res
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
