package panel

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"speedvpntunell/internal/model"
)

func createTestNodeAndTunnel(t *testing.T, p *testPanel, publicPort int) (nodeID, tunnelID string) {
	t.Helper()
	expectStatus(t, "save hub ip", p.request(http.MethodPut, "/panel/api/settings", map[string]any{"public_ip": "203.0.113.10"}), http.StatusOK)
	resp := p.request(http.MethodPost, "/panel/api/nodes", map[string]any{
		"name": "Node A", "public_ip": "198.51.100.20", "agent_url": "https://127.0.0.1:1",
	})
	expectStatus(t, "create node", resp, http.StatusCreated)
	nodeID = resp.obj(t)["node"].(map[string]any)["id"].(string)
	resp = p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Customer Tunnel", "node_id": nodeID, "engine": "gre-frp", "protocol": "tcp",
		"public_port": publicPort, "target_host": "127.0.0.1", "target_port": 22,
		"enabled": true, "auto_start": false,
	})
	expectStatus(t, "create tunnel", resp, http.StatusCreated)
	tunnelID = resp.obj(t)["tunnel"].(map[string]any)["id"].(string)
	return nodeID, tunnelID
}

func markTunnelRunning(t *testing.T, p *testPanel, tunnelID string, autoStart bool) model.Tunnel {
	t.Helper()
	tt, ok := p.store.UpdateTunnel(tunnelID, func(x *model.Tunnel) {
		x.Status = model.StatusRunning
		x.StatusMessage = ""
		x.Enabled = true
		if autoStart {
			x.AutoStart = true
		}
	})
	if !ok {
		t.Fatalf("tunnel %s not found", tunnelID)
	}
	return tt
}

