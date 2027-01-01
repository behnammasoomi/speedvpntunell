package panel

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/tunnel"
	"speedvpntunell/internal/xui"
)

type fakeXUIPanel struct {
	mu          sync.Mutex
	nextID      int64
	inbounds    map[int64]*model.XUIInbound
	creates     int
	updates     int
	clients     int
	installed   []string
	uniquePorts bool
}

func newFakeXUIPanel(t *testing.T) (*fakeXUIPanel, *httptest.Server) {
	t.Helper()
	f := &fakeXUIPanel{nextID: 1, inbounds: map[int64]*model.XUIInbound{}}
	mux := http.NewServeMux()
	ok := func(w http.ResponseWriter, obj any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "msg": "", "obj": obj})
	}
	authed := func(w http.ResponseWriter, r *http.Request) bool {
		c, err := r.Cookie("3x-ui")
		if err != nil || c.Value != "panel-session" {
			w.WriteHeader(http.StatusUnauthorized)
			return false
		}
		return true
	}
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Username, Password string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Username != "admin" || in.Password != "s3cret-pass" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "msg": "invalid credentials"})
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "3x-ui", Value: "panel-session", Path: "/"})
		ok(w, nil)
	})
	mux.HandleFunc("/panel/api/inbounds/list", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		list := make([]model.XUIInbound, 0, len(f.inbounds))
		for _, inb := range f.inbounds {
			list = append(list, *inb)
		}
		ok(w, list)
	})
	mux.HandleFunc("/panel/api/inbounds/get/", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/panel/api/inbounds/get/"), 10, 64)
		f.mu.Lock()
		inb := f.inbounds[id]
		f.mu.Unlock()
		if inb == nil {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "msg": "not found"})
			return
		}
		ok(w, inb)
	})
	mux.HandleFunc("/panel/api/inbounds/add", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		var inb model.XUIInbound
		_ = json.NewDecoder(r.Body).Decode(&inb)
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.uniquePorts {
			for _, cur := range f.inbounds {
				if cur.Port == inb.Port {
					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "msg": fmt.Sprintf("Create Failed: Port already exists: %d", inb.Port)})
					return
				}
			}
		}
		f.creates++
		inb.ID = f.nextID
		f.nextID++
		inb.Tag = fmt.Sprintf("inbound-%d", inb.ID)
		f.inbounds[inb.ID] = &inb
		ok(w, inb)
	})
	mux.HandleFunc("/panel/api/inbounds/update/", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/panel/api/inbounds/update/"), 10, 64)
		var inb model.XUIInbound
		_ = json.NewDecoder(r.Body).Decode(&inb)
		f.mu.Lock()
		defer f.mu.Unlock()
		cur := f.inbounds[id]
		if cur == nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "msg": "not found"})
			return
		}
		f.updates++
		inb.ID = id
		inb.Tag = cur.Tag
		f.inbounds[id] = &inb
		ok(w, nil)
	})
	mux.HandleFunc("/panel/api/inbounds/del/", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/panel/api/inbounds/del/"), 10, 64)
		f.mu.Lock()
		delete(f.inbounds, id)
		f.mu.Unlock()
		ok(w, nil)
	})
	mux.HandleFunc("/panel/api/inbounds/addClient", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		var payload struct {
			ID       int64  `json:"id"`
			Settings string `json:"settings"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		var incoming struct {
			Clients []map[string]any `json:"clients"`
		}
		_ = json.Unmarshal([]byte(payload.Settings), &incoming)
		f.mu.Lock()
		defer f.mu.Unlock()
		inb := f.inbounds[payload.ID]
		if inb == nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "msg": "inbound not found"})
			return
		}
		f.clients++
		appendClient(inb, incoming.Clients...)
		ok(w, nil)
	})
	mux.HandleFunc("/panel/api/inbounds/updateClient/", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		oldID := strings.TrimPrefix(r.URL.Path, "/panel/api/inbounds/updateClient/")
		var payload struct {
			ID       int64  `json:"id"`
			Settings string `json:"settings"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		var incoming struct {
			Clients []map[string]any `json:"clients"`
		}
		_ = json.Unmarshal([]byte(payload.Settings), &incoming)
		f.mu.Lock()
		defer f.mu.Unlock()
		inb := f.inbounds[payload.ID]
		if inb == nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "msg": "inbound not found"})
			return
		}
		var doc map[string]any
		_ = json.Unmarshal([]byte(inb.Settings), &doc)
		clients, _ := doc["clients"].([]any)
		replaced := false
		for i, cl := range clients {
			if m, ok := cl.(map[string]any); ok && m["id"] == oldID {
				clients[i] = incoming.Clients[0]
				replaced = true
			}
		}
		if !replaced && len(incoming.Clients) > 0 {
			clients = append(clients, incoming.Clients[0])
		}
		doc["clients"] = clients
		raw, _ := json.Marshal(doc)
		inb.Settings = string(raw)
		ok(w, nil)
	})
	mux.HandleFunc("/panel/api/inbounds/", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/panel/api/inbounds/"), "/")
		if len(parts) == 3 && parts[1] == "delClient" {
			id, _ := strconv.ParseInt(parts[0], 10, 64)
			f.mu.Lock()
			defer f.mu.Unlock()
			inb := f.inbounds[id]
			if inb != nil {
				var doc map[string]any
				_ = json.Unmarshal([]byte(inb.Settings), &doc)
				clients, _ := doc["clients"].([]any)
				kept := make([]any, 0, len(clients))
				for _, cl := range clients {
					if m, ok := cl.(map[string]any); ok && m["id"] == parts[2] {
						continue
					}
					kept = append(kept, cl)
				}
				doc["clients"] = kept
				raw, _ := json.Marshal(doc)
				inb.Settings = string(raw)
			}
			ok(w, nil)
			return
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("/panel/api/clients/add", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		body, _ := io.ReadAll(r.Body)
		var in map[string]any
		_ = json.Unmarshal(body, &in)
		ids, _ := in["inboundIds"].([]any)
		if len(ids) == 0 {
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "msg": "no inbound"})
			return
		}
		id := int64(ids[0].(float64))
		f.mu.Lock()
		defer f.mu.Unlock()
		if inb := f.inbounds[id]; inb != nil {
			appendClient(inb, in)
		}
		ok(w, nil)
	})
	mux.HandleFunc("/panel/api/server/status", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		ok(w, map[string]any{"xray": map[string]any{"state": "running", "version": "v26.12.31"}})
	})
	mux.HandleFunc("/panel/api/server/getXrayVersion", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		ok(w, []string{"v26.13.1", "v26.12.31"})
	})
	mux.HandleFunc("/panel/api/server/installXray/", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		f.mu.Lock()
		f.installed = append(f.installed, strings.TrimPrefix(r.URL.Path, "/panel/api/server/installXray/"))
		f.mu.Unlock()
		ok(w, nil)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return f, srv
}

func appendClient(inb *model.XUIInbound, clients ...map[string]any) {
	var doc map[string]any
	_ = json.Unmarshal([]byte(inb.Settings), &doc)
	existing, _ := doc["clients"].([]any)
	for _, cl := range clients {
		existing = append(existing, cl)
	}
	doc["clients"] = existing
	raw, _ := json.Marshal(doc)
	inb.Settings = string(raw)
}

func parseSettingsClients(t *testing.T, settings string) []map[string]any {
	t.Helper()
	var doc struct {
		Clients []map[string]any `json:"clients"`
	}
	if err := json.Unmarshal([]byte(settings), &doc); err != nil {
		t.Fatalf("parse clients from %q: %v", settings, err)
	}
	return doc.Clients
}

func TestPanelXUISettingsValidationAndRedaction(t *testing.T) {
	p := newTestPanel(t, true)
	expectStatus(t, "login", p.login(testAdminUser, testAdminPass, ""), http.StatusOK)

	// Default settings include a redacted XUI block and never a password.
	resp := p.request(http.MethodGet, "/panel/api/settings", nil)
	expectStatus(t, "get settings", resp, http.StatusOK)
	settings := resp.obj(t)["settings"].(map[string]any)
	xui := settings["xui"].(map[string]any)
	if _, hasPass := xui["password"]; hasPass {
		t.Fatalf("settings leaked password field: %+v", xui)
	}
	if xui["has_password"] != false || xui["enabled"] != false {
		t.Fatalf("unexpected default xui settings: %+v", xui)
	}

	bad := []map[string]any{
		{"url": "ftp://panel.example.com", "username": "admin", "password": "x", "enabled": true},
		{"url": "http://panel.example.com", "username": "", "password": "x", "enabled": true},
		{"url": "http://panel.example.com", "username": "admin", "password": "", "enabled": true},
		{"url": "http://panel.example.com", "username": "admin", "password": "x", "web_base_path": "../etc"},
		{"url": "http://panel.example.com", "username": "admin", "password": "x", "protocol": "trojan"},
		{"url": "http://panel.example.com", "username": "admin", "password": "x", "domain": "bad domain!"},
	}
	for i, body := range bad {
		resp = p.request(http.MethodPut, "/panel/api/xui/settings", body)
		if resp.status != http.StatusBadRequest {
			t.Errorf("bad xui settings #%d: status %d body %s", i, resp.status, resp.text())
		}
	}

	resp = p.request(http.MethodPut, "/panel/api/xui/settings", map[string]any{
		"url": "http://panel.example.com/", "username": "admin", "password": "s3cret-pass",
		"web_base_path": "/secret-panel/", "enabled": true, "auto_create": true,
		"domain": "Iran.Example.com", "protocol": "vless",
	})
	expectStatus(t, "save xui settings", resp, http.StatusOK)
	body := resp.obj(t)["settings"].(map[string]any)
	if body["has_password"] != true || body["enabled"] != true || body["auto_create"] != true {
		t.Fatalf("unexpected saved xui settings: %+v", body)
	}
	if _, hasPass := body["password"]; hasPass {
		t.Fatalf("update response leaked password: %+v", body)
	}
	if body["url"] != "http://panel.example.com" || body["web_base_path"] != "secret-panel" || body["domain"] != "iran.example.com" {
		t.Fatalf("settings not normalized: %+v", body)
	}
	stored := p.store.Settings().XUI
	if stored.Password != "s3cret-pass" || !stored.Enabled || !stored.AutoCreate {
		t.Fatalf("stored xui settings mismatch: %+v", stored)
	}

	// Updating without a password preserves the stored one; changing username
	// with an empty password should not wipe it.
	resp = p.request(http.MethodPut, "/panel/api/xui/settings", map[string]any{"auto_create": false})
	expectStatus(t, "partial xui update", resp, http.StatusOK)
	if p.store.Settings().XUI.Password != "s3cret-pass" || p.store.Settings().XUI.AutoCreate {
		t.Fatalf("partial update lost credentials or ignored flag")
	}
	// Expose password through the API only when explicitly requested with the
	// clear_password flag.
	resp = p.request(http.MethodPut, "/panel/api/xui/settings", map[string]any{"clear_password": true, "enabled": false})
	expectStatus(t, "clear password", resp, http.StatusOK)
	if p.store.Settings().XUI.Password != "" {
		t.Fatalf("password should be cleared")
	}
}

