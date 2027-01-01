package panel

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"speedvpntunell/internal/model"
)

type fakeNodeAgent struct {
	ts *httptest.Server

	mu          sync.Mutex
	tunnels     map[string]model.AgentTunnelStatus
	statusDelay time.Duration
	statusFail  bool
	applyDelay  time.Duration
	statusCalls int
	applyCalls  int
}

func newFakeNodeAgent(t *testing.T) *fakeNodeAgent {
	t.Helper()
	a := &fakeNodeAgent{tunnels: map[string]model.AgentTunnelStatus{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/agent/v1/status", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		a.statusCalls++
		delay, fail := a.statusDelay, a.statusFail
		tunnels := make(map[string]model.AgentTunnelStatus, len(a.tunnels))
		for k, v := range a.tunnels {
			tunnels[k] = v
		}
		a.mu.Unlock()
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if fail {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":"temporary failure"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(model.AgentStatus{
			NodeID:   "node_test",
			NodeName: "Test Node",
			Version:  "test",
			Time:     time.Now().UTC(),
			Tunnels:  tunnels,
		})
	})
	mux.HandleFunc("/agent/v1/tunnels/apply", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		a.applyCalls++
		delay := a.applyDelay
		a.mu.Unlock()
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
		}
		var req model.ApplyRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		st := model.AgentTunnelStatus{
			ID: req.Tunnel.ID, Engine: req.Tunnel.Engine, Active: true,
			Status: model.StatusRunning, Message: "running", TargetPort: req.Tunnel.TargetPort,
		}
		a.mu.Lock()
		a.tunnels[req.Tunnel.ID] = st
		a.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"status": st})
	})
	a.ts = httptest.NewTLSServer(mux)
	t.Cleanup(a.ts.Close)
	return a
}

func (a *fakeNodeAgent) set(fn func(a *fakeNodeAgent)) {
	a.mu.Lock()
	fn(a)
	a.mu.Unlock()
}

func (a *fakeNodeAgent) counts() (status, apply int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.statusCalls, a.applyCalls
}

func (a *fakeNodeAgent) resetCounts() {
	a.set(func(a *fakeNodeAgent) { a.statusCalls, a.applyCalls = 0, 0 })
}

func (a *fakeNodeAgent) markTunnel(id, state string, active bool) {
	a.set(func(a *fakeNodeAgent) {
		st := a.tunnels[id]
		st.ID = id
		st.Engine = model.EngineGREFRP
		st.Active = active
		st.Status = state
		st.Message = "test " + state
		a.tunnels[id] = st
	})
}

func newHealthFixture(t *testing.T, agent *fakeNodeAgent, tunnelCount int) (*Server, model.Node, []model.Tunnel) {
	t.Helper()
	p := newTestPanel(t, true)
	node := model.Node{
		ID: "node_test", Name: "Test Node", PublicIP: "127.0.0.1",
		AgentURL: agent.ts.URL, AgentToken: "test-token", Enabled: true,
		Online: true, CreatedAt: time.Now().UTC(),
	}
	if err := p.store.UpsertNode(node); err != nil {
		t.Fatalf("UpsertNode: %v", err)
	}
	var tunnels []model.Tunnel
	for i := 0; i < tunnelCount; i++ {
		tun := model.Tunnel{
			ID: "tun_health" + string(rune('a'+i)), Name: "Health " + string(rune('A'+i)),
			NodeID: node.ID, Engine: model.EngineGREFRP, Protocol: "tcp",
			Enabled: true, AutoStart: false, AutoRestart: true,
			HubIface: "", GreLocalIP: "10.250.0.1", GreRemoteIP: "10.250.0.2",
			GreKey: i + 1, ControlPort: 7100 + i, PublicPort: 20000 + i,
			TargetPort: 22, Secret: "test-secret", Status: model.StatusStopped,
			CreatedAt: time.Now().UTC(),
		}
		if err := p.store.UpsertTunnel(tun); err != nil {
			t.Fatalf("UpsertTunnel: %v", err)
		}
		p.srv.opMu.Lock()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		res := p.srv.applyTunnelLocked(ctx, tun, node)
		cancel()
		p.srv.opMu.Unlock()
		if !res.OK {
			t.Fatalf("applyTunnelLocked(%s): %s", tun.ID, res.Message)
		}
		tunnels = append(tunnels, tun)
	}
	agent.resetCounts()
	// Clear audit entries created during setup so assertions only cover the
	// health pass behavior under test.
	p.store.Audit(model.AuditEntry{User: "test", Action: "test.marker", Detail: "start"})
	return p.srv, node, tunnels
}