func TestCustomerPlansAndLifecycle(t *testing.T) {
	p := newTestPanel(t, true)
	expectStatus(t, "login", p.login(testAdminUser, testAdminPass, ""), http.StatusOK)

	// ---- plans ----
	expectStatus(t, "invalid plan", p.request(http.MethodPost, "/panel/api/plans", map[string]any{"name": "", "days": 30}), http.StatusBadRequest)
	expectStatus(t, "invalid plan days", p.request(http.MethodPost, "/panel/api/plans", map[string]any{"name": "Bad", "days": 0}), http.StatusBadRequest)

	resp := p.request(http.MethodPost, "/panel/api/plans", map[string]any{
		"name": "ماهانه ۱۰ گیگ", "days": 30, "traffic_gb": 10, "price_toman": 150000, "description": "پلن تست",
	})
	expectStatus(t, "create plan", resp, http.StatusCreated)
	plan := resp.obj(t)["plan"].(map[string]any)
	planID := plan["id"].(string)

	resp = p.request(http.MethodPut, "/panel/api/plans/"+planID, map[string]any{"name": "ماهانه ۱۲ گیگ", "traffic_gb": 12})
	expectStatus(t, "update plan", resp, http.StatusOK)
	if got := resp.obj(t)["plan"].(map[string]any)["name"]; got != "ماهانه ۱۲ گیگ" {
		t.Fatalf("plan name = %v", got)
	}
	resp = p.request(http.MethodGet, "/panel/api/plans", nil)
	expectStatus(t, "list plans", resp, http.StatusOK)
	if n := len(resp.obj(t)["plans"].([]any)); n != 1 {
		t.Fatalf("plans count = %d, want 1", n)
	}

	// ---- customer creation with plan defaults ----
	expectStatus(t, "customer without name", p.request(http.MethodPost, "/panel/api/customers", map[string]any{"plan_id": planID}), http.StatusBadRequest)
	expectStatus(t, "customer unknown plan", p.request(http.MethodPost, "/panel/api/customers", map[string]any{"name": "X", "plan_id": "plan_missing"}), http.StatusBadRequest)

	resp = p.request(http.MethodPost, "/panel/api/customers", map[string]any{
		"name": "علی رضایی", "contact": "@ali", "notes": "مشتری تست", "plan_id": planID,
	})
	expectStatus(t, "create customer", resp, http.StatusCreated)
	cust := resp.obj(t)["customer"].(map[string]any)
	custID := cust["id"].(string)
	if cust["status"] != "active" || cust["plan_name"] != "ماهانه ۱۲ گیگ" {
		t.Fatalf("unexpected customer view: %+v", cust)
	}
	if int64(cust["traffic_limit_bytes"].(float64)) != 12*bytesPerGB {
		t.Fatalf("traffic_limit_bytes = %v, want 12GiB", cust["traffic_limit_bytes"])
	}
	exp, err := time.Parse(time.RFC3339, cust["expires_at"].(string))
	if err != nil {
		t.Fatalf("expires_at: %v", err)
	}
	if d := time.Until(exp); d < 29*24*time.Hour || d > 31*24*time.Hour {
		t.Fatalf("expires_at not ~30 days away: %v", d)
	}
	if cust["days_left"].(float64) != 30 {
		t.Fatalf("days_left = %v, want 30", cust["days_left"])
	}
	hist := cust["history"].([]any)
	if len(hist) == 0 {
		t.Fatalf("expected creation history")
	}

	// Plan in use cannot be deleted.
	expectStatus(t, "delete used plan", p.request(http.MethodDelete, "/panel/api/plans/"+planID, nil), http.StatusConflict)

	// ---- link tunnel ----
	_, tunnelID := createTestNodeAndTunnel(t, p, 2001)
	resp = p.request(http.MethodPost, "/panel/api/customers/"+custID+"/tunnels", map[string]any{"tunnel_id": tunnelID})
	expectStatus(t, "link tunnel", resp, http.StatusOK)
	tuns := resp.obj(t)["customer"].(map[string]any)["tunnels"].([]any)
	if len(tuns) != 1 || tuns[0].(map[string]any)["id"] != tunnelID {
		t.Fatalf("linked tunnels = %+v", tuns)
	}
	if tt, _ := p.store.Tunnel(tunnelID); tt.CustomerID != custID {
		t.Fatalf("tunnel customer_id = %q, want %q", tt.CustomerID, custID)
	}
	markTunnelRunning(t, p, tunnelID, true)

	// ---- expiry suspends the customer and stops the tunnel ----
	past := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	resp = p.request(http.MethodPut, "/panel/api/customers/"+custID, map[string]any{"expires_at": past})
	expectStatus(t, "expire customer", resp, http.StatusOK)
	cv := resp.obj(t)["customer"].(map[string]any)
	if cv["status"] != "expired" || cv["suspended"] != true {
		t.Fatalf("expected expired+suspended, got %+v", cv)
	}
	if tt, _ := p.store.Tunnel(tunnelID); tt.Status != model.StatusStopped {
		t.Fatalf("tunnel status = %q, want stopped after expiry", tt.Status)
	}
	if cv["tunnels"].([]any)[0].(map[string]any)["status"] != model.StatusStopped {
		t.Fatalf("customer view tunnel not stopped: %+v", cv["tunnels"])
	}

	// Manual apply is refused while the plan is not entitled.
	freshTunnel, _ := p.store.Tunnel(tunnelID)
	node, _ := p.store.Node(freshTunnel.NodeID)
	p.srv.opMu.Lock()
	blocked := p.srv.applyTunnelLocked(context.Background(), freshTunnel, node)
	p.srv.opMu.Unlock()
	if blocked.OK || !strings.Contains(blocked.Error, "علی رضایی") {
		t.Fatalf("expected apply refusal for expired customer, got %+v", blocked)
	}

	// ---- renewal reactivates and brings the tunnel back ----
	resp = p.request(http.MethodPost, "/panel/api/customers/"+custID+"/renew", map[string]any{"days": 15, "extra_traffic_gb": 2})
	expectStatus(t, "renew", resp, http.StatusOK)
	cv = resp.obj(t)["customer"].(map[string]any)
	if cv["status"] != "active" || cv["suspended"] != false {
		t.Fatalf("expected active after renew, got %+v", cv)
	}
	if int64(cv["traffic_limit_bytes"].(float64)) != 14*bytesPerGB {
		t.Fatalf("traffic limit after renew = %v, want 14GiB", cv["traffic_limit_bytes"])
	}
	if tt, _ := p.store.Tunnel(tunnelID); tt.Status == model.StatusStopped {
		t.Fatalf("tunnel was not restarted after renewal: %+v", tt)
	}
	// Keep the tunnel marked running for the remaining assertions (the
	// dry-run node agent is unreachable, so the re-apply leaves it degraded).
	markTunnelRunning(t, p, tunnelID, true)

	// ---- block / unblock ----
	resp = p.request(http.MethodPost, "/panel/api/customers/"+custID+"/block", map[string]any{})
	expectStatus(t, "block", resp, http.StatusOK)
	cv = resp.obj(t)["customer"].(map[string]any)
	if cv["status"] != "blocked" || cv["suspended"] != true {
		t.Fatalf("expected blocked+suspended, got %+v", cv)
	}
	if tt, _ := p.store.Tunnel(tunnelID); tt.Status != model.StatusStopped {
		t.Fatalf("tunnel status = %q, want stopped after block", tt.Status)
	}
	resp = p.request(http.MethodPost, "/panel/api/customers/"+custID+"/unblock", map[string]any{})
	expectStatus(t, "unblock", resp, http.StatusOK)
	cv = resp.obj(t)["customer"].(map[string]any)
	if cv["status"] != "active" || cv["suspended"] != false {
		t.Fatalf("expected active after unblock, got %+v", cv)
	}

	// ---- list & search ----
	resp = p.request(http.MethodGet, "/panel/api/customers?q=علی", nil)
	expectStatus(t, "list customers", resp, http.StatusOK)
	if n := len(resp.obj(t)["customers"].([]any)); n != 1 {
		t.Fatalf("customers search count = %d, want 1", n)
	}

	// ---- unlink, delete ----
	resp = p.request(http.MethodDelete, "/panel/api/customers/"+custID+"/tunnels/"+tunnelID, nil)
	expectStatus(t, "unlink tunnel", resp, http.StatusOK)
	if tt, _ := p.store.Tunnel(tunnelID); tt.CustomerID != "" {
		t.Fatalf("tunnel should be unlinked, customer_id = %q", tt.CustomerID)
	}
	// Re-link, then deleting the customer must unlink (and keep alive) the tunnel.
	expectStatus(t, "relink tunnel", p.request(http.MethodPost, "/panel/api/customers/"+custID+"/tunnels", map[string]any{"tunnel_id": tunnelID}), http.StatusOK)
	expectStatus(t, "delete customer", p.request(http.MethodDelete, "/panel/api/customers/"+custID, nil), http.StatusOK)
	if _, ok := p.store.Customer(custID); ok {
		t.Fatalf("customer still exists after delete")
	}
	if tt, _ := p.store.Tunnel(tunnelID); tt.CustomerID != "" {
		t.Fatalf("deleted customer's tunnel still linked")
	}

	// Now the plan is free to delete.
	expectStatus(t, "delete free plan", p.request(http.MethodDelete, "/panel/api/plans/"+planID, nil), http.StatusOK)
}