func TestPanelXUIInboundAndClientManagement(t *testing.T) {
	fake, xuiSrv := newFakeXUIPanel(t)
	p := newTestPanel(t, true)
	expectStatus(t, "login", p.login(testAdminUser, testAdminPass, ""), http.StatusOK)

	resp := p.request(http.MethodPut, "/panel/api/xui/settings", map[string]any{
		"url": xuiSrv.URL, "username": "admin", "password": "s3cret-pass",
		"enabled": true, "auto_create": false,
	})
	expectStatus(t, "save xui", resp, http.StatusOK)

	// Connection test lists inbounds.
	resp = p.request(http.MethodPost, "/panel/api/xui/test", map[string]any{})
	expectStatus(t, "xui test", resp, http.StatusOK)
	if resp.obj(t)["success"] != true || int(resp.obj(t)["inbounds_count"].(float64)) != 0 {
		t.Fatalf("unexpected test response: %s", resp.text())
	}

	// Bad credentials must fail cleanly.
	resp = p.request(http.MethodPost, "/panel/api/xui/test", map[string]any{"password": "wrong"})
	if resp.status != http.StatusBadGateway {
		t.Fatalf("wrong credentials: status %d body %s", resp.status, resp.text())
	}

	// Build a VLESS+REALITY inbound via the API.
	resp = p.request(http.MethodPost, "/panel/api/xui/inbounds", map[string]any{
		"build": map[string]any{
			"port": 20443, "remark": "manual-test", "tag": "manual-tag",
			"email": "manual@example.com", "sni": "www.cloudflare.com",
			"private_key": "priv-key", "short_id": "ab12", "xhttp": true, "path": "/xhttp",
		},
	})
	expectStatus(t, "create inbound", resp, http.StatusCreated)
	inboundID := int(resp.obj(t)["id"].(float64))
	if inboundID != 1 {
		t.Fatalf("unexpected inbound id %d", inboundID)
	}
	fake.mu.Lock()
	created := *fake.inbounds[1]
	fake.mu.Unlock()
	if created.Port != 20443 || created.Protocol != "vless" || created.Remark != "manual-test" {
		t.Fatalf("unexpected created inbound: %+v", created)
	}
	clients := parseSettingsClients(t, created.Settings)
	if len(clients) != 1 || clients[0]["email"] != "manual@example.com" || clients[0]["flow"] != "" {
		t.Fatalf("unexpected created clients: %+v", clients)
	}

	// Manual JSON creation validates both settings and stream_settings.
	resp = p.request(http.MethodPost, "/panel/api/xui/inbounds", map[string]any{
		"port": 20444, "remark": "raw", "settings": "{bad", "stream_settings": "{}",
	})
	expectStatus(t, "bad raw inbound", resp, http.StatusBadRequest)
	resp = p.request(http.MethodPost, "/panel/api/xui/inbounds", map[string]any{
		"port": 20444, "protocol": "vless", "remark": "raw",
		"settings":        `{"clients":[],"decryption":"none"}`,
		"stream_settings": `{"network":"tcp","security":"none"}`,
	})
	expectStatus(t, "raw inbound", resp, http.StatusCreated)
	resp = p.request(http.MethodGet, "/panel/api/xui/inbounds", nil)
	expectStatus(t, "list inbounds", resp, http.StatusOK)
	if int(resp.obj(t)["count"].(float64)) != 2 {
		t.Fatalf("expected 2 inbounds: %s", resp.text())
	}

	// Add and delete a client.
	resp = p.request(http.MethodPost, "/panel/api/xui/inbounds/1/clients", map[string]any{
		"email": "new-user@example.com", "flow": "xtls-rprx-vision",
	})
	expectStatus(t, "add client", resp, http.StatusCreated)
	clientObj := resp.obj(t)["client"].(map[string]any)
	clientID := clientObj["id"].(string)
	if len(clientID) < 30 || !strings.Contains(clientID, "-") {
		t.Fatalf("expected generated UUID client id, got %q", clientID)
	}
	fake.mu.Lock()
	clientCount := len(parseSettingsClients(t, fake.inbounds[1].Settings))
	fake.mu.Unlock()
	if clientCount != 2 {
		t.Fatalf("expected 2 clients in inbound, got %d", clientCount)
	}
	resp = p.request(http.MethodPost, "/panel/api/xui/inbounds/1/clients", map[string]any{
		"email": "bad email with spaces",
	})
	expectStatus(t, "bad client email", resp, http.StatusBadRequest)
	resp = p.request(http.MethodDelete, "/panel/api/xui/inbounds/1/clients/"+clientID, nil)
	expectStatus(t, "delete client", resp, http.StatusOK)
	fake.mu.Lock()
	clientCount = len(parseSettingsClients(t, fake.inbounds[1].Settings))
	fake.mu.Unlock()
	if clientCount != 1 {
		t.Fatalf("expected 1 client after delete, got %d", clientCount)
	}
	resp = p.request(http.MethodDelete, "/panel/api/xui/inbounds/2", nil)
	expectStatus(t, "delete inbound", resp, http.StatusOK)
	fake.mu.Lock()
	remaining := len(fake.inbounds)
	fake.mu.Unlock()
	if remaining != 1 {
		t.Fatalf("expected 1 inbound after delete, got %d", remaining)
	}
	// Invalid IDs are rejected.
	resp = p.request(http.MethodDelete, "/panel/api/xui/inbounds/abc", nil)
	expectStatus(t, "bad inbound id", resp, http.StatusBadRequest)
}

