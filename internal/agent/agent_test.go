package agent

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/store"
	"speedvpntunell/internal/system"
	"speedvpntunell/internal/tunnel"
)

const testAgentToken = "agent-test-token-0123456789"

func newTestAgent(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	err = st.UpdateSettings(func(sp *model.Settings) error {
		sp.Role = model.RoleNode
		sp.NodeID = "node_abc123"
		sp.NodeName = "DE-1"
		sp.PublicIP = "198.51.100.20"
		sp.AgentToken = testAgentToken
		sp.AgentListen = "0.0.0.0:8443"
		sp.DryRun = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	env := tunnel.Env{
		DataDir:  st.Dir(),
		Role:     model.RoleNode,
		Settings: st.Settings(),
		Runner:   &system.ExecRunner{Dry: true},
		DryRun:   true,
		Now:      time.Now,
	}
	ag := New(st, tunnel.NewManager(env))
	ts := httptest.NewServer(ag.Handler())
	t.Cleanup(ts.Close)
	return ts, st
}

func agentReq(t *testing.T, ts *httptest.Server, method, path, token string, body any) (int, map[string]any) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, ts.URL+path, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

func applyReq(t model.Tunnel) model.ApplyRequest {
	proto := t.Protocol
	if proto == "" {
		proto = "tcp"
	}
	return model.ApplyRequest{
		Tunnel:       t,
		HubPublicIP:  "203.0.113.10",
		HubGreIP:     "10.210.0.1",
		NodePublicIP: "198.51.100.20",
		NodeGreIP:    "10.210.0.2",
	}
}

func TestAgentAuthAndStatus(t *testing.T) {
	ts, _ := newTestAgent(t)

	if code, _ := agentReq(t, ts, http.MethodGet, "/agent/v1/health", "", nil); code != http.StatusOK {
		t.Fatalf("health: %d", code)
	}
	if code, _ := agentReq(t, ts, http.MethodGet, "/agent/v1/status", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("status without token: %d", code)
	}
	if code, _ := agentReq(t, ts, http.MethodGet, "/agent/v1/status", "wrong-token", nil); code != http.StatusUnauthorized {
		t.Fatalf("status with wrong token: %d", code)
	}
	code, out := agentReq(t, ts, http.MethodGet, "/agent/v1/status", testAgentToken, nil)
	if code != http.StatusOK {
		t.Fatalf("status: %d %+v", code, out)
	}
	if out["node_id"] != "node_abc123" || out["node_name"] != "DE-1" {
		t.Fatalf("unexpected status payload: %+v", out)
	}
	tuns, ok := out["tunnels"].(map[string]any)
	if !ok || len(tuns) != 0 {
		t.Fatalf("expected empty tunnels map, got %+v", out["tunnels"])
	}
	if code, _ := agentReq(t, ts, http.MethodPost, "/agent/v1/tunnels/apply", "", applyReq(model.Tunnel{ID: "tun_x", Engine: "xray"})); code != http.StatusUnauthorized {
		t.Fatalf("apply without token: %d", code)
	}
}

func TestAgentApplyAllEngines(t *testing.T) {
	ts, st := newTestAgent(t)

	xrayTun := model.Tunnel{
		ID: "tun_xray1", Name: "Xray", Engine: model.EngineXray, Protocol: "tcp",
		Enabled: true, PublicPort: 9443, TargetPort: 10443,
		GreLocalIP: "10.210.0.1", GreRemoteIP: "10.210.0.2",
		EngineConfig: map[string]any{
			"uuid": "11111111-2222-3333-4444-555555555555", "private_key": "cHJpdmF0ZQ", "public_key": "cHVibGlj",
			"short_id": "abcd1234", "server_name": "www.cloudflare.com", "flow": "xtls-rprx-vision",
		},
	}
	// Xray and gre-link leave ControlPort at zero and must still be accepted.
	code, out := agentReq(t, ts, http.MethodPost, "/agent/v1/tunnels/apply", testAgentToken, applyReq(xrayTun))
	if code != http.StatusOK {
		t.Fatalf("xray apply: %d %+v", code, out)
	}
	status := out["status"].(map[string]any)
	if status["active"] != true || status["status"] != model.StatusRunning {
		t.Fatalf("xray status: %+v", status)
	}

	linkTun := model.Tunnel{
		ID: "tun_link1", Name: "Link", Engine: model.EngineGRELink, Protocol: "tcp",
		Enabled: true, PublicPort: 9444, TargetPort: 80, TargetHost: "10.210.0.2",
	}
	code, out = agentReq(t, ts, http.MethodPost, "/agent/v1/tunnels/apply", testAgentToken, applyReq(linkTun))
	if code != http.StatusOK {
		t.Fatalf("gre-link apply: %d %+v", code, out)
	}

	frpTun := model.Tunnel{
		ID: "tun_frp1", Name: "SSH", Engine: model.EngineGREFRP, Protocol: "tcp",
		Enabled: true, PublicPort: 2022, ControlPort: 7100, TargetPort: 22,
		Secret: "0123456789abcdef0123456789abcdef",
	}
	code, out = agentReq(t, ts, http.MethodPost, "/agent/v1/tunnels/apply", testAgentToken, applyReq(frpTun))
	if code != http.StatusOK {
		t.Fatalf("gre-frp apply: %d %+v", code, out)
	}

	bhTun := model.Tunnel{
		ID: "tun_bh1", Name: "BH", Engine: model.EngineBackhaul, Protocol: "tcp",
		Enabled: true, PublicPort: 2023, ControlPort: 7101, TargetPort: 8080,
		Secret: "0123456789abcdef0123456789abcdef", EngineConfig: map[string]any{"transport": "wss"},
	}
	code, out = agentReq(t, ts, http.MethodPost, "/agent/v1/tunnels/apply", testAgentToken, applyReq(bhTun))
	if code != http.StatusOK {
		t.Fatalf("backhaul apply: %d %+v", code, out)
	}

	// Validation errors are reported, never a 500.
	bad := frpTun
	bad.ID = "tun_bad1"
	bad.ControlPort = 0
	if code, _ := agentReq(t, ts, http.MethodPost, "/agent/v1/tunnels/apply", testAgentToken, applyReq(bad)); code != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing control port, got %d", code)
	}
	if code, _ := agentReq(t, ts, http.MethodPost, "/agent/v1/tunnels/apply", testAgentToken, map[string]any{}); code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty apply, got %d", code)
	}
	if code, _ := agentReq(t, ts, http.MethodPost, "/agent/v1/tunnels/apply", testAgentToken, applyReq(model.Tunnel{ID: "bad/id", Engine: "xray", PublicPort: 1, TargetPort: 1})); code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid tunnel id, got %d", code)
	}

	// Status lists all four applied tunnels as active.
	code, out = agentReq(t, ts, http.MethodGet, "/agent/v1/status", testAgentToken, nil)
	if code != http.StatusOK {
		t.Fatalf("status: %d", code)
	}
	tuns := out["tunnels"].(map[string]any)
	if len(tuns) != 4 {
		t.Fatalf("expected 4 applied tunnels, got %d: %+v", len(tuns), tuns)
	}
	for id, raw := range tuns {
		ts := raw.(map[string]any)
		if ts["active"] != true || ts["status"] != model.StatusRunning {
			t.Errorf("tunnel %s not running: %+v", id, ts)
		}
	}

	// Persisted for resume after restart.
	if got := len(st.AppliedTunnels()); got != 4 {
		t.Fatalf("expected 4 persisted applied tunnels, got %d", got)
	}

	// Deleting removes it from the applied list and is idempotent.
	if code, _ := agentReq(t, ts, http.MethodDelete, "/agent/v1/tunnels/tun_frp1", testAgentToken, nil); code != http.StatusOK {
		t.Fatalf("delete: %d", code)
	}
	if code, _ := agentReq(t, ts, http.MethodDelete, "/agent/v1/tunnels/tun_frp1", testAgentToken, nil); code != http.StatusOK {
		t.Fatalf("second delete: %d", code)
	}
	if len(st.AppliedTunnels()) != 3 {
		t.Fatalf("expected 3 applied tunnels after delete, got %d", len(st.AppliedTunnels()))
	}
	if code, _ := agentReq(t, ts, http.MethodDelete, "/agent/v1/tunnels/bad%20id", testAgentToken, nil); code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid delete id, got %d", code)
	}

	// The agent stores applied tunnels separately from hub-managed tunnels.
	if _, ok := st.Tunnel("tun_xray1"); ok {
		t.Fatal("applied tunnel must not be stored in the hub tunnel list")
	}
}

