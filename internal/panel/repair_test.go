package panel

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/tunnel"
)

func TestPlanGREKeyFixes(t *testing.T) {
	sameNode := func(a, b model.Tunnel) bool { return a.NodeID == b.NodeID }
	tunnels := []model.Tunnel{
		{ID: "t1", NodeID: "n1", GreKey: 0},
		{ID: "t2", NodeID: "n1", GreKey: 1},
		{ID: "t3", NodeID: "n1", GreKey: 1}, // duplicate
		{ID: "t4", NodeID: "n2", GreKey: 0}, // alone on its server: stays 0
		{ID: "t5", NodeID: "n2", GreKey: 4},
	}
	fixes := planGREKeyFixes(tunnels, sameNode)
	if got := fixes["t1"]; got != 2 {
		t.Errorf("t1 (key 0 beside keyed tunnel) = %d, want 2", got)
	}
	if got := fixes["t2"]; got != 0 {
		t.Errorf("t2 unique key 1 should stay unchanged, fix = %d", got)
	}
	if got := fixes["t3"]; got != 3 {
		t.Errorf("t3 duplicate key 1 = %d, want 3", got)
	}
	if got, ok := fixes["t4"]; !ok || got != 1 {
		t.Errorf("t4 key 0 beside key 4 = %d (fixed %v), want 1", got, ok)
	}
	if _, ok := fixes["t5"]; ok {
		t.Errorf("t5 unique key 4 should not be changed")
	}
}

func TestPlanGREKeyFixesAllZero(t *testing.T) {
	same := func(a, b model.Tunnel) bool { return a.NodeID == b.NodeID }
	fixes := planGREKeyFixes([]model.Tunnel{
		{ID: "a", NodeID: "n", GreKey: 0},
		{ID: "b", NodeID: "n", GreKey: 0},
	}, same)
	if fixes["a"] != 1 || fixes["b"] != 2 {
		t.Fatalf("all-zero group fixes = %+v, want a=1 b=2", fixes)
	}
	single := planGREKeyFixes([]model.Tunnel{{ID: "solo", NodeID: "n", GreKey: 0}}, same)
	if _, ok := single["solo"]; ok {
		t.Fatalf("single legacy key-0 tunnel cannot collide and should be left unchanged: %+v", single)
	}
}

func TestPlanGREIPFixes(t *testing.T) {
	tunnels := []model.Tunnel{
		{ID: "a", Engine: model.EngineGREFRP, GreLocalIP: "10.210.0.1", GreRemoteIP: "10.210.0.2"},
		{ID: "b", Engine: model.EngineXray, GreLocalIP: "10.210.0.1", GreRemoteIP: "10.210.0.2"}, // duplicate /30
		{ID: "c", Engine: model.EngineBackhaul, GreLocalIP: "bad", GreRemoteIP: "bad"},           // invalid
		{ID: "d", Engine: "sarab", GreLocalIP: "", GreRemoteIP: ""},                              // no GRE engine
	}
	fixes := planGREIPFixes(tunnels, tunnelRequiresGRE)
	if _, ok := fixes["a"]; ok {
		t.Errorf("first valid /30 should be kept")
	}
	if pair, ok := fixes["b"]; !ok || pair[0] == "10.210.0.1" || pair[1] == "10.210.0.2" {
		t.Errorf("duplicate /30 should get a new pair, got %v %v", pair, ok)
	}
	if pair, ok := fixes["c"]; !ok {
		t.Errorf("invalid GRE pair should be repaired")
	} else if err := validateGrePair(pair[0], pair[1]); err != nil {
		t.Errorf("repaired pair invalid: %v (%v)", pair, err)
	}
	if _, ok := fixes["d"]; ok {
		t.Errorf("non-GRE engine should not be touched")
	}
}