func TestPanelXUIAutoInboundFallbackAndLocalFallback(t *testing.T) {
	fake, xuiSrv := newFakeXUIPanel(t)
	p := newTestPanel(t, true)
	expectStatus(t, "login", p.login(testAdminUser, testAdminPass, ""), http.StatusOK)

	fakeAgent := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/apply") {
			var req model.ApplyRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": map[string]any{
					"id": req.Tunnel.ID, "engine": req.Tunnel.Engine, "active": true,
					"status": model.StatusRunning, "message": "agent applied", "target_port": req.Tunnel.TargetPort,
				},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer fakeAgent.Close()

	resp := p.request(http.MethodPost, "/panel/api/nodes", map[string]any{
		"name": "XUI Node", "public_ip": "198.51.100.20", "agent_url": fakeAgent.URL,
	})
	expectStatus(t, "create node", resp, http.StatusCreated)
	nodeID := resp.obj(t)["node"].(map[string]any)["id"].(string)

	// Enable 3x-ui with auto-create.
	resp = p.request(http.MethodPut, "/panel/api/xui/settings", map[string]any{
		"url": xuiSrv.URL, "username": "admin", "password": "s3cret-pass",
		"enabled": true, "auto_create": true, "domain": "iran.example.com",
	})
	expectStatus(t, "enable xui", resp, http.StatusOK)

	resp = p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Xray Auto", "node_id": nodeID, "engine": "xray", "protocol": "tcp",
		"public_port": 19443, "target_port": 10443, "auto_start": false, "enabled": true,
	})
	expectStatus(t, "create xray tunnel", resp, http.StatusCreated)
	tun := resp.obj(t)["tunnel"].(map[string]any)
	tunnelID := tun["id"].(string)
	ec := tun["engine_config"].(map[string]any)
	tunnelUUID := ec["uuid"].(string)
	privateKey := ec["private_key"].(string)
	shortID := ec["short_id"].(string)
	serverName := ec["server_name"].(string)

	// First apply: inbound is missing -> auto-created in 3x-ui with the tunnel's
	// own keys, port and client UUID, and the tunnel becomes xui_managed.
	resp = p.request(http.MethodPost, "/panel/api/tunnels/"+tunnelID+"/apply", nil)
	expectStatus(t, "apply xray tunnel", resp, http.StatusOK)
	out := resp.obj(t)
	apply := out["apply"].(map[string]any)
	if apply["ok"] != true {
		t.Fatalf("apply failed: %+v", apply)
	}
	view := out["tunnel"].(map[string]any)
	if view["xui_managed"] != true || int(view["xui_inbound_id"].(float64)) != 1 {
		t.Fatalf("tunnel should be xui_managed with inbound 1: %+v", view)
	}
	fake.mu.Lock()
	if fake.creates != 1 || len(fake.inbounds) != 1 {
		fake.mu.Unlock()
		t.Fatalf("expected exactly one created inbound, creates=%d total=%d", fake.creates, len(fake.inbounds))
	}
	inb := *fake.inbounds[1]
	fake.mu.Unlock()
	if inb.Port != 10443 || inb.Protocol != "vless" || inb.Remark != "SpeedvpnNew" {
		t.Fatalf("auto-created inbound mismatch: %+v", inb)
	}
	if inb.Tag != "inbound-1" {
		t.Fatalf("fake should model 3x-ui v2 tag rewrite, got %q", inb.Tag)
	}
	clients := parseSettingsClients(t, inb.Settings)
	if len(clients) != 1 || clients[0]["id"] != tunnelUUID || clients[0]["email"] != "svp-"+tunnelID || clients[0]["flow"] != "xtls-rprx-vision" {
		t.Fatalf("auto-created client mismatch: %+v", clients)
	}
	var stream map[string]any
	if err := json.Unmarshal([]byte(inb.StreamSettings), &stream); err != nil {
		t.Fatalf("parse stream settings: %v", err)
	}
	if stream["network"] != "tcp" || stream["security"] != "reality" {
		t.Fatalf("unexpected stream: %+v", stream)
	}
	reality := stream["realitySettings"].(map[string]any)
	if reality["privateKey"] != privateKey || reality["dest"] != serverName+":443" {
		t.Fatalf("reality settings do not match tunnel keys: %+v", reality)
	}
	sns := reality["serverNames"].([]any)
	sids := reality["shortIds"].([]any)
	if len(sns) != 1 || sns[0] != serverName || len(sids) != 1 || sids[0] != shortID {
		t.Fatalf("reality names/shortId mismatch: %+v", reality)
	}

	// Second apply reuses the found inbound (matched by remark even though
	// 3x-ui rewrote the tag) and does not duplicate either inbound or client.
	resp = p.request(http.MethodPost, "/panel/api/tunnels/"+tunnelID+"/apply", nil)
	expectStatus(t, "re-apply xray tunnel", resp, http.StatusOK)
	fake.mu.Lock()
	createsAfter := fake.creates
	inbAfter := *fake.inbounds[1]
	fake.mu.Unlock()
	if createsAfter != 1 {
		t.Fatalf("second apply should not create another inbound (creates=%d)", createsAfter)
	}
	if got := len(parseSettingsClients(t, inbAfter.Settings)); got != 1 {
		t.Fatalf("second apply duplicated client (count=%d)", got)
	}

	// Direct Download tunnel creates an XHTTP inbound with an empty-flow client.
	resp = p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Xray Direct", "node_id": nodeID, "engine": "xray", "protocol": "tcp",
		"public_port": 19444, "target_port": 18443, "auto_start": false, "enabled": true,
		"engine_config": map[string]any{"direct_download": true},
	})
	expectStatus(t, "create direct xray tunnel", resp, http.StatusCreated)
	directTun := resp.obj(t)["tunnel"].(map[string]any)
	directID := directTun["id"].(string)
	directCfg := directTun["engine_config"].(map[string]any)
	directPublicKey := directCfg["public_key"].(string)
	directPrivateKey := directCfg["private_key"].(string)
	resp = p.request(http.MethodPost, "/panel/api/tunnels/"+directID+"/apply", nil)
	expectStatus(t, "apply direct xray tunnel", resp, http.StatusOK)
	fake.mu.Lock()
	if len(fake.inbounds) != 2 {
		fake.mu.Unlock()
		t.Fatalf("expected second inbound for direct tunnel, have %d", len(fake.inbounds))
	}
	directInb := *fake.inbounds[2]
	fake.mu.Unlock()
	if directInb.Port != 18443 {
		t.Fatalf("direct inbound port = %d, want 18443", directInb.Port)
	}
	if directInb.Remark != "SpeedvpnNew2" {
		t.Fatalf("second auto-created inbound should be numbered SpeedvpnNew2, got %q", directInb.Remark)
	}
	directStream := map[string]any{}
	_ = json.Unmarshal([]byte(directInb.StreamSettings), &directStream)
	if directStream["network"] != "xhttp" {
		t.Fatalf("direct inbound should use xhttp: %+v", directStream)
	}
	directClients := parseSettingsClients(t, directInb.Settings)
	if len(directClients) != 1 || directClients[0]["flow"] != "" {
		t.Fatalf("xhttp client must have empty flow: %+v", directClients)
	}
	// Direct download inbounds carry the full XHTTP + REALITY configuration:
	// path "/", mode "auto", downloadSettings pointed at the foreign node,
	// sockopt bbr and externalProxy pointed at the Iran hub.
	if directStream["security"] != "reality" {
		t.Fatalf("direct inbound should use reality: %+v", directStream)
	}
	directReality := directStream["realitySettings"].(map[string]any)
	if directReality["target"] != serverName+":443" || directReality["dest"] != serverName+":443" {
		t.Fatalf("direct reality target/dest mismatch: %+v", directReality)
	}
	if rset, _ := directReality["settings"].(map[string]any); rset["fingerprint"] != "chrome" || rset["spiderX"] != "/" || rset["publicKey"] == "" {
		t.Fatalf("direct reality client settings mismatch: %+v", directReality["settings"])
	}
	if sock, _ := directStream["sockopt"].(map[string]any); sock["tcpcongestion"] != "bbr" {
		t.Fatalf("direct inbound sockopt should use bbr: %+v", directStream["sockopt"])
	}
	directXHTTP := directStream["xhttpSettings"].(map[string]any)
	if directXHTTP["path"] != "/" || directXHTTP["mode"] != "auto" {
		t.Fatalf("direct inbound XHTTP path/mode mismatch: %+v", directXHTTP)
	}
	dl, _ := directXHTTP["downloadSettings"].(map[string]any)
	if dl["address"] != "198.51.100.20" || int(dl["port"].(float64)) != 18443 || dl["network"] != "xhttp" || dl["security"] != "reality" {
		t.Fatalf("downloadSettings mismatch: %+v", dl)
	}
	dlReality, _ := dl["realitySettings"].(map[string]any)
	if directReality["privateKey"] != directPrivateKey {
		t.Fatalf("direct inbound should use the direct tunnel's key: %+v", directReality["privateKey"])
	}
	if dlReality["fingerprint"] != "chrome" || dlReality["spiderX"] != "/" || dlReality["password"] != directPublicKey {
		t.Fatalf("downloadSettings reality mismatch: %+v", dlReality)
	}
	if dlReality["serverName"] != directCfg["server_name"] || dlReality["shortId"] != directCfg["short_id"] {
		t.Fatalf("downloadSettings reality SNI/shortId mismatch: %+v", dlReality)
	}
	dlXHTTP, _ := dl["xhttpSettings"].(map[string]any)
	if dlXHTTP["path"] != "/" || dlXHTTP["mode"] != "auto" {
		t.Fatalf("downloadSettings xhttp mismatch: %+v", dlXHTTP)
	}
	eps, _ := directStream["externalProxy"].([]any)
	if len(eps) != 1 {
		t.Fatalf("expected one externalProxy entry: %+v", directStream["externalProxy"])
	}
	ep := eps[0].(map[string]any)
	if ep["dest"] != "203.0.113.10" || int(ep["port"].(float64)) != 19444 || ep["forceTls"] != "same" || ep["remark"] != "Iran" {
		t.Fatalf("externalProxy mismatch: %+v", ep)
	}

	// 3x-ui unreachable -> apply must fall back to the local Xray process with
	// a clear warning and surface the error in the tunnel view.
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()
	resp = p.request(http.MethodPut, "/panel/api/xui/settings", map[string]any{
		"url": deadURL, "username": "admin", "password": "s3cret-pass",
	})
	expectStatus(t, "point xui to dead server", resp, http.StatusOK)
	resp = p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Xray Fallback", "node_id": nodeID, "engine": "xray", "protocol": "tcp",
		"public_port": 19445, "target_port": 19446, "auto_start": false, "enabled": true,
	})
	expectStatus(t, "create fallback tunnel", resp, http.StatusCreated)
	fallbackID := resp.obj(t)["tunnel"].(map[string]any)["id"].(string)
	resp = p.request(http.MethodPost, "/panel/api/tunnels/"+fallbackID+"/apply", nil)
	expectStatus(t, "apply fallback tunnel", resp, http.StatusOK)
	out = resp.obj(t)
	apply = out["apply"].(map[string]any)
	if apply["ok"] != true {
		t.Fatalf("fallback apply should still succeed with local xray: %+v", apply)
	}
	warnings, _ := apply["warnings"].([]any)
	xuiWarn := false
	for _, w := range warnings {
		if s, ok := w.(string); ok && strings.Contains(s, "3x-ui") {
			xuiWarn = true
		}
	}
	if !xuiWarn {
		t.Fatalf("missing xui fallback warning: %+v", warnings)
	}
	fbView := out["tunnel"].(map[string]any)
	if fbView["xui_managed"] == true {
		t.Fatalf("fallback tunnel must not be marked xui_managed: %+v", fbView)
	}
	if msg, _ := fbView["xui_last_error"].(string); msg == "" {
		t.Fatalf("fallback tunnel should expose xui_last_error: %+v", fbView)
	}
	stored, _ := p.store.Tunnel(fallbackID)
	if stored.EngineConfig["xui_managed"] == true {
		t.Fatalf("stored fallback tunnel should not be xui_managed")
	}
	if p.srv.mgr == nil {
		t.Fatal("manager missing")
	}

	// POST /api/xui/ensure works with working 3x-ui and turns the tunnel managed.
	resp = p.request(http.MethodPut, "/panel/api/xui/settings", map[string]any{
		"url": xuiSrv.URL, "username": "admin", "password": "s3cret-pass",
	})
	expectStatus(t, "restore xui url", resp, http.StatusOK)
	resp = p.request(http.MethodPost, "/panel/api/xui/ensure", map[string]any{"tunnel_id": fallbackID})
	expectStatus(t, "xui ensure", resp, http.StatusOK)
	ensureOut := resp.obj(t)
	xuiRes := ensureOut["xui"].(map[string]any)
	if xuiRes["managed"] != true || xuiRes["created"] != true {
		t.Fatalf("unexpected ensure result: %+v", xuiRes)
	}
	fake.mu.Lock()
	total := len(fake.inbounds)
	fake.mu.Unlock()
	if total != 3 {
		t.Fatalf("expected 3 inbounds after ensure, got %d", total)
	}
	fbView = ensureOut["tunnel"].(map[string]any)
	if fbView["xui_managed"] != true || fbView["xui_last_error"] != nil {
		t.Fatalf("ensure should clear previous error and mark managed: %+v", fbView)
	}
	ecView := fbView["engine_config"].(map[string]any)
	if ecView["xui_inbound_remark"] != "SpeedvpnNew3" {
		t.Fatalf("third inbound should be numbered SpeedvpnNew3, got %v", ecView["xui_inbound_remark"])
	}
	if ecView["xui_domain"] != "iran.example.com" {
		t.Fatalf("resolved domain not persisted: %v", ecView["xui_domain"])
	}
	if ecView["xui_client_email"] != "svp-"+fallbackID || ecView["xui_tag"] == "" {
		t.Fatalf("resolved client/tag not persisted: %+v", ecView)
	}
	fake.mu.Lock()
	third := *fake.inbounds[3]
	fake.mu.Unlock()
	if third.Remark != "SpeedvpnNew3" || third.Port != 19446 {
		t.Fatalf("third inbound mismatch: %+v", third)
	}

	// Xray version status and install via the panel's own API.
	resp = p.request(http.MethodGet, "/panel/api/xui/xray/versions", nil)
	expectStatus(t, "xray versions", resp, http.StatusOK)
	verOut := resp.obj(t)
	if verOut["panel"] != "3x-ui" {
		t.Fatalf("expected 3x-ui panel label: %s", resp.text())
	}
	xr := verOut["xray"].(map[string]any)
	if xr["latest"] != "v26.13.1" || xr["outdated"] != true {
		t.Fatalf("unexpected xray status: %s", resp.text())
	}
	resp = p.request(http.MethodPost, "/panel/api/xui/xray/install", map[string]any{})
	expectStatus(t, "xray install", resp, http.StatusOK)
	if resp.obj(t)["version"] != "v26.13.1" || resp.obj(t)["panel"] != "3x-ui" {
		t.Fatalf("missing installed version/panel: %s", resp.text())
	}
	fake.mu.Lock()
	installed := append([]string(nil), fake.installed...)
	fake.mu.Unlock()
	if len(installed) != 1 || installed[0] != "v26.13.1" {
		t.Fatalf("expected latest xray install, got %v", installed)
	}
	resp = p.request(http.MethodPost, "/panel/api/xui/xray/install", map[string]any{"version": "../bad"})
	expectStatus(t, "bad xray version", resp, http.StatusBadRequest)
}

