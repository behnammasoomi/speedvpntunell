package agent

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/probe"
	"speedvpntunell/internal/store"
	"speedvpntunell/internal/system"
	"speedvpntunell/internal/tunnel"
	"speedvpntunell/internal/validate"
	"speedvpntunell/internal/version"
)

// Agent is the lightweight HTTP service running on foreign nodes.
type Agent struct {
	store     *store.Store
	mgr       *tunnel.Manager
	collector *system.Collector
	started   time.Time
}

func New(st *store.Store, mgr *tunnel.Manager) *Agent {
	return &Agent{store: st, mgr: mgr, collector: system.NewCollector(), started: time.Now()}
}

// Handler returns the authenticated agent HTTP API.
func (a *Agent) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /agent/v1/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "service": version.BinaryName, "version": version.Version})
	})
	mux.HandleFunc("GET /agent/v1/status", a.auth(a.handleStatus))
	mux.HandleFunc("POST /agent/v1/tunnels/apply", a.auth(a.handleApply))
	mux.HandleFunc("DELETE /agent/v1/tunnels/{id}", a.auth(a.handleDelete))
	mux.HandleFunc("POST /agent/v1/path-test", a.auth(a.handlePathTest))
	return mux
}

func (a *Agent) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		want := a.store.Settings().AgentToken
		got := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if want == "" || len(got) != len(want) || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			writeErr(w, http.StatusUnauthorized, "توکن عامل نود نامعتبر است")
			return
		}
		next(w, r)
	}
}

func (a *Agent) handleStatus(w http.ResponseWriter, r *http.Request) {
	settings := a.store.Settings()
	status := model.AgentStatus{
		NodeID:   settings.NodeID,
		NodeName: settings.NodeName,
		Version:  version.Version,
		Time:     time.Now().UTC(),
		Metrics:  a.collector.Collect(),
		Tunnels:  map[string]model.AgentTunnelStatus{},
	}
	// The status endpoint is polled by the hub on every health pass. Run the
	// reachability probes and every tunnel status check concurrently so one
	// slow GRE/FRP control port cannot multiply latency across all tunnels and
	// make the agent look offline.
	var hubReachable bool
	var hubLatencyMS float64
	var mu sync.Mutex
	var wg sync.WaitGroup

	if host, port, ok := splitHostPortFromURL(settings.HubAgentURL); ok {
		wg.Add(1)
		go func() {
			defer wg.Done()
			start := time.Now()
			if c, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 900*time.Millisecond); err == nil {
				hubReachable = true
				hubLatencyMS = float64(time.Since(start).Microseconds()) / 1000.0
				_ = c.Close()
			}
		}()
	}
	for _, t := range a.store.AppliedTunnels() {
		t := t
		wg.Add(1)
		go func() {
			defer wg.Done()
			in := a.applyInput(t)
			cctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			defer cancel()
			st := a.mgr.Status(cctx, in)
			entry := model.AgentTunnelStatus{
				ID: t.ID, Engine: t.Engine, Active: st.Active, Status: st.State,
				Message: st.Message, TargetPort: t.TargetPort, LatencyMS: st.LatencyMS,
				RXBytes: st.RXBytes, TXBytes: st.TXBytes, UpdatedAt: st.CheckedAt,
			}
			mu.Lock()
			status.Tunnels[t.ID] = entry
			mu.Unlock()
		}()
	}
	wg.Wait()
	status.HubReachable = hubReachable
	status.HubLatencyMS = hubLatencyMS
	writeJSON(w, http.StatusOK, status)
}

func (a *Agent) applyInput(t model.Tunnel) tunnel.ApplyInput {
	s := a.store.Settings()
	hubPub := t.HubPublicIP
	if hubPub == "" {
		hubPub = hostFromURL(s.HubAgentURL)
	}
	return tunnel.ApplyInput{
		Tunnel:       t,
		HubPublicIP:  hubPub,
		NodePublicIP: s.PublicIP,
		HubGreIP:     t.GreLocalIP,
		NodeGreIP:    t.GreRemoteIP,
	}
}