func TestRepairReappliesEnabledTunnel(t *testing.T) {
	agent := newFakeNodeAgent(t)
	srv, _, tunnels := newHealthFixture(t, agent, 1)

	job := repairJob{ID: "rep", Running: true, StartedAt: time.Now().UTC()}
	srv.opMu.Lock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	srv.repairTunnelsLocked(ctx, &job)
	cancel()
	srv.opMu.Unlock()
	recountRepair(&job)

	if job.RemainingCount != 0 {
		t.Fatalf("repair left %d remaining issues: %+v", job.RemainingCount, job.Issues)
	}
	if len(job.Outcomes) != 1 || !job.Outcomes[0].OK {
		t.Fatalf("repair outcomes = %+v, want one successful outcome", job.Outcomes)
	}
	if got := storedTunnel(t, srv, tunnels[0].ID); got.Status != model.StatusRunning {
		t.Fatalf("tunnel after repair status = %q, want running", got.Status)
	}
}

func TestRepairSkipsHealthyTunnelWithoutReapply(t *testing.T) {
	agent := newFakeNodeAgent(t)
	srv, _, tunnels := newHealthFixture(t, agent, 1)
	agent.resetCounts()
	before := storedTunnel(t, srv, tunnels[0].ID)

	job := repairJob{ID: "rep", Running: true, StartedAt: time.Now().UTC()}
	srv.opMu.Lock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	srv.repairTunnelsLocked(ctx, &job)
	cancel()
	srv.opMu.Unlock()
	recountRepair(&job)

	if job.RemainingCount != 0 {
		t.Fatalf("healthy repair left issues: %+v", job.Issues)
	}
	statusCalls, applyCalls := agent.counts()
	if statusCalls == 0 {
		t.Fatal("repair did not diagnose the healthy tunnel")
	}
	if applyCalls != 0 {
		t.Fatalf("repair re-applied a healthy tunnel (%d apply calls); it must leave it untouched", applyCalls)
	}
	if len(job.Outcomes) != 1 || !job.Outcomes[0].OK || !strings.Contains(job.Outcomes[0].Message, "سالم") {
		t.Fatalf("unexpected healthy tunnel outcome: %+v", job.Outcomes)
	}
	after := storedTunnel(t, srv, tunnels[0].ID)
	if after.PublicPort != before.PublicPort || after.TargetPort != before.TargetPort ||
		after.Status != model.StatusRunning {
		t.Fatalf("healthy tunnel changed during repair: before=%+v after=%+v", before, after)
	}
}

func TestRepairMovesOccupiedPublicPort(t *testing.T) {
	// Occupy the tunnel's configured public port with an "old service" such as
	// a leftover Xray/x-ui listener, then make sure repair moves the tunnel to
	// a free port and reports the change instead of failing every apply.
	ln, err := net.Listen("tcp", "0.0.0.0:20000")
	if err != nil {
		t.Skipf("cannot bind test port 20000: %v", err)
	}
	defer ln.Close()

	agent := newFakeNodeAgent(t)
	srv, _, tunnels := newHealthFixture(t, agent, 1)
	origPort := tunnels[0].PublicPort
	// The tunnel is broken (for example its old relay failed to bind the
	// occupied port), so repair must stop it, detect the conflict and move it.
	agent.markTunnel(tunnels[0].ID, model.StatusStopped, false)

	job := repairJob{ID: "rep", Running: true, StartedAt: time.Now().UTC()}
	srv.opMu.Lock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	srv.repairTunnelsLocked(ctx, &job)
	cancel()
	srv.opMu.Unlock()
	recountRepair(&job)

	if job.RemainingCount != 0 {
		t.Fatalf("repair left %d remaining issues: %+v", job.RemainingCount, job.Issues)
	}
	got := storedTunnel(t, srv, tunnels[0].ID)
	if got.PublicPort == origPort {
		t.Fatalf("occupied public port %d was not moved", origPort)
	}
	found := false
	for _, is := range job.Issues {
		if is.Fixed && strings.Contains(is.Message, "پورت عمومی") && strings.Contains(is.Message, "اشغال") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected a fixed occupied public port issue, got %+v", job.Issues)
	}
	if got.Status != model.StatusRunning {
		t.Fatalf("tunnel status after repair = %q, want running", got.Status)
	}
}