func TestXUISpecHostResolutionAndDefaults(t *testing.T) {
	base := model.Tunnel{ID: "tun_x", Name: "T", Engine: model.EngineXray, Protocol: "tcp", TargetPort: 10443}

	// Legacy tunnel without Xray keys: defaults are generated automatically and
	// the panel URL hostname (non-IP) seeds the host.
	spec, err := xuiSpecForTunnel(base, model.XUISettings{URL: "https://panel.example.com:2053/secret"}, 0, false, "", "", "")
	if err != nil {
		t.Fatalf("spec with defaults: %v", err)
	}
	if spec.Remark != "SpeedvpnNew" || spec.Tag != "speedvpn-tun_x" || spec.Email != "svp-tun_x" || spec.Mode != "auto" {
		t.Fatalf("unexpected naming: %+v", spec)
	}
	if spec.Host != "panel.example.com" {
		t.Fatalf("expected panel hostname fallback, got %q", spec.Host)
	}
	if spec.ClientUUID == "" || spec.PrivateKey == "" || spec.PublicKey == "" || spec.ShortID == "" || spec.SNI == "" {
		t.Fatalf("missing generated xray defaults: %+v", spec)
	}

	// Explicit settings.Domain wins over everything.
	spec, _ = xuiSpecForTunnel(base, model.XUISettings{URL: "https://panel.example.com", Domain: "iran.example.com"}, 0, false, "owned.example.com", "", "")
	if spec.Host != "iran.example.com" {
		t.Fatalf("explicit domain should win, got %q", spec.Host)
	}

	// Owned inbound host wins over the panel URL hostname.
	spec, _ = xuiSpecForTunnel(base, model.XUISettings{URL: "https://panel.example.com"}, 5, true, "owned.example.com", "", "")
	if spec.Host != "owned.example.com" || !spec.PreferredOwned || spec.PreferredID != 5 {
		t.Fatalf("owned inbound host resolution mismatch: %+v", spec)
	}

	// IP-only panel URLs are skipped; the tunnel SNI is used.
	withSNI := base
	withSNI.EngineConfig = map[string]any{"server_name": "cdn.example.net", "flow": "xtls-rprx-vision"}
	spec, _ = xuiSpecForTunnel(withSNI, model.XUISettings{URL: "http://1.2.3.4:2053"}, 0, false, "", "", "")
	if spec.Host != "cdn.example.net" {
		t.Fatalf("expected SNI fallback, got %q", spec.Host)
	}

	// Direct download: XHTTP, empty flow and normalized path, plus the foreign
	// node download leg and the Iran externalProxy endpoint.
	direct := base
	direct.PublicPort = 19444
	direct.EngineConfig = map[string]any{"direct_download": true, "path": "dl"}
	spec, _ = xuiSpecForTunnel(direct, model.XUISettings{URL: "http://1.2.3.4:2053"}, 0, false, "", "198.51.100.20", "203.0.113.10")
	if spec.Flow != "" || !spec.XHTTP || spec.Path != "/dl" || spec.Mode != "auto" {
		t.Fatalf("unexpected direct download spec: %+v", spec)
	}
	if spec.DownloadAddr != "198.51.100.20" || spec.DownloadPort != 10443 {
		t.Fatalf("unexpected download leg: %+v", spec)
	}
	if spec.ExternalProxyDest != "203.0.113.10" || spec.ExternalProxyPort != 19444 || spec.ExternalProxyRemark != "Iran" {
		t.Fatalf("unexpected external proxy: %+v", spec)
	}

	// New direct download tunnels default to path "/" so the inbound and the
	// panel share links use identical XHTTP settings.
	fresh := base
	fresh.EngineConfig = map[string]any{"direct_download": true}
	spec, _ = xuiSpecForTunnel(fresh, model.XUISettings{URL: "http://1.2.3.4:2053"}, 0, false, "", "", "")
	if spec.Path != "/" || spec.Mode != "auto" {
		t.Fatalf("expected default XHTTP path / and mode auto, got %+v", spec)
	}
}

func TestPanelXUIEnsureWithAlirezaPanel(t *testing.T) {
	var mu sync.Mutex
	inbounds := map[int64]*model.XUIInbound{}
	nextID := int64(1)
	var createdRemarks []string
	okJSON := func(w http.ResponseWriter, obj any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "msg": "", "obj": obj})
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/secretpath/csrf-token", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	mux.HandleFunc("/secretpath/panel/", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	mux.HandleFunc("/secretpath/login", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Username, Password string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Username != "admin" || in.Password != "secret" {
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "msg": "bad credentials"})
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "x-ui", Value: "ali-sess", Path: "/"})
		okJSON(w, nil)
	})
	authed := func(w http.ResponseWriter, r *http.Request) bool {
		c, err := r.Cookie("x-ui")
		if err != nil || c.Value != "ali-sess" {
			w.WriteHeader(http.StatusUnauthorized)
			return false
		}
		return true
	}
	mux.HandleFunc("/secretpath/xui/API/inbounds/get/", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/secretpath/xui/API/inbounds/get/"), 10, 64)
		mu.Lock()
		inb := inbounds[id]
		mu.Unlock()
		if inb == nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"success": false, "msg": "not found"})
			return
		}
		okJSON(w, inb)
	})
	mux.HandleFunc("/secretpath/xui/API/inbounds/add", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		var inb model.XUIInbound
		_ = json.NewDecoder(r.Body).Decode(&inb)
		mu.Lock()
		defer mu.Unlock()
		inb.ID = nextID
		nextID++
		inb.Tag = "inbound-" + strconv.Itoa(inb.Port)
		inbounds[inb.ID] = &inb
		createdRemarks = append(createdRemarks, inb.Remark)
		okJSON(w, inb)
	})
	mux.HandleFunc("/secretpath/xui/API/inbounds/update/", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/secretpath/xui/API/inbounds/update/"), 10, 64)
		var inb model.XUIInbound
		_ = json.NewDecoder(r.Body).Decode(&inb)
		mu.Lock()
		defer mu.Unlock()
		inb.ID = id
		inb.Tag = "inbound-" + strconv.Itoa(inb.Port)
		inbounds[id] = &inb
		okJSON(w, nil)
	})
	mux.HandleFunc("/secretpath/xui/API/inbounds/", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		list := make([]model.XUIInbound, 0, len(inbounds))
		for _, inb := range inbounds {
			list = append(list, *inb)
		}
		okJSON(w, list)
	})
	aliSrv := httptest.NewServer(mux)
	defer aliSrv.Close()

	fakeAgent := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/apply") {
			var req model.ApplyRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": map[string]any{
				"id": req.Tunnel.ID, "engine": req.Tunnel.Engine, "active": true,
				"status": model.StatusRunning, "message": "agent applied", "target_port": req.Tunnel.TargetPort,
			}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer fakeAgent.Close()

	p := newTestPanel(t, true)
	expectStatus(t, "login", p.login(testAdminUser, testAdminPass, ""), http.StatusOK)
	resp := p.request(http.MethodPost, "/panel/api/nodes", map[string]any{
		"name": "Ali Node", "public_ip": "198.51.100.30", "agent_url": fakeAgent.URL,
	})
	expectStatus(t, "create node", resp, http.StatusCreated)
	nodeID := resp.obj(t)["node"].(map[string]any)["id"].(string)

	// Only URL (with the secret path pasted in), username and password are
	// required: auto_create defaults to on when enabling and domain stays empty.
	resp = p.request(http.MethodPut, "/panel/api/xui/settings", map[string]any{
		"url": aliSrv.URL + "/secretpath", "username": "admin", "password": "secret", "enabled": true,
	})
	expectStatus(t, "save alireza settings", resp, http.StatusOK)
	saved := resp.obj(t)["settings"].(map[string]any)
	if saved["auto_create"] != true || saved["domain"] != "" {
		t.Fatalf("expected auto_create default on and empty domain: %+v", saved)
	}

	// Connection test reports the detected panel family.
	resp = p.request(http.MethodPost, "/panel/api/xui/test", map[string]any{})
	expectStatus(t, "alireza test", resp, http.StatusOK)
	if resp.obj(t)["panel"] != "x-ui" {
		t.Fatalf("expected detected x-ui panel: %s", resp.text())
	}

	for i, name := range []string{"Ali One", "Ali Two"} {
		resp = p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
			"name": name, "node_id": nodeID, "engine": "xray", "protocol": "tcp",
			"public_port": 19500 + i, "target_port": 10500 + i, "auto_start": false, "enabled": true,
		})
		expectStatus(t, "create tunnel", resp, http.StatusCreated)
		tid := resp.obj(t)["tunnel"].(map[string]any)["id"].(string)
		resp = p.request(http.MethodPost, "/panel/api/tunnels/"+tid+"/apply", nil)
		expectStatus(t, "apply tunnel", resp, http.StatusOK)
		apply := resp.obj(t)["apply"].(map[string]any)
		if apply["ok"] != true {
			t.Fatalf("alireza apply failed: %+v", apply)
		}
		view := resp.obj(t)["tunnel"].(map[string]any)
		if view["xui_managed"] != true {
			t.Fatalf("tunnel %d should be managed by x-ui: %+v", i, view)
		}
		ec := view["engine_config"].(map[string]any)
		wantRemark := "SpeedvpnNew"
		if i == 1 {
			wantRemark = "SpeedvpnNew2"
		}
		if ec["xui_inbound_remark"] != wantRemark {
			t.Fatalf("tunnel %d remark = %v, want %s", i, ec["xui_inbound_remark"], wantRemark)
		}
		if ec["xui_domain"] != "www.cloudflare.com" {
			t.Fatalf("tunnel %d domain = %v, want SNI fallback", i, ec["xui_domain"])
		}
	}
	mu.Lock()
	remarks := append([]string(nil), createdRemarks...)
	mu.Unlock()
	if len(remarks) != 2 || remarks[0] != "SpeedvpnNew" || remarks[1] != "SpeedvpnNew2" {
		t.Fatalf("unexpected created remarks on alireza panel: %v", remarks)
	}
}

func TestPanelXUINewTunnelGetsFreshInboundIgnoringSharedInboundID(t *testing.T) {
	fake, xuiSrv := newFakeXUIPanel(t)
	// Pre-existing inbound #1: the legacy account-level settings.InboundID
	// pointed every new tunnel here. New tunnels must never attach to it.
	fake.nextID = 2
	fake.inbounds[1] = &model.XUIInbound{
		ID: 1, Port: 10443, Protocol: "vless", Remark: "SpeedvpnNew", Tag: "inbound-1", Listen: "0.0.0.0", Enable: true,
		Settings:       `{"clients":[{"id":"99999999-9999-4999-8999-999999999999","email":"old-user","enable":true,"flow":"xtls-rprx-vision"}],"decryption":"none","fallbacks":[]}`,
		StreamSettings: `{"network":"tcp","security":"reality","realitySettings":{"show":false,"dest":"old.example.com:443","serverNames":["old.example.com"],"privateKey":"old-key","shortIds":["abcd"]}}`,
		Sniffing:       `{"enabled":true,"destOverride":["http","tls","quic"]}`,
	}
	const oldStream = `{"network":"tcp","security":"reality","realitySettings":{"show":false,"dest":"old.example.com:443","serverNames":["old.example.com"],"privateKey":"old-key","shortIds":["abcd"]}}`

	fakeAgent := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/apply") {
			var req model.ApplyRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": map[string]any{
					"id": req.Tunnel.ID, "engine": req.Tunnel.Engine, "active": true,
					"status": model.StatusRunning, "message": "agent applied", "target_port": req.Tunnel.TargetPort,
				},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer fakeAgent.Close()

	p := newTestPanel(t, true)
	expectStatus(t, "login", p.login(testAdminUser, testAdminPass, ""), http.StatusOK)
	resp := p.request(http.MethodPost, "/panel/api/nodes", map[string]any{
		"name": "Node", "public_ip": "198.51.100.20", "agent_url": fakeAgent.URL,
	})
	expectStatus(t, "create node", resp, http.StatusCreated)
	nodeID := resp.obj(t)["node"].(map[string]any)["id"].(string)

	resp = p.request(http.MethodPut, "/panel/api/xui/settings", map[string]any{
		"url": xuiSrv.URL, "username": "admin", "password": "s3cret-pass",
		"enabled": true, "auto_create": true, "inbound_id": 1,
	})
	expectStatus(t, "enable xui with legacy inbound_id", resp, http.StatusOK)
	if got := p.store.Settings().XUI.InboundID; got != 1 {
		t.Fatalf("legacy inbound_id should stay stored for compatibility, got %d", got)
	}

	resp = p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Xray Auto", "node_id": nodeID, "engine": "xray", "protocol": "tcp",
		"public_port": 19445, "target_port": 11443, "auto_start": false, "enabled": true,
	})
	expectStatus(t, "create xray tunnel", resp, http.StatusCreated)
	tun := resp.obj(t)["tunnel"].(map[string]any)
	tunnelID := tun["id"].(string)
	tunnelUUID := tun["engine_config"].(map[string]any)["uuid"].(string)

	resp = p.request(http.MethodPost, "/panel/api/tunnels/"+tunnelID+"/apply", nil)
	expectStatus(t, "apply xray tunnel", resp, http.StatusOK)
	out := resp.obj(t)
	if apply := out["apply"].(map[string]any); apply["ok"] != true {
		t.Fatalf("apply failed: %+v", apply)
	}
	view := out["tunnel"].(map[string]any)
	if view["xui_managed"] != true || int(view["xui_inbound_id"].(float64)) != 2 {
		t.Fatalf("new tunnel should own brand-new inbound #2, not legacy #1: %+v", view)
	}

	fake.mu.Lock()
	creates := fake.creates
	total := len(fake.inbounds)
	created := *fake.inbounds[2]
	old := *fake.inbounds[1]
	fake.mu.Unlock()
	if creates != 1 || total != 2 {
		t.Fatalf("expected exactly one new inbound (creates=%d total=%d)", creates, total)
	}
	if old.Port != 10443 || old.Remark != "SpeedvpnNew" || old.StreamSettings != oldStream {
		t.Fatalf("legacy shared inbound must stay untouched: %+v", old)
	}
	oldClients := parseSettingsClients(t, old.Settings)
	if len(oldClients) != 1 || oldClients[0]["email"] != "old-user" {
		t.Fatalf("legacy inbound clients must stay untouched: %+v", oldClients)
	}
	if created.Remark != "SpeedvpnNew2" || created.Port != 11443 {
		t.Fatalf("fresh inbound mismatch: %+v", created)
	}
	newClients := parseSettingsClients(t, created.Settings)
	if len(newClients) != 1 || newClients[0]["email"] != "svp-"+tunnelID || newClients[0]["id"] != tunnelUUID {
		t.Fatalf("fresh inbound should contain only the new tunnel client: %+v", newClients)
	}
}