func TestCustomerUsageQuotaAndEnforcement(t *testing.T) {
	p := newTestPanel(t, true)
	expectStatus(t, "login", p.login(testAdminUser, testAdminPass, ""), http.StatusOK)

	resp := p.request(http.MethodPost, "/panel/api/customers", map[string]any{
		"name": "مشتری حجیم", "days": 10, "traffic_gb": 0.001, // ~1 MiB quota
	})
	expectStatus(t, "create customer", resp, http.StatusCreated)
	custID := resp.obj(t)["customer"].(map[string]any)["id"].(string)
	limit := int64(resp.obj(t)["customer"].(map[string]any)["traffic_limit_bytes"].(float64))

	_, tunnelID := createTestNodeAndTunnel(t, p, 2002)
	expectStatus(t, "link tunnel", p.request(http.MethodPost, "/panel/api/customers/"+custID+"/tunnels", map[string]any{"tunnel_id": tunnelID}), http.StatusOK)
	markTunnelRunning(t, p, tunnelID, true)

	// First accounting pass only records the baseline counter.
	p.srv.accountCustomerUsage()
	if c, _ := p.store.Customer(custID); c.TrafficUsedBytes != 0 {
		t.Fatalf("baseline pass must not add usage, got %d", c.TrafficUsedBytes)
	}

	// Growth below quota is counted and the tunnel still applies.
	half := limit / 2
	_, _ = p.store.UpdateTunnel(tunnelID, func(tt *model.Tunnel) { tt.RXBytes = uint64(half); tt.TXBytes = 0 })
	p.srv.accountCustomerUsage()
	c, _ := p.store.Customer(custID)
	if c.TrafficUsedBytes != half || c.Suspended {
		t.Fatalf("after half usage: used=%d suspended=%v", c.TrafficUsedBytes, c.Suspended)
	}
	freshTunnel, _ := p.store.Tunnel(tunnelID)
	node, _ := p.store.Node(freshTunnel.NodeID)
	p.srv.opMu.Lock()
	res := p.srv.applyTunnelLocked(context.Background(), freshTunnel, node)
	p.srv.opMu.Unlock()
	// The dry-run panel still contacts the (unreachable) node agent, so the
	// remote leg fails; what matters is that the customer guard did not refuse.
	if strings.Contains(res.Error, "پلن مشتری") {
		t.Fatalf("apply wrongly refused while under quota: %+v", res)
	}

	// Crossing the quota suspends the customer and stops the tunnel.
	_, _ = p.store.UpdateTunnel(tunnelID, func(tt *model.Tunnel) { tt.RXBytes = uint64(limit + 100) })
	p.srv.runCustomerChecks(context.Background())
	c, _ = p.store.Customer(custID)
	if !c.Suspended || c.SuspendReason != customerStatusOverQuota {
		t.Fatalf("expected over-quota suspension, got suspended=%v reason=%q used=%d limit=%d", c.Suspended, c.SuspendReason, c.TrafficUsedBytes, limit)
	}
	if c.TrafficUsedBytes != half+(limit+100-half) {
		t.Fatalf("usage = %d, want %d", c.TrafficUsedBytes, limit+100)
	}
	if tt, _ := p.store.Tunnel(tunnelID); tt.Status != model.StatusStopped {
		t.Fatalf("tunnel status = %q, want stopped", tt.Status)
	}

	// Health loop / autostart must not resurrect a suspended customer's tunnel.
	p.srv.AutoStartEnabled(context.Background())
	if tt, _ := p.store.Tunnel(tunnelID); tt.Status != model.StatusStopped {
		t.Fatalf("AutoStartEnabled resurrected suspended customer tunnel: %q", tt.Status)
	}

	// A counter reset (interface recreated) counts the new value from zero.
	_, _ = p.store.UpdateTunnel(tunnelID, func(tt *model.Tunnel) { tt.RXBytes = 100; tt.TXBytes = 0 })
	before, _ := p.store.Customer(custID)
	p.srv.accountCustomerUsage()
	after, _ := p.store.Customer(custID)
	if after.TrafficUsedBytes != before.TrafficUsedBytes+100 {
		t.Fatalf("counter reset delta: before=%d after=%d", before.TrafficUsedBytes, after.TrafficUsedBytes)
	}

	// Resetting usage reactivates the customer and re-applies the tunnel.
	resp = p.request(http.MethodPost, "/panel/api/customers/"+custID+"/reset-usage", map[string]any{})
	expectStatus(t, "reset usage", resp, http.StatusOK)
	cv := resp.obj(t)["customer"].(map[string]any)
	if cv["status"] != "active" || cv["suspended"] != false || cv["traffic_used_bytes"].(float64) != 0 {
		t.Fatalf("expected active with zero usage after reset, got %+v", cv)
	}
	if tt, _ := p.store.Tunnel(tunnelID); tt.Status == model.StatusStopped {
		t.Fatalf("tunnel was not restarted after usage reset")
	}

	// Renewal with extra traffic increases the limit; a 90% reminder fires once.
	resp = p.request(http.MethodPost, "/panel/api/customers/"+custID+"/renew", map[string]any{"days": 5, "extra_traffic_gb": 0.001})
	expectStatus(t, "renew", resp, http.StatusOK)
	c, _ = p.store.Customer(custID)
	if c.TrafficLimitBytes != limit+gbToBytes(0.001) {
		t.Fatalf("limit after extra traffic = %d", c.TrafficLimitBytes)
	}
	_, _ = p.store.UpdateCustomer(custID, func(cc *model.Customer) { cc.TrafficUsedBytes = int64(float64(cc.TrafficLimitBytes) * 0.95) })
	p.srv.accountCustomerUsage() // baseline already exists; no counter growth
	p.srv.runCustomerChecks(context.Background())
	c, _ = p.store.Customer(custID)
	if !c.Reminder90 {
		t.Fatalf("expected 90%% reminder flag to be set")
	}
	if c.Suspended {
		t.Fatalf("customer must stay active at 95%% usage")
	}

	// Expiry reminder (under 3 days) is recorded once.
	_, _ = p.store.UpdateCustomer(custID, func(cc *model.Customer) {
		cc.ExpiresAt = time.Now().UTC().Add(48 * time.Hour)
	})
	p.srv.runCustomerChecks(context.Background())
	c, _ = p.store.Customer(custID)
	if !c.Reminder3d {
		t.Fatalf("expected 3-day reminder flag to be set")
	}
}