func TestPanelTunnelRepairEndpointHealsLegacyGREKeys(t *testing.T) {
	p := newTestPanel(t, true)
	expectStatus(t, "login", p.login(testAdminUser, testAdminPass, ""), http.StatusOK)

	resp := p.request(http.MethodPost, "/panel/api/nodes", map[string]any{
		"name": "Germany", "public_ip": "198.51.100.20", "agent_url": "https://127.0.0.1:1",
	})
	expectStatus(t, "create node", resp, http.StatusCreated)
	nodeID := resp.obj(t)["node"].(map[string]any)["id"].(string)

	create := func(name string, port int) string {
		t.Helper()
		resp := p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
			"name": name, "node_id": nodeID, "engine": "gre-frp", "protocol": "tcp",
			"public_port": port, "target_port": 25435, "enabled": false, "auto_start": false,
		})
		expectStatus(t, "create "+name, resp, http.StatusCreated)
		return resp.obj(t)["tunnel"].(map[string]any)["id"].(string)
	}
	t1 := create("speed 2", 25433)
	t2 := create("speed 5", 25435)

	// Seed the broken legacy state from the screenshots: one tunnel with key 0
	// and a sibling with key 1 on the same foreign server.
	if _, ok := p.store.UpdateTunnel(t1, func(tun *model.Tunnel) { tun.GreKey = 0 }); !ok {
		t.Fatal("seed t1 key 0")
	}
	if _, ok := p.store.UpdateTunnel(t2, func(tun *model.Tunnel) { tun.GreKey = 1 }); !ok {
		t.Fatal("seed t2 key 1")
	}

	// Start repair.
	resp = p.request(http.MethodPost, "/panel/api/tunnels/repair", map[string]any{})
	expectStatus(t, "start repair", resp, http.StatusOK)
	startObj := resp.obj(t)["repair"].(map[string]any)
	if startObj["id"] == nil || startObj["id"] == "" {
		t.Fatalf("repair start response missing job id: %+v", startObj)
	}

	// Poll until the background job finishes.
	deadline := time.Now().Add(8 * time.Second)
	var job map[string]any
	for {
		resp = p.request(http.MethodGet, "/panel/api/tunnels/repair", nil)
		expectStatus(t, "poll repair", resp, http.StatusOK)
		job, _ = resp.obj(t)["repair"].(map[string]any)
		if job != nil && job["running"] == false {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("repair job did not finish: %+v", job)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if job["fixed_count"].(float64) < 1 {
		t.Fatalf("expected at least one fixed issue, got %+v", job)
	}
	if job["remaining_count"].(float64) != 0 {
		t.Fatalf("disabled tunnels should leave no remaining issues: %+v", job)
	}
	issues, _ := job["issues"].([]any)
	if len(issues) == 0 {
		t.Fatalf("expected reported issue in repair job: %+v", job)
	}
	first := issues[0].(map[string]any)
	if first["fixed"] != true || !strings.Contains(first["message"].(string), "کلید GRE") {
		t.Fatalf("unexpected issue report: %+v", first)
	}

	t1Cur, _ := p.store.Tunnel(t1)
	t2Cur, _ := p.store.Tunnel(t2)
	if t1Cur.GreKey <= 0 || t2Cur.GreKey <= 0 || t1Cur.GreKey == t2Cur.GreKey {
		t.Fatalf("legacy GRE keys not healed: t1=%d t2=%d", t1Cur.GreKey, t2Cur.GreKey)
	}

	// The repair button and API path must be present in the served page module.
	code, body, _ := p.rawGet("/panel/static/page-tunnels.js", false)
	if code != http.StatusOK || !strings.Contains(body, `data-action="repair"`) || !strings.Contains(body, "/tunnels/repair") {
		t.Fatalf("page-tunnels.js missing repair UI (code %d)", code)
	}
}

func repairHTTPFixture(t *testing.T, xst *model.XUIInbound) (*testPanel, *fakeXUIPanel, *fakeNodeAgent, string, func(name string, port int, cfg map[string]any) (string, map[string]any), func(id string) (map[string]any, map[string]any)) {
	t.Helper()
	fake, xuiSrv := newFakeXUIPanel(t)
	if xst != nil {
		fake.nextID = xst.ID + 1
		fake.inbounds[xst.ID] = xst
	}
	agent := newFakeNodeAgent(t)
	p := newTestPanel(t, true)
	expectStatus(t, "login", p.login(testAdminUser, testAdminPass, ""), http.StatusOK)
	resp := p.request(http.MethodPost, "/panel/api/nodes", map[string]any{
		"name": "Germany", "public_ip": "198.51.100.20", "agent_url": agent.ts.URL,
	})
	expectStatus(t, "create node", resp, http.StatusCreated)
	nodeID := resp.obj(t)["node"].(map[string]any)["id"].(string)
	resp = p.request(http.MethodPut, "/panel/api/xui/settings", map[string]any{
		"url": xuiSrv.URL, "username": "admin", "password": "s3cret-pass",
		"enabled": true, "auto_create": true,
	})
	expectStatus(t, "enable xui", resp, http.StatusOK)
	createTunnel := func(name string, port int, cfg map[string]any) (string, map[string]any) {
		t.Helper()
		resp := p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
			"name": name, "node_id": nodeID, "engine": "xray", "protocol": "tcp",
			"target_port": port, "auto_start": false, "enabled": true, "engine_config": cfg,
		})
		expectStatus(t, "create "+name, resp, http.StatusCreated)
		tun := resp.obj(t)["tunnel"].(map[string]any)
		return tun["id"].(string), tun
	}
	applyTunnel := func(id string) (map[string]any, map[string]any) {
		t.Helper()
		resp := p.request(http.MethodPost, "/panel/api/tunnels/"+id+"/apply", nil)
		expectStatus(t, "apply "+id, resp, http.StatusOK)
		out := resp.obj(t)
		return out["apply"].(map[string]any), out["tunnel"].(map[string]any)
	}
	return p, fake, agent, nodeID, createTunnel, applyTunnel
}