func TestPanelXUIBuildDefaultsAndAutoFilledBuild(t *testing.T) {
	fake, xuiSrv := newFakeXUIPanel(t)
	p := newTestPanel(t, true)
	expectStatus(t, "login", p.login(testAdminUser, testAdminPass, ""), http.StatusOK)

	resp := p.request(http.MethodPut, "/panel/api/xui/settings", map[string]any{
		"url": xuiSrv.URL, "username": "admin", "password": "s3cret-pass",
		"enabled": true, "auto_create": true, "domain": "iran.example.com",
	})
	expectStatus(t, "enable xui", resp, http.StatusOK)

	resp = p.request(http.MethodPost, "/panel/api/nodes", map[string]any{
		"name": "Node", "public_ip": "198.51.100.20",
	})
	expectStatus(t, "create node", resp, http.StatusCreated)
	nodeID := resp.obj(t)["node"].(map[string]any)["id"].(string)

	resp = p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Xray Direct", "node_id": nodeID, "engine": "xray", "protocol": "tcp",
		"public_port": 19444, "target_port": 18443, "auto_start": false, "enabled": true,
		"engine_config": map[string]any{"direct_download": true},
	})
	expectStatus(t, "create direct tunnel", resp, http.StatusCreated)
	direct := resp.obj(t)["tunnel"].(map[string]any)
	directID := direct["id"].(string)
	directCfg := direct["engine_config"].(map[string]any)
	directUUID := directCfg["uuid"].(string)
	directPriv := directCfg["private_key"].(string)
	directPub := directCfg["public_key"].(string)
	directSNI := directCfg["server_name"].(string)
	directShort := directCfg["short_id"].(string)

	// Tunnel-derived defaults expose everything the form needs without the
	// private key or the client UUID.
	resp = p.request(http.MethodGet, "/panel/api/xui/build-defaults?tunnel_id="+directID, nil)
	expectStatus(t, "build defaults from tunnel", resp, http.StatusOK)
	def := resp.obj(t)
	if int(def["port"].(float64)) != 18443 || def["remark"] != "SpeedvpnNew" || def["email"] != "svp-"+directID ||
		def["sni"] != directSNI || def["short_id"] != directShort || def["xhttp"] != true ||
		def["path"] != "/" || def["mode"] != "auto" || def["public_key"] != directPub ||
		def["download_addr"] != "198.51.100.20" || int(def["download_port"].(float64)) != 18443 ||
		def["external_proxy_dest"] != "203.0.113.10" || int(def["external_proxy_port"].(float64)) != 19444 ||
		def["external_proxy_remark"] != "Iran" || def["tunnel_id"] != directID {
		t.Fatalf("unexpected tunnel build defaults: %s", resp.text())
	}
	rawDef := strings.ToLower(resp.text())
	if strings.Contains(rawDef, "private_key") || strings.Contains(rawDef, directPriv) || strings.Contains(rawDef, strings.ToLower(directUUID)) {
		t.Fatalf("build defaults leaked private key or UUID: %s", resp.text())
	}

	// Build with only the tunnel ID: every key, client, download and external
	// proxy field must be filled server-side.
	resp = p.request(http.MethodPost, "/panel/api/xui/inbounds", map[string]any{
		"build": map[string]any{"tunnel_id": directID},
	})
	expectStatus(t, "auto build from tunnel", resp, http.StatusCreated)
	if int(resp.obj(t)["id"].(float64)) != 1 {
		t.Fatalf("unexpected built inbound id: %s", resp.text())
	}
	fake.mu.Lock()
	built := *fake.inbounds[1]
	fake.mu.Unlock()
	if built.Remark != "SpeedvpnNew" || built.Port != 18443 {
		t.Fatalf("built inbound mismatch: %+v", built)
	}
	builtClients := parseSettingsClients(t, built.Settings)
	if len(builtClients) != 1 || builtClients[0]["id"] != directUUID || builtClients[0]["email"] != "svp-"+directID || builtClients[0]["flow"] != "" {
		t.Fatalf("built client should come from the tunnel: %+v", builtClients)
	}
	var builtStream map[string]any
	if err := json.Unmarshal([]byte(built.StreamSettings), &builtStream); err != nil {
		t.Fatalf("parse built stream: %v", err)
	}
	builtReality := builtStream["realitySettings"].(map[string]any)
	if builtReality["privateKey"] != directPriv || builtReality["target"] != directSNI+":443" || builtReality["dest"] != directSNI+":443" {
		t.Fatalf("built reality mismatch: %+v", builtReality)
	}
	if rset, _ := builtReality["settings"].(map[string]any); rset["publicKey"] != directPub || rset["fingerprint"] != "chrome" || rset["spiderX"] != "/" {
		t.Fatalf("built reality client settings mismatch: %+v", builtReality["settings"])
	}
	builtXHTTP := builtStream["xhttpSettings"].(map[string]any)
	if builtXHTTP["path"] != "/" || builtXHTTP["mode"] != "auto" {
		t.Fatalf("built xhttp mismatch: %+v", builtXHTTP)
	}
	builtDL, _ := builtXHTTP["downloadSettings"].(map[string]any)
	if builtDL["address"] != "198.51.100.20" || int(builtDL["port"].(float64)) != 18443 || builtDL["network"] != "xhttp" || builtDL["security"] != "reality" {
		t.Fatalf("built downloadSettings mismatch: %+v", builtDL)
	}
	builtDLReality := builtDL["realitySettings"].(map[string]any)
	if builtDLReality["password"] != directPub || builtDLReality["serverName"] != directSNI || builtDLReality["shortId"] != directShort || builtDLReality["fingerprint"] != "chrome" || builtDLReality["spiderX"] != "/" {
		t.Fatalf("built downloadSettings reality mismatch: %+v", builtDLReality)
	}
	builtEPS, _ := builtStream["externalProxy"].([]any)
	if len(builtEPS) != 1 {
		t.Fatalf("built externalProxy missing: %+v", builtStream["externalProxy"])
	}
	builtEP := builtEPS[0].(map[string]any)
	if builtEP["dest"] != "203.0.113.10" || int(builtEP["port"].(float64)) != 19444 || builtEP["forceTls"] != "same" || builtEP["remark"] != "Iran" {
		t.Fatalf("built externalProxy mismatch: %+v", builtEP)
	}
	if sock, _ := builtStream["sockopt"].(map[string]any); sock["tcpcongestion"] != "bbr" {
		t.Fatalf("built sockopt mismatch: %+v", builtStream["sockopt"])
	}

	// Without a tunnel, defaults are still generated automatically.
	resp = p.request(http.MethodGet, "/panel/api/xui/build-defaults", nil)
	expectStatus(t, "generic build defaults", resp, http.StatusOK)
	gen := resp.obj(t)
	if int(gen["port"].(float64)) != 10443 || gen["remark"] != "SpeedvpnNew2" || gen["sni"] != "www.cloudflare.com" ||
		gen["dest"] != "www.cloudflare.com:443" || gen["xhttp"] != true || gen["path"] != "/" || gen["mode"] != "auto" {
		t.Fatalf("unexpected generic defaults: %s", resp.text())
	}
	if sid, _ := gen["short_id"].(string); len(sid) != 8 {
		t.Fatalf("expected generated 8-char short_id, got %q", sid)
	}
	if email, _ := gen["email"].(string); !strings.HasPrefix(email, "svp-") {
		t.Fatalf("expected generated svp- email, got %q", email)
	}
	if tag, _ := gen["tag"].(string); tag == "" {
		t.Fatalf("expected generated tag")
	}
	if gen["external_proxy_dest"] != "203.0.113.10" || int(gen["external_proxy_port"].(float64)) != 10443 || gen["external_proxy_remark"] != "Iran" {
		t.Fatalf("generic defaults should fill the Iran external proxy: %s", resp.text())
	}
	if strings.Contains(strings.ToLower(resp.text()), "private_key") {
		t.Fatalf("generic defaults must not include a private key: %s", resp.text())
	}

	// Manual build with only a port and XHTTP flag: SNI, dest, keys, short ID,
	// email, path, mode, tag and external proxy are all generated server-side.
	resp = p.request(http.MethodPost, "/panel/api/xui/inbounds", map[string]any{
		"build": map[string]any{"port": 20443, "xhttp": true},
	})
	expectStatus(t, "auto-filled XHTTP build", resp, http.StatusCreated)
	fake.mu.Lock()
	manual := *fake.inbounds[2]
	fake.mu.Unlock()
	if manual.Remark != "SpeedvpnNew2" || manual.Port != 20443 {
		t.Fatalf("manual built inbound mismatch: %+v", manual)
	}
	manualClients := parseSettingsClients(t, manual.Settings)
	if len(manualClients) != 1 || manualClients[0]["flow"] != "" || !strings.HasPrefix(manualClients[0]["email"].(string), "svp-") {
		t.Fatalf("manual built client mismatch: %+v", manualClients)
	}
	if id, _ := manualClients[0]["id"].(string); len(id) < 30 {
		t.Fatalf("manual build should generate a client UUID, got %q", id)
	}
	var manualStream map[string]any
	if err := json.Unmarshal([]byte(manual.StreamSettings), &manualStream); err != nil {
		t.Fatalf("parse manual stream: %v", err)
	}
	manualReality := manualStream["realitySettings"].(map[string]any)
	if manualReality["target"] != "www.cloudflare.com:443" || manualReality["dest"] != "www.cloudflare.com:443" {
		t.Fatalf("manual reality target mismatch: %+v", manualReality)
	}
	priv, _ := manualReality["privateKey"].(string)
	pub, _ := manualReality["settings"].(map[string]any)["publicKey"].(string)
	if len(priv) < 40 || pub == "" {
		t.Fatalf("manual build should generate a full X25519 key pair: %+v", manualReality)
	}
	if derived, err := xui.PublicKeyFromPrivate(priv); err != nil || derived != pub {
		t.Fatalf("manual public key does not match generated private key (err=%v)", err)
	}
	if sids, _ := manualReality["shortIds"].([]any); len(sids) != 1 || len(sids[0].(string)) != 8 {
		t.Fatalf("manual build should generate shortId: %+v", manualReality["shortIds"])
	}
	manualXHTTP := manualStream["xhttpSettings"].(map[string]any)
	if manualXHTTP["path"] != "/" || manualXHTTP["mode"] != "auto" {
		t.Fatalf("manual XHTTP defaults mismatch: %+v", manualXHTTP)
	}
	if _, hasDL := manualXHTTP["downloadSettings"]; hasDL {
		t.Fatalf("loopback panel URL must not become a download address: %+v", manualXHTTP["downloadSettings"])
	}
	manualEPS, _ := manualStream["externalProxy"].([]any)
	if len(manualEPS) != 1 {
		t.Fatalf("manual XHTTP build should auto-fill externalProxy: %+v", manualStream["externalProxy"])
	}
	manualEP := manualEPS[0].(map[string]any)
	if manualEP["dest"] != "203.0.113.10" || int(manualEP["port"].(float64)) != 20443 || manualEP["remark"] != "Iran" {
		t.Fatalf("manual externalProxy mismatch: %+v", manualEP)
	}
	if sock, _ := manualStream["sockopt"].(map[string]any); sock["tcpcongestion"] != "bbr" {
		t.Fatalf("manual sockopt mismatch: %+v", manualStream["sockopt"])
	}

	// Building without XHTTP keeps TCP REALITY + Vision with generated keys.
	resp = p.request(http.MethodPost, "/panel/api/xui/inbounds", map[string]any{
		"build": map[string]any{"port": 20444},
	})
	expectStatus(t, "auto-filled TCP build", resp, http.StatusCreated)
	fake.mu.Lock()
	tcpInb := *fake.inbounds[3]
	fake.mu.Unlock()
	tcpClients := parseSettingsClients(t, tcpInb.Settings)
	if len(tcpClients) != 1 || tcpClients[0]["flow"] != "xtls-rprx-vision" {
		t.Fatalf("TCP build should default to vision flow: %+v", tcpClients)
	}
	var tcpStream map[string]any
	_ = json.Unmarshal([]byte(tcpInb.StreamSettings), &tcpStream)
	if tcpStream["network"] != "tcp" || tcpStream["security"] != "reality" {
		t.Fatalf("TCP build stream mismatch: %+v", tcpStream)
	}
	if _, hasEP := tcpStream["externalProxy"]; hasEP {
		t.Fatalf("TCP build must not carry externalProxy: %+v", tcpStream["externalProxy"])
	}
	if tcpReality, _ := tcpStream["realitySettings"].(map[string]any); tcpReality["privateKey"] == "" || tcpReality["target"] != "www.cloudflare.com:443" {
		t.Fatalf("TCP build reality defaults mismatch: %+v", tcpStream["realitySettings"])
	}
}

