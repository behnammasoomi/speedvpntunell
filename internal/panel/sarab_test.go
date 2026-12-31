package panel

import (
	"net/http"
	"testing"
)

func TestPanelSarabCreateValidationAndConfig(t *testing.T) {
	p := newTestPanel(t, true)
	expectStatus(t, "login", p.login(testAdminUser, testAdminPass, ""), http.StatusOK)

	resp := p.request(http.MethodPut, "/panel/api/settings", map[string]any{"public_ip": "203.0.113.10"})
	expectStatus(t, "save hub ip", resp, http.StatusOK)

	resp = p.request(http.MethodPost, "/panel/api/nodes", map[string]any{
		"name": "Sarab Node", "public_ip": "198.51.100.20", "agent_url": "https://127.0.0.1:1",
	})
	expectStatus(t, "create node", resp, http.StatusCreated)
	nodeID := resp.obj(t)["node"].(map[string]any)["id"].(string)

	base := func() map[string]any {
		return map[string]any{
			"name": "Sarab Tunnel", "node_id": nodeID, "engine": "sarab", "protocol": "tcp",
			"public_port": 2022, "target_port": 2023, "auto_start": false, "enabled": true,
			"engine_config": map[string]any{
				"service_port": 443, "service_host": "", "sarab_paths": "198.51.100.20:2023, 198.51.100.21:2023, 198.51.100.20:2023",
			},
		}
	}

	resp = p.request(http.MethodPost, "/panel/api/tunnels", base())
	expectStatus(t, "create sarab tunnel", resp, http.StatusCreated)
	created := resp.obj(t)["tunnel"].(map[string]any)
	id := created["id"].(string)
	if created["engine"] != "sarab" || created["node_public_ip"] != "198.51.100.20" {
		t.Fatalf("unexpected sarab tunnel view: %+v", created)
	}
	ec := created["engine_config"].(map[string]any)
	if int(ec["service_port"].(float64)) != 443 {
		t.Fatalf("service_port = %v, want 443", ec["service_port"])
	}
	if ec["sarab_paths"] != "198.51.100.20:2023, 198.51.100.21:2023" {
		t.Fatalf("paths not normalized/deduped: %v", ec["sarab_paths"])
	}
	if s, _ := created["secret"].(string); s == "" {
		t.Fatal("tunnel secret was not generated")
	}

	badCases := []struct {
		name string
		mut  func(map[string]any)
	}{
		{"missing service port", func(b map[string]any) { delete(b["engine_config"].(map[string]any), "service_port") }},
		{"same service and target port", func(b map[string]any) { b["engine_config"].(map[string]any)["service_port"] = 2023 }},
		{"bad service host", func(b map[string]any) { b["engine_config"].(map[string]any)["service_host"] = "bad host!" }},
		{"bad path", func(b map[string]any) { b["engine_config"].(map[string]any)["sarab_paths"] = "not-a-path" }},
		{"udp protocol", func(b map[string]any) { b["protocol"] = "udp" }},
		{"missing target port", func(b map[string]any) { b["target_port"] = 0 }},
		{"public port equals panel", func(b map[string]any) { b["public_port"] = p.store.Settings().PanelPort }},
	}
	for _, tc := range badCases {
		body := base()
		body["public_port"] = 2122
		tc.mut(body)
		resp = p.request(http.MethodPost, "/panel/api/tunnels", body)
		if resp.status != http.StatusBadRequest {
			t.Errorf("%s: status=%d body=%s", tc.name, resp.status, resp.text())
		}
	}

	// A second Sarab tunnel on the same node cannot bind the same node port.
	dup := base()
	dup["name"] = "Sarab Duplicate"
	dup["public_port"] = 2222
	resp = p.request(http.MethodPost, "/panel/api/tunnels", dup)
	if resp.status != http.StatusBadRequest {
		t.Fatalf("duplicate node port: status=%d body=%s", resp.status, resp.text())
	}

	// Updating without engine_config keeps the existing Sarab config.
	resp = p.request(http.MethodPut, "/panel/api/tunnels/"+id, map[string]any{
		"name": "Sarab Renamed", "node_id": nodeID, "engine": "sarab",
		"public_port": 2022, "target_port": 2023,
	})
	expectStatus(t, "update sarab tunnel", resp, http.StatusOK)
	updated := resp.obj(t)["tunnel"].(map[string]any)
	uec := updated["engine_config"].(map[string]any)
	if updated["name"] != "Sarab Renamed" || int(uec["service_port"].(float64)) != 443 ||
		uec["sarab_paths"] != "198.51.100.20:2023, 198.51.100.21:2023" {
		t.Fatalf("update lost sarab config: %+v", updated)
	}
}