func TestCustomerLinkingRules(t *testing.T) {
	p := newTestPanel(t, true)
	expectStatus(t, "login", p.login(testAdminUser, testAdminPass, ""), http.StatusOK)

	mk := func(name string) string {
		resp := p.request(http.MethodPost, "/panel/api/customers", map[string]any{"name": name, "days": 5})
		expectStatus(t, "create "+name, resp, http.StatusCreated)
		return resp.obj(t)["customer"].(map[string]any)["id"].(string)
	}
	a, b := mk("مشتری الف"), mk("مشتری ب")
	_, tunnelID := createTestNodeAndTunnel(t, p, 2003)

	expectStatus(t, "link to a", p.request(http.MethodPost, "/panel/api/customers/"+a+"/tunnels", map[string]any{"tunnel_id": tunnelID}), http.StatusOK)
	expectStatus(t, "link same tunnel to b", p.request(http.MethodPost, "/panel/api/customers/"+b+"/tunnels", map[string]any{"tunnel_id": tunnelID}), http.StatusConflict)
	expectStatus(t, "link unknown tunnel", p.request(http.MethodPost, "/panel/api/customers/"+a+"/tunnels", map[string]any{"tunnel_id": "tun_missing"}), http.StatusNotFound)
	expectStatus(t, "unlink by wrong customer", p.request(http.MethodDelete, "/panel/api/customers/"+b+"/tunnels/"+tunnelID, nil), http.StatusNotFound)
	expectStatus(t, "missing customer", p.request(http.MethodPost, "/panel/api/customers/cus_missing/tunnels", map[string]any{"tunnel_id": tunnelID}), http.StatusNotFound)

	// Updating a tunnel through the regular API must keep its customer owner.
	fresh, _ := p.store.Tunnel(tunnelID)
	resp := p.request(http.MethodPut, "/panel/api/tunnels/"+tunnelID, map[string]any{
		"name": "Renamed Tunnel", "node_id": fresh.NodeID, "engine": fresh.Engine, "protocol": fresh.Protocol,
		"public_port": fresh.PublicPort, "target_host": fresh.TargetHost, "target_port": fresh.TargetPort,
		"enabled": fresh.Enabled, "auto_start": false,
	})
	expectStatus(t, "update tunnel", resp, http.StatusOK)
	if tt, _ := p.store.Tunnel(tunnelID); tt.CustomerID != a {
		t.Fatalf("tunnel update dropped customer_id: %q", tt.CustomerID)
	}
}