func TestPanelXUITunnelAutoMovesBusyForeignPortToFreePort(t *testing.T) {
	fake, xuiSrv := newFakeXUIPanel(t)
	fake.uniquePorts = true
	fake.nextID = 2
	// An old inbound (for example from a previous tunnel) already occupies
	// 10443 in the panel; the new tunnel must not reuse it and must not fail.
	fake.inbounds[1] = &model.XUIInbound{
		ID: 1, Port: 10443, Protocol: "vless", Remark: "SpeedvpnNew", Tag: "inbound-1", Listen: "0.0.0.0", Enable: true,
		Settings:       `{"clients":[{"id":"99999999-9999-4999-8999-999999999999","email":"old-user","enable":true,"flow":""}],"decryption":"none","fallbacks":[]}`,
		StreamSettings: `{"network":"xhttp","security":"reality"}`,
	}

	fakeAgent := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/apply") {
			var req model.ApplyRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": map[string]any{
					"id": req.Tunnel.ID, "engine": req.Tunnel.Engine, "active": true,
					"status": model.StatusRunning, "message": "agent applied", "target_port": req.Tunnel.TargetPort,
				},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer fakeAgent.Close()

	p := newTestPanel(t, true)
	expectStatus(t, "login", p.login(testAdminUser, testAdminPass, ""), http.StatusOK)
	resp := p.request(http.MethodPost, "/panel/api/nodes", map[string]any{
		"name": "Node", "public_ip": "198.51.100.20", "agent_url": fakeAgent.URL,
	})
	expectStatus(t, "create node", resp, http.StatusCreated)
	nodeID := resp.obj(t)["node"].(map[string]any)["id"].(string)

	resp = p.request(http.MethodPut, "/panel/api/xui/settings", map[string]any{
		"url": xuiSrv.URL, "username": "admin", "password": "s3cret-pass",
		"enabled": true, "auto_create": true,
	})
	expectStatus(t, "enable xui", resp, http.StatusOK)

	resp = p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Xray Busy Port", "node_id": nodeID, "engine": "xray", "protocol": "tcp",
		"public_port": 19446, "target_port": 10443, "auto_start": false, "enabled": true,
		"engine_config": map[string]any{"direct_download": true},
	})
	expectStatus(t, "create xray tunnel", resp, http.StatusCreated)
	tun := resp.obj(t)["tunnel"].(map[string]any)
	tunnelID := tun["id"].(string)
	tunnelUUID := tun["engine_config"].(map[string]any)["uuid"].(string)

	resp = p.request(http.MethodPost, "/panel/api/tunnels/"+tunnelID+"/apply", nil)
	expectStatus(t, "apply xray tunnel", resp, http.StatusOK)
	out := resp.obj(t)
	apply := out["apply"].(map[string]any)
	if apply["ok"] != true {
		t.Fatalf("apply failed: %+v", apply)
	}
	if msg, _ := apply["message"].(string); !strings.Contains(msg, "10444") || !strings.Contains(msg, "10443") {
		t.Fatalf("apply message should mention the foreign port move 10443 -> 10444: %q", msg)
	}
	view := out["tunnel"].(map[string]any)
	if view["xui_managed"] != true || int(view["xui_inbound_id"].(float64)) != 2 {
		t.Fatalf("tunnel should be managed by brand-new inbound #2: %+v", view)
	}
	if int(view["target_port"].(float64)) != 10444 {
		t.Fatalf("tunnel target_port should move to the free foreign port 10444: %+v", view)
	}
	if le, _ := view["xui_last_error"].(string); le != "" {
		t.Fatalf("stale x-ui error must be cleared after auto port move: %q", le)
	}

	fake.mu.Lock()
	total := len(fake.inbounds)
	old := *fake.inbounds[1]
	created := *fake.inbounds[2]
	fake.mu.Unlock()
	if total != 2 || fake.creates != 1 {
		t.Fatalf("expected exactly one created inbound (total=%d creates=%d)", total, fake.creates)
	}
	if old.Port != 10443 || old.Remark != "SpeedvpnNew" {
		t.Fatalf("old inbound on 10443 must stay untouched: %+v", old)
	}
	if created.Port != 10444 || created.Remark != "SpeedvpnNew2" {
		t.Fatalf("new inbound should use the free port 10444 and fresh remark: %+v", created)
	}
	createdClients := parseSettingsClients(t, created.Settings)
	if len(createdClients) != 1 || createdClients[0]["id"] != tunnelUUID || createdClients[0]["email"] != "svp-"+tunnelID {
		t.Fatalf("new inbound should contain only the new tunnel client: %+v", createdClients)
	}
	var stream map[string]any
	if err := json.Unmarshal([]byte(created.StreamSettings), &stream); err != nil {
		t.Fatalf("parse created stream: %v", err)
	}
	dl, _ := stream["xhttpSettings"].(map[string]any)["downloadSettings"].(map[string]any)
	if dl["address"] != "198.51.100.20" || int(dl["port"].(float64)) != 10444 {
		t.Fatalf("downloadSettings must point at the new foreign port 10444: %+v", dl)
	}
	eps, _ := stream["externalProxy"].([]any)
	if len(eps) != 1 || eps[0].(map[string]any)["dest"] != "203.0.113.10" || int(eps[0].(map[string]any)["port"].(float64)) != 19446 {
		t.Fatalf("externalProxy must keep the Iran endpoint public_port 19446: %+v", stream["externalProxy"])
	}
	// The regenerated direct link must advertise the new ports too.
	direct, _ := view["direct_link"].(string)
	if !strings.Contains(direct, "203.0.113.10:19446") || !strings.Contains(direct, "198.51.100.20") || !strings.Contains(direct, "10444") {
		t.Fatalf("direct link should carry the new foreign port and Iran endpoint: %q", direct)
	}
}