func runRepairLocked(t *testing.T, p *testPanel) repairJob {
	t.Helper()
	job := repairJob{ID: "rep", Running: true, StartedAt: time.Now().UTC()}
	p.srv.opMu.Lock()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	p.srv.repairTunnelsLocked(ctx, &job)
	cancel()
	p.srv.opMu.Unlock()
	recountRepair(&job)
	return job
}

func TestRepairLeavesHealthyXUIAdoptedDirectDownloadTunnelUntouched(t *testing.T) {
	priv, pub, err := tunnel.GenerateX25519KeyPair()
	if err != nil {
		t.Fatal(err)
	}
	stream := fmt.Sprintf(`{"network":"xhttp","security":"reality","sockopt":{"customKeep":true},"xhttpSettings":{"host":"cdn.example.com","path":"/custom","mode":"auto","xPaddingBytes":"100-200"},"realitySettings":{"dest":"cdn.example.com:443","serverNames":["cdn.example.com"],"privateKey":%q,"shortIds":["abcd1234"],"settings":{"publicKey":%q,"fingerprint":"chrome","spiderX":"/custom-spider"}}}`, priv, pub)
	p, fake, agent, _, createTunnel, applyTunnel := repairHTTPFixture(t, &model.XUIInbound{
		ID: 1, Port: 10443, Protocol: "vless", Remark: "OperatorXHTTP", Tag: "manual-1", Listen: "0.0.0.0", Enable: true,
		Settings:       `{"clients":[{"id":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa","email":"owner@example.com","enable":true,"flow":""}],"decryption":"none","fallbacks":[]}`,
		StreamSettings: stream,
	})
	tunID, _ := createTunnel("healthy dd", 10443, map[string]any{
		"direct_download": true, "create_new_inbound": false,
	})
	applyRes, view := applyTunnel(tunID)
	if applyRes["ok"] != true {
		t.Fatalf("apply failed: %+v", applyRes)
	}
	fake.mu.Lock()
	createsBefore, updatesBefore := fake.creates, fake.updates
	inb1Before := fake.inbounds[1].StreamSettings
	settingsBefore := fake.inbounds[1].Settings
	fake.mu.Unlock()
	tunBefore := storedTunnel(t, p.srv, tunID)
	agent.resetCounts()

	job := runRepairLocked(t, p)

	if job.RemainingCount != 0 {
		t.Fatalf("healthy x-ui tunnel repair left issues: %+v", job.Issues)
	}
	if len(job.Outcomes) != 1 || !job.Outcomes[0].OK || !strings.Contains(job.Outcomes[0].Message, "سالم") {
		t.Fatalf("unexpected repair outcome: %+v", job.Outcomes)
	}
	_, applyCalls := agent.counts()
	if applyCalls != 0 {
		t.Fatalf("repair re-applied the healthy x-ui tunnel (%d apply calls)", applyCalls)
	}
	fake.mu.Lock()
	createsAfter, updatesAfter := fake.creates, fake.updates
	inb1After := fake.inbounds[1].StreamSettings
	settingsAfter := fake.inbounds[1].Settings
	fake.mu.Unlock()
	if createsAfter != createsBefore || updatesAfter != updatesBefore {
		t.Fatalf("repair rewrote x-ui inbounds: creates %d->%d updates %d->%d", createsBefore, createsAfter, updatesBefore, updatesAfter)
	}
	if inb1After != inb1Before || settingsAfter != settingsBefore {
		t.Fatal("repair changed the healthy adopted inbound's stream or clients")
	}
	tunAfter := storedTunnel(t, p.srv, tunID)
	if tunAfter.TargetPort != tunBefore.TargetPort || tunAfter.Status != model.StatusRunning {
		t.Fatalf("repair changed healthy tunnel: before=%+v after=%+v", tunBefore, tunAfter)
	}
	cfg := tunAfter.EngineConfig
	if id, _ := cfgInt64(cfg["xui_inbound_id"]); id != 1 || cfg["xui_inbound_adopted"] != true ||
		cfg["xui_inbound_selected"] != nil || view["xui_managed"] != true {
		t.Fatalf("healthy adopted tunnel binding changed: %+v", cfg)
	}
}