func withFastHealthTuning(t *testing.T) {
	t.Helper()
	oldCooldown, oldNodePoll, oldRefresh, oldRestart := restartCooldown, nodePollTimeout, tunnelRefreshTimeout, autoRestartTimeout
	oldOffline, oldTunnelFail := nodeOfflineThreshold, tunnelFailureThreshold
	restartCooldown = 50 * time.Millisecond
	nodePollTimeout = 120 * time.Millisecond
	tunnelRefreshTimeout = time.Second
	autoRestartTimeout = 2 * time.Second
	nodeOfflineThreshold = 2
	tunnelFailureThreshold = 2
	t.Cleanup(func() {
		restartCooldown, nodePollTimeout, tunnelRefreshTimeout, autoRestartTimeout = oldCooldown, oldNodePoll, oldRefresh, oldRestart
		nodeOfflineThreshold, tunnelFailureThreshold = oldOffline, oldTunnelFail
	})
}

func runHealthPass(t *testing.T, srv *Server) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.healthPass(ctx)
}

func storedNode(t *testing.T, srv *Server, id string) model.Node {
	t.Helper()
	n, ok := srv.store.Node(id)
	if !ok {
		t.Fatalf("node %s not found", id)
	}
	return n
}

func storedTunnel(t *testing.T, srv *Server, id string) model.Tunnel {
	t.Helper()
	tun, ok := srv.store.Tunnel(id)
	if !ok {
		t.Fatalf("tunnel %s not found", id)
	}
	return tun
}

func auditContains(srv *Server, substr string) bool {
	for _, e := range srv.store.AuditLogs(500) {
		if strings.Contains(e.Action+" "+e.Detail, substr) {
			return true
		}
	}
	return false
}

// A single health pass must reuse the one node status poll for every tunnel
// instead of asking the agent once per tunnel.
func TestHealthPassPollsNodeOnceForAllTunnels(t *testing.T) {
	agent := newFakeNodeAgent(t)
	srv, node, tunnels := newHealthFixture(t, agent, 3)

	runHealthPass(t, srv)

	statusCalls, applyCalls := agent.counts()
	if statusCalls != 1 {
		t.Fatalf("agent status calls in one health pass = %d, want 1", statusCalls)
	}
	if applyCalls != 0 {
		t.Fatalf("healthy pass triggered %d apply calls, want 0", applyCalls)
	}
	if n := storedNode(t, srv, node.ID); !n.Online || n.LastError != "" {
		t.Fatalf("node after healthy pass online=%v last_error=%q", n.Online, n.LastError)
	}
	for _, tun := range tunnels {
		if got := storedTunnel(t, srv, tun.ID); got.Status != model.StatusRunning {
			t.Fatalf("tunnel %s status = %q, want running", tun.ID, got.Status)
		}
	}
}