func TestPanelXUIExistingInboundSelectionSyncsTunnelWithoutNewInbound(t *testing.T) {
	fake, xuiSrv := newFakeXUIPanel(t)
	fake.uniquePorts = true
	fake.nextID = 3

	priv1, pub1, err := tunnel.GenerateX25519KeyPair()
	if err != nil {
		t.Fatal(err)
	}
	priv2, pub2, err := tunnel.GenerateX25519KeyPair()
	if err != nil {
		t.Fatal(err)
	}
	// Operator-created XHTTP + REALITY inbound in the panel.
	fake.inbounds[1] = &model.XUIInbound{
		ID: 1, Port: 18443, Protocol: "vless", Remark: "MyXHTTP", Tag: "manual-1", Listen: "0.0.0.0", Enable: true,
		Settings:       `{"clients":[{"id":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa","email":"owner@xhttp","enable":true,"flow":""}],"decryption":"none","fallbacks":[]}`,
		StreamSettings: fmt.Sprintf(`{"network":"xhttp","security":"reality","xhttpSettings":{"host":"cdn.example.com","path":"/myxhttp","mode":"auto"},"realitySettings":{"show":false,"target":"cdn.example.com:443","dest":"cdn.example.com:443","serverNames":["cdn.example.com"],"privateKey":%q,"shortIds":["abcd1234"],"settings":{"publicKey":%q,"fingerprint":"chrome","spiderX":"/"}}}`, priv1, pub1),
	}
	// Operator-created TCP + REALITY inbound in the panel.
	fake.inbounds[2] = &model.XUIInbound{
		ID: 2, Port: 18444, Protocol: "vless", Remark: "MyTCP", Tag: "manual-2", Listen: "0.0.0.0", Enable: true,
		Settings:       `{"clients":[{"id":"bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb","email":"owner@tcp","enable":true,"flow":"xtls-rprx-vision"}],"decryption":"none","fallbacks":[]}`,
		StreamSettings: fmt.Sprintf(`{"network":"tcp","security":"reality","realitySettings":{"show":false,"target":"tcp.example.com:443","dest":"tcp.example.com:443","serverNames":["tcp.example.com"],"privateKey":%q,"shortIds":["beef4321"],"settings":{"publicKey":%q,"fingerprint":"chrome","spiderX":"/"}}}`, priv2, pub2),
	}

	// The agent reports a different effective target_port; a tunnel bound to
	// an x-ui inbound must never let the node hijack that port.
	fakeAgent := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/apply") {
			var req model.ApplyRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			tp := req.Tunnel.TargetPort
			if tunnel.XUIManaged(req.Tunnel) {
				tp = 19999
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": map[string]any{
					"id": req.Tunnel.ID, "engine": req.Tunnel.Engine, "active": true,
					"status": model.StatusRunning, "message": "agent applied", "target_port": tp,
				},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
	defer fakeAgent.Close()

	p := newTestPanel(t, true)
	expectStatus(t, "login", p.login(testAdminUser, testAdminPass, ""), http.StatusOK)
	resp := p.request(http.MethodPost, "/panel/api/nodes", map[string]any{
		"name": "Selected Node", "public_ip": "198.51.100.20", "agent_url": fakeAgent.URL,
	})
	expectStatus(t, "create node", resp, http.StatusCreated)
	nodeID := resp.obj(t)["node"].(map[string]any)["id"].(string)

	// Auto-create is deliberately OFF: explicit selection must still sync the
	// tunnel to the chosen inbound, and never create another inbound.
	resp = p.request(http.MethodPut, "/panel/api/xui/settings", map[string]any{
		"url": xuiSrv.URL, "username": "admin", "password": "s3cret-pass",
		"enabled": true, "auto_create": false,
	})
	expectStatus(t, "enable xui", resp, http.StatusOK)

	// ---- Select existing XHTTP inbound with Direct Download ----
	resp = p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Selected XHTTP", "node_id": nodeID, "engine": "xray", "protocol": "tcp",
		"auto_start": false, "enabled": true,
		"engine_config": map[string]any{"inbound_id": 1, "direct_download": true},
	})
	expectStatus(t, "create xhttp selected tunnel", resp, http.StatusCreated)
	tun := resp.obj(t)["tunnel"].(map[string]any)
	tunID := tun["id"].(string)
	tunCfg := tun["engine_config"].(map[string]any)
	tunUUID := tunCfg["uuid"].(string)
	if int(tunCfg["xui_inbound_id"].(float64)) != 1 || tunCfg["xui_inbound_selected"] != true {
		t.Fatalf("selected inbound not persisted: %+v", tunCfg)
	}
	publicPort := int(tun["public_port"].(float64))
	if publicPort < 1 || publicPort > 65535 {
		t.Fatalf("public_port should be auto-allocated, got %d", publicPort)
	}

	resp = p.request(http.MethodPost, "/panel/api/tunnels/"+tunID+"/apply", nil)
	expectStatus(t, "apply xhttp selected tunnel", resp, http.StatusOK)
	out := resp.obj(t)
	apply := out["apply"].(map[string]any)
	if apply["ok"] != true {
		t.Fatalf("apply failed: %+v", apply)
	}
	fake.mu.Lock()
	createsAfterXHTTP := fake.creates
	inboundCount := len(fake.inbounds)
	inb1 := *fake.inbounds[1]
	fake.mu.Unlock()
	if createsAfterXHTTP != 0 || inboundCount != 2 {
		t.Fatalf("selecting an existing inbound must not create one: creates=%d total=%d", createsAfterXHTTP, inboundCount)
	}
	clients := parseSettingsClients(t, inb1.Settings)
	if len(clients) != 2 {
		t.Fatalf("expected original + tunnel client in selected inbound: %+v", clients)
	}
	foundTunClient := false
	for _, cl := range clients {
		if cl["email"] == "svp-"+tunID {
			foundTunClient = true
			if cl["id"] != tunUUID || cl["flow"] != "" {
				t.Fatalf("tunnel client mismatch: %+v", cl)
			}
		}
	}
	if !foundTunClient {
		t.Fatalf("tunnel client missing from selected inbound: %+v", clients)
	}
	var stream1 map[string]any
	if err := json.Unmarshal([]byte(inb1.StreamSettings), &stream1); err != nil {
		t.Fatalf("parse selected xhttp stream: %v", err)
	}
	xs := stream1["xhttpSettings"].(map[string]any)
	if xs["host"] != "cdn.example.com" || xs["path"] != "/myxhttp" || xs["mode"] != "auto" {
		t.Fatalf("selected inbound XHTTP settings were not preserved: %+v", xs)
	}
	rs1 := stream1["realitySettings"].(map[string]any)
	if rs1["privateKey"] != priv1 || fmt.Sprint(rs1["shortIds"]) != "[abcd1234]" {
		t.Fatalf("selected inbound REALITY keys must be preserved: %+v", rs1)
	}
	dl := xs["downloadSettings"].(map[string]any)
	if dl["address"] != "198.51.100.20" || int(dl["port"].(float64)) != 18443 {
		t.Fatalf("downloadSettings mismatch: %+v", dl)
	}
	dlx := dl["xhttpSettings"].(map[string]any)
	if dlx["host"] != "cdn.example.com" || dlx["path"] != "/myxhttp" {
		t.Fatalf("downloadSettings xhttp host/path mismatch: %+v", dlx)
	}
	eps, _ := stream1["externalProxy"].([]any)
	if len(eps) != 1 || eps[0].(map[string]any)["dest"] != "203.0.113.10" || int(eps[0].(map[string]any)["port"].(float64)) != publicPort {
		t.Fatalf("externalProxy mismatch: %+v", stream1["externalProxy"])
	}

	view := out["tunnel"].(map[string]any)
	if int(view["target_port"].(float64)) != 18443 {
		t.Fatalf("target_port must adopt the selected inbound port 18443, got %v", view["target_port"])
	}
	if view["xui_managed"] != true || int(view["xui_inbound_id"].(float64)) != 1 {
		t.Fatalf("tunnel should stay bound to inbound #1: %+v", view)
	}
	ec := view["engine_config"].(map[string]any)
	if ec["private_key"] != priv1 || ec["public_key"] != pub1 || ec["server_name"] != "cdn.example.com" ||
		ec["short_id"] != "abcd1234" || ec["xui_domain"] != "cdn.example.com" || ec["xhttp"] != true || ec["direct_download"] != true {
		t.Fatalf("tunnel did not adopt selected inbound settings: %+v", ec)
	}
	directLink, _ := view["client_link"].(string)
	spareLink, _ := view["spare_link"].(string)
	if !strings.Contains(directLink, "type=xhttp") || !strings.Contains(directLink, "host=cdn.example.com") ||
		!strings.Contains(directLink, "198.51.100.20") || !strings.Contains(directLink, "18443") {
		t.Fatalf("direct link does not match selected inbound: %s", directLink)
	}
	if !strings.Contains(spareLink, "type=xhttp") || !strings.Contains(spareLink, "host=cdn.example.com") || strings.Contains(spareLink, "downloadSettings") {
		t.Fatalf("spare link mismatch: %s", spareLink)
	}

	// ---- Select existing TCP inbound; Direct Download must be turned off ----
	resp = p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Selected TCP", "node_id": nodeID, "engine": "xray", "protocol": "tcp",
		"auto_start": false, "enabled": true,
		"engine_config": map[string]any{"inbound_id": 2, "direct_download": true},
	})
	expectStatus(t, "create tcp selected tunnel", resp, http.StatusCreated)
	tun2 := resp.obj(t)["tunnel"].(map[string]any)
	tun2ID := tun2["id"].(string)
	resp = p.request(http.MethodPost, "/panel/api/tunnels/"+tun2ID+"/apply", nil)
	expectStatus(t, "apply tcp selected tunnel", resp, http.StatusOK)
	out2 := resp.obj(t)
	if apply2 := out2["apply"].(map[string]any); apply2["ok"] != true {
		t.Fatalf("tcp apply failed: %+v", apply2)
	}
	fake.mu.Lock()
	createsAfterTCP := fake.creates
	inb2 := *fake.inbounds[2]
	fake.mu.Unlock()
	if createsAfterTCP != 0 {
		t.Fatalf("selecting TCP inbound must not create another inbound (creates=%d)", createsAfterTCP)
	}
	view2 := out2["tunnel"].(map[string]any)
	ec2 := view2["engine_config"].(map[string]any)
	if ec2["direct_download"] != false || ec2["xhttp"] != false || ec2["private_key"] != priv2 ||
		ec2["short_id"] != "beef4321" || ec2["server_name"] != "tcp.example.com" {
		t.Fatalf("TCP selected tunnel config mismatch: %+v", ec2)
	}
	if int(view2["target_port"].(float64)) != 18444 {
		t.Fatalf("TCP selected tunnel must keep inbound port 18444, got %v", view2["target_port"])
	}
	if dl2, _ := view2["direct_link"].(string); dl2 != "" {
		t.Fatalf("TCP tunnel must not have a direct link: %s", dl2)
	}
	link2, _ := view2["client_link"].(string)
	if !strings.Contains(link2, "type=tcp") || !strings.Contains(link2, "flow=xtls-rprx-vision") || !strings.Contains(link2, "sni=tcp.example.com") {
		t.Fatalf("TCP selected tunnel link mismatch: %s", link2)
	}
	clients2 := parseSettingsClients(t, inb2.Settings)
	if len(clients2) != 2 {
		t.Fatalf("TCP inbound should keep original client and add the tunnel client: %+v", clients2)
	}

	// ---- Switching back to automatic mode creates a fresh inbound ----
	resp = p.request(http.MethodPut, "/panel/api/xui/settings", map[string]any{
		"url": xuiSrv.URL, "username": "admin", "password": "s3cret-pass",
		"enabled": true, "auto_create": true,
	})
	expectStatus(t, "enable xui auto create", resp, http.StatusOK)
	resp = p.request(http.MethodPut, "/panel/api/tunnels/"+tun2ID, map[string]any{
		"name": "Selected TCP", "node_id": nodeID, "engine": "xray", "protocol": "tcp",
		"enabled": true, "auto_start": false,
		"engine_config": map[string]any{"inbound_id": 0, "direct_download": true},
	})
	expectStatus(t, "switch tunnel back to auto", resp, http.StatusOK)
	switched := resp.obj(t)["tunnel"].(map[string]any)
	if _, stillSelected := switched["engine_config"].(map[string]any)["xui_inbound_selected"]; stillSelected {
		t.Fatalf("selection flag must be cleared when switching to auto: %+v", switched["engine_config"])
	}
	resp = p.request(http.MethodPost, "/panel/api/tunnels/"+tun2ID+"/apply", nil)
	expectStatus(t, "apply auto tunnel", resp, http.StatusOK)
	fake.mu.Lock()
	createsFinal := fake.creates
	totalFinal := len(fake.inbounds)
	fake.mu.Unlock()
	if createsFinal != 1 || totalFinal != 3 {
		t.Fatalf("auto mode should create exactly one fresh inbound: creates=%d total=%d", createsFinal, totalFinal)
	}
	finalView := resp.obj(t)["tunnel"].(map[string]any)
	finalEC := finalView["engine_config"].(map[string]any)
	if int(finalEC["xui_inbound_id"].(float64)) != 3 {
		t.Fatalf("auto mode tunnel should move to new inbound #3: %+v", finalEC)
	}
}

