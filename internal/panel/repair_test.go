package panel

import (
	"context"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"speedvpntunell/internal/model"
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
	if single["solo"] != 1 {
		t.Fatalf("single legacy key-0 tunnel should become key 1: %+v", single)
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