func (a *Agent) handleApply(w http.ResponseWriter, r *http.Request) {
	var req model.ApplyRequest
	if err := decodeJSON(r, &req, 1<<20); err != nil {
		writeErr(w, http.StatusBadRequest, "بدنه درخواست نامعتبر است: "+err.Error())
		return
	}
	t := req.Tunnel
	if t.ID == "" || t.Engine == "" {
		writeErr(w, http.StatusBadRequest, "شناسه یا موتور تونل مشخص نیست")
		return
	}
	if !validID(t.ID) {
		writeErr(w, http.StatusBadRequest, "شناسه تونل نامعتبر است")
		return
	}
	// ControlPort is only meaningful for the engines that run a control channel
	// (gre-frp and backhaul); xray and gre-link leave it at zero.
	if validate.Port(t.PublicPort) != nil || validate.Port(t.TargetPort) != nil {
		writeErr(w, http.StatusBadRequest, "پورت‌های تونل نامعتبر هستند")
		return
	}
	if (t.Engine == model.EngineGREFRP || t.Engine == model.EngineBackhaul) && validate.Port(t.ControlPort) != nil {
		writeErr(w, http.StatusBadRequest, "پورت کنترل تونل نامعتبر است")
		return
	}
	if t.Protocol == "" {
		t.Protocol = "tcp"
	}
	if t.HubPublicIP == "" {
		t.HubPublicIP = req.HubPublicIP
	}
	t.GreLocalIP = firstNonEmpty(req.HubGreIP, t.GreLocalIP)
	t.GreRemoteIP = firstNonEmpty(req.NodeGreIP, t.GreRemoteIP)
	if t.EngineConfig == nil {
		t.EngineConfig = map[string]any{}
	}

	t, st, err := a.applyTunnel(r.Context(), t, req.NodePublicIP)
	resp := model.AgentTunnelStatus{
		ID: t.ID, Engine: t.Engine, Active: st.Active, Status: st.State,
		Message: st.Message, TargetPort: t.TargetPort, LatencyMS: st.LatencyMS,
		RXBytes: st.RXBytes, TXBytes: st.TXBytes, UpdatedAt: st.CheckedAt,
	}
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error(), "status": resp})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": resp})
}

// applyTunnel applies one tunnel on the node. Direct Download Xray binds a
// public port on the foreign server; when another service already owns that
// port (for example a separate 3x-ui inbound), a free port is selected
// automatically and reported back to the hub through TargetPort so the hub
// can update its relay target and client links.
func (a *Agent) applyTunnel(ctx context.Context, t model.Tunnel, nodePublicIP string) (model.Tunnel, tunnel.Status, error) {
	t.TargetPort = a.resolveDirectPort(ctx, t)
	in := tunnel.ApplyInput{
		Tunnel:       t,
		HubPublicIP:  firstNonEmpty(t.HubPublicIP, hostFromURL(a.store.Settings().HubAgentURL)),
		NodePublicIP: firstNonEmpty(nodePublicIP, a.store.Settings().PublicIP),
		HubGreIP:     t.GreLocalIP,
		NodeGreIP:    t.GreRemoteIP,
	}
	st, err := a.mgr.Apply(ctx, in)
	t.Status = st.State
	t.StatusMessage = st.Message
	t.LastCheck = time.Now().UTC()
	_ = a.store.UpsertAppliedTunnel(t)
	return t, st, err
}