func TestPanelXUIDirectDownloadCreateNewAndSamePortModes(t *testing.T) {
	fake, xuiSrv := newFakeXUIPanel(t)
	fake.uniquePorts = true
	fake.nextID = 2
	priv1, pub1, err := tunnel.GenerateX25519KeyPair()
	if err != nil {
		t.Fatal(err)
	}
	// Operator-created XHTTP + REALITY inbound with custom fields that must
	// never be dropped when a tunnel applies on its port.
	fake.inbounds[1] = &model.XUIInbound{
		ID: 1, Port: 10443, Protocol: "vless", Remark: "OperatorXHTTP", Tag: "manual-1", Listen: "0.0.0.0", Enable: true,
		Settings:       `{"clients":[{"id":"aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa","email":"owner@example.com","enable":true,"flow":""}],"decryption":"none","fallbacks":[]}`,
		StreamSettings: fmt.Sprintf(`{"network":"xhttp","security":"reality","sockopt":{"tcpcongestion":"cubic","customKeep":true},"xhttpSettings":{"host":"cdn.example.com","path":"/custom","mode":"auto","xPaddingBytes":"100-200"},"realitySettings":{"show":false,"target":"cdn.example.com:443","dest":"cdn.example.com:443","serverNames":["cdn.example.com"],"privateKey":%q,"shortIds":["abcd1234"],"maxTimeDiff":12345,"settings":{"publicKey":%q,"fingerprint":"chrome","spiderX":"/custom-spider"}}}`, priv1, pub1),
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

	createTunnel := func(name string, targetPort int, cfg map[string]any) (string, map[string]any) {
		t.Helper()
		resp := p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
			"name": name, "node_id": nodeID, "engine": "xray", "protocol": "tcp",
			"target_port": targetPort, "auto_start": false, "enabled": true,
			"engine_config": cfg,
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

	// ---- A. Same-port mode reuses the existing XHTTP inbound on 10443 ----
	tunA, viewA := createTunnel("same port existing", 10443, map[string]any{
		"direct_download": true, "create_new_inbound": false,
	})
	publicA := int(viewA["public_port"].(float64))
	applyA, viewA := applyTunnel(tunA)
	if applyA["ok"] != true {
		t.Fatalf("same-port apply failed: %+v", applyA)
	}
	fake.mu.Lock()
	createsA, totalA, updatesA := fake.creates, len(fake.inbounds), fake.updates
	inb1 := *fake.inbounds[1]
	fake.mu.Unlock()
	if createsA != 0 || totalA != 1 {
		t.Fatalf("same-port mode must reuse inbound #1 and create nothing: creates=%d total=%d", createsA, totalA)
	}
	ecA := viewA["engine_config"].(map[string]any)
	if int(ecA["xui_inbound_id"].(float64)) != 1 || ecA["xui_inbound_adopted"] != true ||
		ecA["xui_inbound_selected"] != nil || ecA["create_new_inbound"] != false || viewA["xui_managed"] != true {
		t.Fatalf("same-port adopted config mismatch: %+v", ecA)
	}
	if int(viewA["target_port"].(float64)) != 10443 {
		t.Fatalf("same-port target_port changed: %v", viewA["target_port"])
	}
	var stream1 map[string]any
	if err := json.Unmarshal([]byte(inb1.StreamSettings), &stream1); err != nil {
		t.Fatalf("parse patched stream: %v", err)
	}
	sock1 := stream1["sockopt"].(map[string]any)
	if sock1["customKeep"] != true || sock1["tcpcongestion"] != "cubic" {
		t.Fatalf("operator sockopt fields were not preserved: %+v", sock1)
	}
	xh1 := stream1["xhttpSettings"].(map[string]any)
	if xh1["host"] != "cdn.example.com" || xh1["path"] != "/custom" || xh1["xPaddingBytes"] != "100-200" {
		t.Fatalf("operator xhttp fields mismatch: %+v", xh1)
	}
	rs1 := stream1["realitySettings"].(map[string]any)
	if rs1["privateKey"] != priv1 || rs1["maxTimeDiff"].(float64) != 12345 {
		t.Fatalf("operator reality fields mismatch: %+v", rs1)
	}
	dl1 := xh1["downloadSettings"].(map[string]any)
	if dl1["address"] != "198.51.100.20" || int(dl1["port"].(float64)) != 10443 {
		t.Fatalf("downloadSettings mismatch: %+v", dl1)
	}
	dlx1 := dl1["xhttpSettings"].(map[string]any)
	if dlx1["host"] != "cdn.example.com" || dlx1["path"] != "/custom" {
		t.Fatalf("downloadSettings xhttp mismatch: %+v", dlx1)
	}
	eps1, _ := stream1["externalProxy"].([]any)
	if len(eps1) != 1 || eps1[0].(map[string]any)["dest"] != "203.0.113.10" ||
		int(eps1[0].(map[string]any)["port"].(float64)) != publicA {
		t.Fatalf("externalProxy mismatch: %+v", stream1["externalProxy"])
	}
	clients1 := parseSettingsClients(t, inb1.Settings)
	if len(clients1) != 2 {
		t.Fatalf("owner client + tunnel client expected, got %+v", clients1)
	}
	if updatesA != 1 {
		t.Fatalf("expected one merge update on adopted inbound, got %d", updatesA)
	}
	inb1AfterA := inb1.StreamSettings

	// ---- B. Ticked "create new inbound" creates a fresh inbound ----
	// The requested port is already occupied by an operator inbound, so the
	// fresh dedicated inbound must pick a free port instead of reusing it.
	fake.mu.Lock()
	fake.inbounds[11] = &model.XUIInbound{
		ID: 11, Port: 10445, Protocol: "vless", Remark: "OperatorTCP", Tag: "manual-11", Listen: "0.0.0.0", Enable: true,
		Settings:       `{"clients":[],"decryption":"none","fallbacks":[]}`,
		StreamSettings: `{"network":"tcp","security":"reality","realitySettings":{"dest":"example.com:443","serverNames":["example.com"],"privateKey":"x","shortIds":["abcd"]}}`,
	}
	fake.mu.Unlock()
	tunB, _ := createTunnel("new inbound ticked", 10445, map[string]any{
		"direct_download": true, "create_new_inbound": true,
	})
	applyB, viewB := applyTunnel(tunB)
	if applyB["ok"] != true {
		t.Fatalf("create-new apply failed: %+v", applyB)
	}
	fake.mu.Lock()
	createsB, totalB := fake.creates, len(fake.inbounds)
	inb2 := *fake.inbounds[2]
	clientCount1 := len(parseSettingsClients(t, fake.inbounds[1].Settings))
	clientCount11 := len(parseSettingsClients(t, fake.inbounds[11].Settings))
	fake.mu.Unlock()
	if createsB != 1 || totalB != 3 || inb2.Port == 10445 || inb2.Port < 1 || inb2.Protocol != "vless" {
		t.Fatalf("create-new mode should add a fresh inbound on a free port: creates=%d total=%d inb2=%+v", createsB, totalB, inb2)
	}
	if clientCount11 != 0 {
		t.Fatalf("new inbound must not attach its client to the occupied operator inbound (clients=%d)", clientCount11)
	}
	ecB := viewB["engine_config"].(map[string]any)
	if int(ecB["xui_inbound_id"].(float64)) != 2 || ecB["xui_inbound_adopted"] != nil ||
		ecB["create_new_inbound"] != true || int(viewB["target_port"].(float64)) != 10444 {
		t.Fatalf("create-new tunnel config mismatch: %+v", ecB)
	}
	if clientCount1 != 2 {
		t.Fatalf("new inbound must not attach its client to inbound #1 (clients=%d)", clientCount1)
	}

	// ---- C. Unticked with no inbound on that port creates on the exact port ----
	tunC, _ := createTunnel("same port empty", 10446, map[string]any{
		"direct_download": true, "create_new_inbound": false,
	})
	applyC, viewC := applyTunnel(tunC)
	if applyC["ok"] != true {
		t.Fatalf("empty same-port apply failed: %+v", applyC)
	}
	fake.mu.Lock()
	createsC, totalC := fake.creates, len(fake.inbounds)
	inbC := *fake.inbounds[3]
	fake.mu.Unlock()
	if createsC != 2 || totalC != 4 || inbC.Port != 10446 {
		t.Fatalf("same-port empty mode must create on exact port 10446: creates=%d total=%d inb=%+v", createsC, totalC, inbC)
	}
	ecC := viewC["engine_config"].(map[string]any)
	if int(ecC["xui_inbound_id"].(float64)) != 3 || ecC["xui_inbound_adopted"] != nil ||
		ecC["create_new_inbound"] != false || int(viewC["target_port"].(float64)) != 10446 {
		t.Fatalf("same-port created tunnel config mismatch: %+v", ecC)
	}

	// ---- D. Unticked on a port owned by an ineligible inbound fails clearly ----
	fake.mu.Lock()
	fake.inbounds[10] = &model.XUIInbound{
		ID: 10, Port: 20500, Protocol: "vless", Remark: "OperatorWS", Tag: "manual-10", Listen: "0.0.0.0", Enable: true,
		Settings:       `{"clients":[],"decryption":"none","fallbacks":[]}`,
		StreamSettings: `{"network":"ws","security":"reality"}`,
	}
	createsBeforeD := fake.creates
	fake.mu.Unlock()
	tunD, _ := createTunnel("same port blocked", 20500, map[string]any{
		"direct_download": true, "create_new_inbound": false,
	})
	applyD, _ := applyTunnel(tunD)
	if applyD["ok"] == true {
		t.Fatalf("ineligible port owner must fail the apply: %+v", applyD)
	}
	errD, _ := applyD["error"].(string)
	if !strings.Contains(errD, "20500") || !strings.Contains(errD, "OperatorWS") || !strings.Contains(errD, "اشغال") {
		t.Fatalf("unexpected ineligible-port error: %q", errD)
	}
	fake.mu.Lock()
	if fake.creates != createsBeforeD {
		t.Fatalf("blocked same-port mode must not create an inbound (creates %d -> %d)", createsBeforeD, fake.creates)
	}
	fake.mu.Unlock()

	// ---- E. Switching the same-port tunnel to "create new" detaches #1 ----
	resp = p.request(http.MethodPut, "/panel/api/tunnels/"+tunA, map[string]any{
		"name": "same port existing", "node_id": nodeID, "engine": "xray", "protocol": "tcp",
		"target_port": 10443, "public_port": publicA, "auto_start": false, "enabled": true,
		"engine_config": map[string]any{
			"direct_download": true, "create_new_inbound": true, "inbound_id": 0,
		},
	})
	expectStatus(t, "update same-port tunnel to create-new", resp, http.StatusOK)
	applyE, viewE := applyTunnel(tunA)
	if applyE["ok"] != true {
		t.Fatalf("create-new after same-port failed: %+v", applyE)
	}
	fake.mu.Lock()
	createsE, totalE, updatesE := fake.creates, len(fake.inbounds), fake.updates
	inb1Now := fake.inbounds[1].StreamSettings
	_, has2 := fake.inbounds[2]
	_, has3 := fake.inbounds[3]
	fake.mu.Unlock()
	ecE := viewE["engine_config"].(map[string]any)
	newID := int(ecE["xui_inbound_id"].(float64))
	if createsE != 3 || totalE != 6 || newID == 1 || newID == 2 || newID == 3 || ecE["xui_inbound_adopted"] != nil ||
		ecE["create_new_inbound"] != true || int(viewE["target_port"].(float64)) == 10443 {
		t.Fatalf("switching to create-new did not detach and create a fresh inbound: creates=%d total=%d cfg=%+v target=%v", createsE, totalE, ecE, viewE["target_port"])
	}
	if !has2 || !has3 {
		t.Fatal("existing inbounds were unexpectedly removed")
	}
	if inb1Now != inb1AfterA {
		t.Fatal("old inbound #1 stream was rewritten when switching tunnel to create-new")
	}
	if updatesE != updatesA {
		t.Fatalf("switching to create-new rewrote existing inbounds (updates %d -> %d)", updatesA, updatesE)
	}
}