func TestRepairRecoversDeletedSelectedXUIInbound(t *testing.T) {
	p, fake, _, _, createTunnel, applyTunnel := repairHTTPFixture(t, nil)
	fake.nextID = 5
	// Select inbound #1 which does not exist in the panel (deleted by cleanup).
	tunID, _ := createTunnel("deleted selected", 23456, map[string]any{
		"direct_download": true, "inbound_id": 1,
	})
	before := storedTunnel(t, p.srv, tunID)
	if before.EngineConfig["xui_inbound_selected"] != true {
		t.Fatalf("tunnel not marked selected: %+v", before.EngineConfig)
	}

	job := runRepairLocked(t, p)

	if job.RemainingCount != 0 {
		t.Fatalf("repair left issues: %+v", job.Issues)
	}
	found := false
	for _, is := range job.Issues {
		if is.Fixed && strings.Contains(is.Message, "اینباند انتخاب‌شده") && strings.Contains(is.Message, "حذف") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected a fixed deleted-selected-inbound issue, got %+v", job.Issues)
	}
	fake.mu.Lock()
	creates, total := fake.creates, len(fake.inbounds)
	created := *fake.inbounds[5]
	fake.mu.Unlock()
	if creates != 1 || total != 1 || created.ID != 5 || created.Port != 23456 {
		t.Fatalf("repair did not create a fresh inbound on the tunnel port: creates=%d total=%d inb=%+v", creates, total, created)
	}
	after := storedTunnel(t, p.srv, tunID)
	cfg := after.EngineConfig
	newID, _ := cfgInt64(cfg["xui_inbound_id"])
	if newID != 5 || cfg["xui_inbound_selected"] != nil || cfg["xui_inbound_adopted"] != nil ||
		cfg["xui_managed"] != true {
		t.Fatalf("recovered tunnel config mismatch: %+v", cfg)
	}
	prev := cfgInt64Slice(cfg["xui_prev_selected_ids"])
	if len(prev) != 1 || prev[0] != 1 {
		t.Fatalf("deleted inbound id was not remembered in prev ids: %+v", prev)
	}
	if after.TargetPort != 23456 || after.Status != model.StatusRunning {
		t.Fatalf("recovered tunnel target/status mismatch: %+v", after)
	}
	applyRes, _ := applyTunnel(tunID)
	if applyRes["ok"] != true {
		t.Fatalf("recovered tunnel did not re-apply cleanly: %+v", applyRes)
	}
	fake.mu.Lock()
	creates2 := fake.creates
	fake.mu.Unlock()
	if creates2 != 1 {
		t.Fatalf("recovered tunnel created duplicate inbounds on later apply: %d", creates2)
	}
}