// A slow agent poll must cross the consecutive-failure threshold before the
// node is reported offline or its tunnels are degraded; recovery clears it.
func TestHealthPassHysteresisOnSlowNode(t *testing.T) {
	withFastHealthTuning(t)
	agent := newFakeNodeAgent(t)
	srv, node, tunnels := newHealthFixture(t, agent, 1)
	_, setupApplies := agent.counts()
	agent.resetCounts()

	agent.set(func(a *fakeNodeAgent) { a.statusDelay = 400 * time.Millisecond })

	// First slow poll: transient, node stays online, tunnel stays running.
	runHealthPass(t, srv)
	n := storedNode(t, srv, node.ID)
	if !n.Online {
		t.Fatal("node marked offline after a single slow poll")
	}
	if n.LastError != "" {
		t.Fatalf("transient failure wrote last_error=%q", n.LastError)
	}
	if got := storedTunnel(t, srv, tunnels[0].ID).Status; got != model.StatusRunning {
		t.Fatalf("tunnel after first slow poll = %q, want running", got)
	}
	if auditContains(srv, "node.offline") {
		t.Fatal("transient slow poll logged node.offline")
	}

	// Second consecutive slow poll: now offline and tunnel degraded.
	runHealthPass(t, srv)
	n = storedNode(t, srv, node.ID)
	if n.Online {
		t.Fatal("node still online after two consecutive slow polls")
	}
	if !strings.Contains(n.LastError, "context deadline exceeded") {
		t.Fatalf("offline last_error = %q, want timeout detail", n.LastError)
	}
	if got := storedTunnel(t, srv, tunnels[0].ID).Status; got != model.StatusDegraded {
		t.Fatalf("tunnel after second slow poll = %q, want degraded", got)
	}
	if !auditContains(srv, "node.offline") {
		t.Fatal("second failure did not log node.offline")
	}

	// Recovery: one healthy poll restores node and tunnel without restarting.
	agent.set(func(a *fakeNodeAgent) { a.statusDelay = 0 })
	runHealthPass(t, srv)
	n = storedNode(t, srv, node.ID)
	if !n.Online || n.LastError != "" {
		t.Fatalf("recovered node online=%v last_error=%q", n.Online, n.LastError)
	}
	if got := storedTunnel(t, srv, tunnels[0].ID).Status; got != model.StatusRunning {
		t.Fatalf("tunnel after recovery = %q, want running", got)
	}
	if !auditContains(srv, "node.online") {
		t.Fatal("recovery did not log node.online")
	}
	if _, applies := agent.counts(); applies != 0 {
		t.Fatalf("slow-node flapping triggered %d apply calls, want 0 (setup applies=%d)", applies, setupApplies)
	}
}

func TestEvaluateTunnelReportsNodeDegradedEvenWhenActive(t *testing.T) {
	agent := newFakeNodeAgent(t)
	srv, node, tunnels := newHealthFixture(t, agent, 1)
	tun := tunnels[0]
	agent.markTunnel(tun.ID, model.StatusDegraded, true)

	res := srv.evaluateTunnelLocked(context.Background(), tun, node, nil, "")
	if res.state != model.StatusDegraded || res.OK {
		t.Fatalf("node active+degraded should yield degraded tunnel, got state=%q ok=%v msg=%q", res.state, res.OK, res.Message)
	}
	if !strings.Contains(res.Message, "test degraded") {
		t.Fatalf("degraded detail missing from message: %q", res.Message)
	}
}

// A failing tunnel must fail two consecutive checks before it is degraded and
// auto-restarted; the first failed check keeps the last good state.
func TestHealthPassRestartsTunnelOnlyAfterPersistentFailure(t *testing.T) {
	withFastHealthTuning(t)
	agent := newFakeNodeAgent(t)
	srv, _, tunnels := newHealthFixture(t, agent, 1)
	tun := tunnels[0]
	_, setupApplies := agent.counts()
	agent.resetCounts()
	agent.markTunnel(tun.ID, model.StatusStopped, false)

	// First failed check: sticky running state, no restart.
	runHealthPass(t, srv)
	if got := storedTunnel(t, srv, tun.ID).Status; got != model.StatusRunning {
		t.Fatalf("tunnel after first failed check = %q, want sticky running", got)
	}
	if _, applies := agent.counts(); applies != 0 {
		t.Fatalf("first failed check triggered %d apply calls, want 0", applies)
	}

	// Second consecutive failure: degraded and auto-restarted.
	runHealthPass(t, srv)
	if got := storedTunnel(t, srv, tun.ID).Status; got != model.StatusRunning {
		t.Fatalf("tunnel after auto-restart = %q, want running", got)
	}
	_, applies := agent.counts()
	if applies != 1 {
		t.Fatalf("apply calls after persistent failure = %d, want 1 (setup applies=%d)", applies, setupApplies)
	}
	if !auditContains(srv, "tunnel.autorestart") {
		t.Fatal("persistent failure did not log tunnel.autorestart")
	}

	// A single failed check after recovery must not immediately restart again.
	agent.markTunnel(tun.ID, model.StatusStopped, false)
	runHealthPass(t, srv)
	if got := storedTunnel(t, srv, tun.ID).Status; got != model.StatusRunning {
		t.Fatalf("tunnel after single post-recovery failure = %q, want sticky running", got)
	}
	if _, applies := agent.counts(); applies != 1 {
		t.Fatalf("single post-recovery failure triggered extra apply calls: %d", applies)
	}
}