// resolveDirectPort keeps the requested Direct Download port when it is free
// (and not reserved for another tunnel or the agent), otherwise replaces it
// with a free fallback port. The node's own previous Xray process is stopped
// before re-checking so a normal restart is not mistaken for a conflict.
func (a *Agent) resolveDirectPort(ctx context.Context, t model.Tunnel) int {
	// A 3x-ui managed inbound is supposed to own <target_port>; it must not be
	// mistaken for a conflicting service and moved to another port.
	if !tunnel.DirectDownload(t) || tunnel.XUIManaged(t) {
		return t.TargetPort
	}
	excluded := a.excludedNodePorts(t.ID)
	usable := func(port int) bool {
		return port >= 1 && port <= 65535 && !excluded[port] && tunnel.PortIsFree(port)
	}
	if usable(t.TargetPort) {
		return t.TargetPort
	}
	if old, ok := findTunnel(a.store.AppliedTunnels(), t.ID); ok {
		_ = a.mgr.Stop(ctx, a.applyInput(old))
	}
	if usable(t.TargetPort) {
		return t.TargetPort
	}
	if port, ok := tunnel.ChooseDirectDownloadPort(t.TargetPort, excluded); ok {
		return port
	}
	return t.TargetPort
}

// excludedNodePorts lists ports on the foreign server that a new Direct
// Download Xray listener must not take: the node agent port and the ports of
// every other applied tunnel.
func (a *Agent) excludedNodePorts(currentID string) map[int]bool {
	ex := map[int]bool{}
	settings := a.store.Settings()
	if settings.AgentPort > 0 {
		ex[settings.AgentPort] = true
	}
	if p := listenPort(settings.AgentListen); p > 0 {
		ex[p] = true
	}
	for _, o := range a.store.AppliedTunnels() {
		if o.ID == currentID {
			continue
		}
		if o.TargetPort > 0 {
			ex[o.TargetPort] = true
		}
		if o.ControlPort > 0 {
			ex[o.ControlPort] = true
		}
	}
	return ex
}

func listenPort(addr string) int {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return 0
	}
	if i := strings.LastIndex(addr, ":"); i >= 0 {
		if p, err := strconv.Atoi(addr[i+1:]); err == nil {
			return p
		}
	}
	return 0
}

func (a *Agent) handleDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" || !validID(id) {
		writeErr(w, http.StatusBadRequest, "شناسه تونل نامعتبر است")
		return
	}
	t, ok := findTunnel(a.store.AppliedTunnels(), id)
	if ok {
		_ = a.mgr.Stop(r.Context(), a.applyInput(t))
	}
	a.store.DeleteAppliedTunnel(id)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *Agent) handlePathTest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target string `json:"target"`
		Port   int    `json:"port"`
		Count  int    `json:"count"`
	}
	if err := decodeJSON(r, &req, 1<<16); err != nil {
		writeErr(w, http.StatusBadRequest, "درخواست نامعتبر است")
		return
	}
	if validate.Host(req.Target) != nil || validate.Port(req.Port) != nil {
		writeErr(w, http.StatusBadRequest, "آدرس یا پورت مقصد نامعتبر است")
		return
	}
	res := probe.TCP(r.Context(), req.Target, req.Port, req.Count, 1500*time.Millisecond)
	writeJSON(w, http.StatusOK, res)
}

// Resume re-applies enabled tunnels persisted on the node after a restart.
func (a *Agent) Resume(ctx context.Context) {
	for _, t := range a.store.AppliedTunnels() {
		if !t.Enabled {
			continue
		}
		_, _, _ = a.applyTunnel(ctx, t, "")
	}
}

func splitHostPortFromURL(raw string) (string, int, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return "", 0, false
	}
	host := u.Hostname()
	port := 80
	if u.Scheme == "https" {
		port = 443
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.Atoi(p); err == nil {
			port = n
		}
	}
	if host == "" {
		return "", 0, false
	}
	return host, port, true
}

func hostFromURL(raw string) string {
	host, _, _ := splitHostPortFromURL(raw)
	return host
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func findTunnel(list []model.Tunnel, id string) (model.Tunnel, bool) {
	for _, t := range list {
		if t.ID == id {
			return t, true
		}
	}
	return model.Tunnel{}, false
}

func validID(id string) bool {
	if len(id) < 3 || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') && r != '_' && r != '-' {
			return false
		}
	}
	return true
}

func decodeJSON(r *http.Request, dst any, maxBytes int64) error {
	if r.Body == nil {
		return errors.New("empty body")
	}
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBytes))
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"error": msg})
}