func TestAgentDirectDownloadSkipsBusyTargetPort(t *testing.T) {
	ts, st := newTestAgent(t)

	// Simulate another service (for example a 3x-ui inbound) already listening
	// on the configured Direct Download port.
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatalf("occupy target port: %v", err)
	}
	defer ln.Close()
	busyPort := ln.Addr().(*net.TCPAddr).Port

	direct := model.Tunnel{
		ID: "tun_direct1", Name: "Direct", Engine: model.EngineXray, Protocol: "tcp",
		Enabled: true, PublicPort: 16953, TargetPort: busyPort,
		GreLocalIP: "10.210.24.1", GreRemoteIP: "10.210.24.2",
		EngineConfig: map[string]any{
			"uuid": "11111111-2222-3333-4444-555555555555", "private_key": "cHJpdmF0ZQ", "public_key": "cHVibGlj",
			"short_id": "abcd1234", "server_name": "www.cloudflare.com", "flow": "xtls-rprx-vision",
			"direct_download": true,
		},
	}
	code, out := agentReq(t, ts, http.MethodPost, "/agent/v1/tunnels/apply", testAgentToken, applyReq(direct))
	if code != http.StatusOK {
		t.Fatalf("direct apply: %d %+v", code, out)
	}
	status := out["status"].(map[string]any)
	gotPort := int(status["target_port"].(float64))
	if gotPort == busyPort || gotPort < 1 || gotPort > 65535 {
		t.Fatalf("agent did not move Direct Download off busy port %d: %+v", busyPort, status)
	}
	if status["active"] != true || status["status"] != model.StatusRunning {
		t.Fatalf("direct tunnel not active after port move: %+v", status)
	}
	for _, stored := range st.AppliedTunnels() {
		if stored.ID == direct.ID && stored.TargetPort != gotPort {
			t.Fatalf("stored applied tunnel target_port = %d, want %d", stored.TargetPort, gotPort)
		}
	}
	// Status polling must expose the same effective port to the hub.
	code, out = agentReq(t, ts, http.MethodGet, "/agent/v1/status", testAgentToken, nil)
	if code != http.StatusOK {
		t.Fatalf("status: %d", code)
	}
	tunStatus := out["tunnels"].(map[string]any)[direct.ID].(map[string]any)
	if int(tunStatus["target_port"].(float64)) != gotPort {
		t.Fatalf("status target_port = %v, want %d", tunStatus["target_port"], gotPort)
	}
}

func TestAgentPathTest(t *testing.T) {
	ts, _ := newTestAgent(t)
	if code, _ := agentReq(t, ts, http.MethodPost, "/agent/v1/path-test", testAgentToken, map[string]any{"target": "bad host", "port": 80, "count": 1}); code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid target, got %d", code)
	}
	if code, _ := agentReq(t, ts, http.MethodPost, "/agent/v1/path-test", testAgentToken, map[string]any{"target": "127.0.0.1", "port": 0, "count": 1}); code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid port, got %d", code)
	}
	code, out := agentReq(t, ts, http.MethodPost, "/agent/v1/path-test", testAgentToken, map[string]any{"target": "127.0.0.1", "port": 1, "count": 2})
	if code != http.StatusOK {
		t.Fatalf("path test: %d %+v", code, out)
	}
	if out["target"] != "127.0.0.1:1" || out["reachable"] != false {
		t.Fatalf("unexpected path test response: %+v", out)
	}
}
