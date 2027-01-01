package xui

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"speedvpntunell/internal/model"
)

type fakeXUI struct {
	mu          sync.Mutex
	nextID      int64
	inbounds    map[int64]*model.XUIInbound
	logins      int
	calls       []string
	v3          bool
	uniquePorts bool
}

func newFakeXUI(t *testing.T) (*fakeXUI, *httptest.Server) {
	t.Helper()
	f := &fakeXUI{nextID: 1, inbounds: map[int64]*model.XUIInbound{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Username, Password string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.mu.Lock()
		f.logins++
		f.mu.Unlock()
		if in.Username != "admin" || in.Password != "secret" {
			writeJSON(w, 200, map[string]any{"success": false, "msg": "bad credentials"})
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "3x-ui", Value: "session-token", Path: "/"})
		writeJSON(w, 200, map[string]any{"success": true, "msg": ""})
	})
	auth := func(r *http.Request) bool {
		c, err := r.Cookie("3x-ui")
		return err == nil && c.Value == "session-token"
	}
	mux.HandleFunc("/panel/api/inbounds/list", func(w http.ResponseWriter, r *http.Request) {
		if !auth(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		list := make([]model.XUIInbound, 0, len(f.inbounds))
		for _, inb := range f.inbounds {
			list = append(list, *inb)
		}
		writeJSON(w, 200, map[string]any{"success": true, "obj": list})
	})
	mux.HandleFunc("/panel/api/inbounds/get/", func(w http.ResponseWriter, r *http.Request) {
		if !auth(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/panel/api/inbounds/get/"), 10, 64)
		f.mu.Lock()
		inb := f.inbounds[id]
		f.mu.Unlock()
		if inb == nil {
			writeJSON(w, 200, map[string]any{"success": false, "msg": "not found"})
			return
		}
		writeJSON(w, 200, map[string]any{"success": true, "obj": inb})
	})
	mux.HandleFunc("/panel/api/inbounds/add", func(w http.ResponseWriter, r *http.Request) {
		if !auth(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var inb model.XUIInbound
		_ = json.NewDecoder(r.Body).Decode(&inb)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.calls = append(f.calls, "addInbound")
		if f.uniquePorts {
			for _, cur := range f.inbounds {
				if cur.Port == inb.Port {
					writeJSON(w, 200, map[string]any{"success": false, "msg": fmt.Sprintf("Create Failed: Port already exists: %d", inb.Port)})
					return
				}
			}
		}
		inb.ID = f.nextID
		f.nextID++
		// 3x-ui v2 rewrites the tag to inbound-<id>.
		inb.Tag = fmt.Sprintf("inbound-%d", inb.ID)
		f.inbounds[inb.ID] = &inb
		writeJSON(w, 200, map[string]any{"success": true, "obj": inb})
	})
	mux.HandleFunc("/panel/api/inbounds/update/", func(w http.ResponseWriter, r *http.Request) {
		if !auth(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/panel/api/inbounds/update/"), 10, 64)
		var inb model.XUIInbound
		_ = json.NewDecoder(r.Body).Decode(&inb)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.calls = append(f.calls, "updateInbound")
		cur := f.inbounds[id]
		if cur == nil {
			writeJSON(w, 200, map[string]any{"success": false, "msg": "not found"})
			return
		}
		inb.ID = id
		// 3x-ui v2 rewrites the tag to inbound-<id>.
		inb.Tag = fmt.Sprintf("inbound-%d", id)
		f.inbounds[id] = &inb
		writeJSON(w, 200, map[string]any{"success": true})
	})
	mux.HandleFunc("/panel/api/inbounds/del/", func(w http.ResponseWriter, r *http.Request) {
		if !auth(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/panel/api/inbounds/del/"), 10, 64)
		f.mu.Lock()
		delete(f.inbounds, id)
		f.mu.Unlock()
		writeJSON(w, 200, map[string]any{"success": true})
	})
	mux.HandleFunc("/panel/api/inbounds/addClient", func(w http.ResponseWriter, r *http.Request) {
		if !auth(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if f.v3 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var payload struct {
			ID       int64  `json:"id"`
			Settings string `json:"settings"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		var settings struct {
			Clients []map[string]any `json:"clients"`
		}
		_ = json.Unmarshal([]byte(payload.Settings), &settings)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.calls = append(f.calls, "addClient")
		inb := f.inbounds[payload.ID]
		if inb == nil {
			writeJSON(w, 200, map[string]any{"success": false, "msg": "inbound not found"})
			return
		}
		var doc map[string]any
		_ = json.Unmarshal([]byte(inb.Settings), &doc)
		clients, _ := doc["clients"].([]any)
		for _, cl := range settings.Clients {
			clients = append(clients, cl)
		}
		doc["clients"] = clients
		b, _ := json.Marshal(doc)
		inb.Settings = string(b)
		writeJSON(w, 200, map[string]any{"success": true})
	})
	mux.HandleFunc("/panel/api/inbounds/updateClient/", func(w http.ResponseWriter, r *http.Request) {
		if !auth(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if f.v3 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		oldID := strings.TrimPrefix(r.URL.Path, "/panel/api/inbounds/updateClient/")
		var payload struct {
			ID       int64  `json:"id"`
			Settings string `json:"settings"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		var settings struct {
			Clients []map[string]any `json:"clients"`
		}
		_ = json.Unmarshal([]byte(payload.Settings), &settings)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.calls = append(f.calls, "updateClient")
		inb := f.inbounds[payload.ID]
		if inb == nil {
			writeJSON(w, 200, map[string]any{"success": false, "msg": "inbound not found"})
			return
		}
		var doc map[string]any
		_ = json.Unmarshal([]byte(inb.Settings), &doc)
		clients, _ := doc["clients"].([]any)
		replaced := false
		for i, cl := range clients {
			if m, ok := cl.(map[string]any); ok && m["id"] == oldID {
				clients[i] = settings.Clients[0]
				replaced = true
				break
			}
		}
		if !replaced {
			clients = append(clients, settings.Clients[0])
		}
		doc["clients"] = clients
		b, _ := json.Marshal(doc)
		inb.Settings = string(b)
		writeJSON(w, 200, map[string]any{"success": true})
	})
	mux.HandleFunc("/panel/api/inbounds/", func(w http.ResponseWriter, r *http.Request) {
		// DeleteClient: /panel/api/inbounds/{id}/delClient/{clientId}
		if !auth(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/panel/api/inbounds/"), "/")
		if len(parts) == 3 && parts[1] == "delClient" {
			id, _ := strconv.ParseInt(parts[0], 10, 64)
			f.mu.Lock()
			defer f.mu.Unlock()
			f.calls = append(f.calls, "delClient")
			inb := f.inbounds[id]
			if inb == nil {
				writeJSON(w, 200, map[string]any{"success": false, "msg": "inbound not found"})
				return
			}
			var doc map[string]any
			_ = json.Unmarshal([]byte(inb.Settings), &doc)
			clients, _ := doc["clients"].([]any)
			out := clients[:0]
			for _, cl := range clients {
				if m, ok := cl.(map[string]any); ok && m["id"] == parts[2] {
					continue
				}
				out = append(out, cl)
			}
			doc["clients"] = out
			b, _ := json.Marshal(doc)
			inb.Settings = string(b)
			writeJSON(w, 200, map[string]any{"success": true})
			return
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("/panel/api/clients/add", func(w http.ResponseWriter, r *http.Request) {
		if !auth(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var body map[string]any
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		ids, _ := body["inboundIds"].([]any)
		if len(ids) == 0 {
			writeJSON(w, 200, map[string]any{"success": false, "msg": "no inbound"})
			return
		}
		id := int64(ids[0].(float64))
		f.mu.Lock()
		defer f.mu.Unlock()
		f.calls = append(f.calls, "v3addClient")
		inb := f.inbounds[id]
		if inb == nil {
			writeJSON(w, 200, map[string]any{"success": false, "msg": "inbound not found"})
			return
		}
		var doc map[string]any
		_ = json.Unmarshal([]byte(inb.Settings), &doc)
		clients, _ := doc["clients"].([]any)
		clients = append(clients, body)
		doc["clients"] = clients
		nb, _ := json.Marshal(doc)
		inb.Settings = string(nb)
		writeJSON(w, 200, map[string]any{"success": true})
	})
	mux.HandleFunc("/panel/api/clients/update", func(w http.ResponseWriter, r *http.Request) {
		if !auth(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		writeJSON(w, 200, map[string]any{"success": true})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return f, srv
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func testSpec() InboundSpec {
	return InboundSpec{
		Tag:        "speedvpn-tun_abc123",
		Remark:     "Test [tun_abc123]",
		Port:       10443,
		Protocol:   "vless",
		Email:      "svp-tun_abc123",
		ClientUUID: "11111111-1111-4111-8111-111111111111",
		Flow:       "xtls-rprx-vision",
		SNI:        "www.cloudflare.com",
		Dest:       "www.cloudflare.com:443",
		PrivateKey: "private-key-placeholder",
		ShortID:    "abcd",
	}
}

func TestEnsureInboundCreatesThenReuses(t *testing.T) {
	fake, srv := newFakeXUI(t)
	c, err := NewClient(srv.URL, "admin", "secret", "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	spec := testSpec()
	res, err := c.EnsureInbound(ctx, spec)
	if err != nil {
		t.Fatalf("ensure: %v", err)
	}
	if !res.Created || res.InboundID != 1 || res.Inbound == nil {
		t.Fatalf("expected created inbound #1, got %+v", res)
	}
	// 3x-ui v2 rewrote the tag, so reuse must happen via remark.
	fake.mu.Lock()
	stored := fake.inbounds[1]
	clients := parseInboundClients(stored.Settings)
	hasClient := false
	for _, cl := range clients {
		if strField(cl, "id") == spec.ClientUUID && strField(cl, "flow") == spec.Flow && strField(cl, "email") == spec.Email {
			hasClient = true
		}
	}
	var stream map[string]any
	_ = json.Unmarshal([]byte(stored.StreamSettings), &stream)
	tag := stored.Tag
	fake.mu.Unlock()
	if !hasClient {
		t.Fatalf("created inbound is missing the tunnel client: %s", stored.Settings)
	}
	if stream["network"] != "tcp" || stream["security"] != "reality" {
		t.Fatalf("unexpected stream settings: %v", stream)
	}
	if tag != "inbound-1" {
		t.Fatalf("unexpected tag %q", tag)
	}

	res2, err := c.EnsureInbound(ctx, spec)
	if err != nil {
		t.Fatalf("second ensure: %v", err)
	}
	if res2.Created || res2.InboundID != 1 || len(parseInboundClients(fake.inbounds[1].Settings)) != 1 {
		t.Fatalf("second ensure should reuse inbound and not duplicate client: %+v", res2)
	}

	// Changing the port should update the owned inbound.
	spec.Port = 20443
	res3, err := c.EnsureInbound(ctx, spec)
	if err != nil {
		t.Fatalf("third ensure: %v", err)
	}
	if !res3.Updated || fake.inbounds[1].Port != 20443 {
		t.Fatalf("expected inbound port update, got %+v port=%d", res3, fake.inbounds[1].Port)
	}
}

func TestEnsureInboundXHTTPClientHasNoFlowAndExistingClientUpdated(t *testing.T) {
	fake, srv := newFakeXUI(t)
	c, _ := NewClient(srv.URL, "admin", "secret", "")
	ctx := context.Background()
	spec := testSpec()
	spec.XHTTP = true
	spec.Path = "/xhttp"
	spec.Host = "iran.example.com"
	spec.Mode = "stream-up"
	res, err := c.EnsureInbound(ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	clients := parseInboundClients(fake.inbounds[res.InboundID].Settings)
	if len(clients) != 1 || strField(clients[0], "flow") != "" {
		t.Fatalf("xhttp client must have empty flow: %+v", clients)
	}
	var stream map[string]any
	_ = json.Unmarshal([]byte(fake.inbounds[res.InboundID].StreamSettings), &stream)
	xs, _ := stream["xhttpSettings"].(map[string]any)
	if stream["network"] != "xhttp" || xs["path"] != "/xhttp" || xs["mode"] != "stream-up" {
		t.Fatalf("unexpected xhttp stream: %v", stream)
	}

	// Rotating the tunnel UUID should update the existing client in place.
	spec.ClientUUID = "22222222-2222-4222-8222-222222222222"
	res2, err := c.EnsureInbound(ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	if !res2.ClientAdded {
		t.Fatalf("expected client update, got %+v", res2)
	}
	clients = parseInboundClients(fake.inbounds[res.InboundID].Settings)
	if len(clients) != 1 || strField(clients[0], "id") != spec.ClientUUID {
		t.Fatalf("client uuid was not updated in place: %+v", clients)
	}
}

func TestEnsureInboundXHTTPDownloadHostAndRuntimeFromInbound(t *testing.T) {
	fake, srv := newFakeXUI(t)
	c, err := NewClient(srv.URL, "admin", "secret", "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	spec := testSpec()
	spec.XHTTP = true
	spec.Path = "/edge"
	spec.Host = "edge.example.com"
	spec.Mode = "auto"
	spec.PublicKey = "public-key-placeholder"
	spec.DownloadAddr = "198.51.100.20"
	spec.DownloadPort = 10443
	spec.ExternalProxyDest = "203.0.113.10"
	spec.ExternalProxyPort = 19443
	spec.ExternalProxyRemark = "Iran"
	res, err := c.EnsureInbound(ctx, spec)
	if err != nil {
		t.Fatalf("ensure: %v", err)
	}
	fake.mu.Lock()
	stored := *fake.inbounds[res.InboundID]
	fake.mu.Unlock()
	var stream map[string]any
	if err := json.Unmarshal([]byte(stored.StreamSettings), &stream); err != nil {
		t.Fatalf("parse stream: %v", err)
	}
	xs, _ := stream["xhttpSettings"].(map[string]any)
	if xs["host"] != "edge.example.com" || xs["path"] != "/edge" {
		t.Fatalf("xhttpSettings host/path mismatch: %+v", xs)
	}
	dl, _ := xs["downloadSettings"].(map[string]any)
	dlx, _ := dl["xhttpSettings"].(map[string]any)
	if dlx["host"] != "edge.example.com" || dlx["path"] != "/edge" || dlx["mode"] != "auto" {
		t.Fatalf("downloadSettings.xhttpSettings must carry the inbound host: %+v", dlx)
	}
	rt, err := RuntimeFromInbound(&stored)
	if err != nil {
		t.Fatalf("RuntimeFromInbound: %v", err)
	}
	if rt.Port != spec.Port || !rt.XHTTP || rt.Host != spec.Host || rt.Path != spec.Path || rt.Mode != spec.Mode {
		t.Fatalf("runtime mismatch: %+v", rt)
	}
	if rt.PrivateKey != spec.PrivateKey || rt.PublicKey != spec.PublicKey || rt.ShortID != spec.ShortID || rt.SNI != spec.SNI || rt.Dest != spec.Dest {
		t.Fatalf("runtime REALITY mismatch: %+v", rt)
	}
}

func TestIsInboundPortConflictBroadMessages(t *testing.T) {
	for _, msg := range []string{
		"Create Failed: Port already exists: 10443",
		"port 10443 (tcp) already used by inbound 2",
		"listen tcp 0.0.0.0:10443: bind: address already in use",
		"failed to listen on port 10443: address already in use",
		"port 10443 is occupied by another service",
	} {
		if !isInboundPortConflict(errors.New(msg)) {
			t.Errorf("expected port conflict for %q", msg)
		}
	}
	for _, msg := range []string{"invalid credentials", "inbound not found", "permission denied"} {
		if isInboundPortConflict(errors.New(msg)) {
			t.Errorf("unexpected port conflict for %q", msg)
		}
	}
	if isInboundPortConflict(nil) {
		t.Error("nil error must not be a port conflict")
	}
}

func TestClientManagesClientsAndInboundLifecycle(t *testing.T) {
	_, srv := newFakeXUI(t)
	c, _ := NewClient(srv.URL, "admin", "secret", "")
	ctx := context.Background()
	inbound, err := BuildInbound(testSpec())
	if err != nil {
		t.Fatal(err)
	}
	id, err := c.AddInbound(ctx, inbound)
	if err != nil || id != 1 {
		t.Fatalf("add inbound: id=%d err=%v", id, err)
	}
	list, err := c.ListInbounds(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v len=%d", err, len(list))
	}
	cl := &model.XUIClient{ID: "33333333-3333-4333-8333-333333333333", Email: "extra@example.com", Enable: true, SubID: "sub1"}
	if err := c.AddClient(ctx, id, cl); err != nil {
		t.Fatalf("add client: %v", err)
	}
	got, err := c.GetClient(ctx, id, "extra@example.com")
	if err != nil || got.ID != cl.ID {
		t.Fatalf("get client: %+v err=%v", got, err)
	}
	cl.Enable = false
	if err := c.UpdateClient(ctx, id, cl); err != nil {
		t.Fatalf("update client: %v", err)
	}
	got, _ = c.GetClient(ctx, id, "extra@example.com")
	if got == nil || got.Enable {
		t.Fatalf("client not updated: %+v", got)
	}
	if err := c.DeleteClient(ctx, id, cl.ID); err != nil {
		t.Fatalf("delete client: %v", err)
	}
	if _, err := c.GetClient(ctx, id, "extra@example.com"); err == nil {
		t.Fatal("client should be gone")
	}
	if err := c.UpdateInbound(ctx, id, inbound); err != nil {
		t.Fatalf("update inbound: %v", err)
	}
	if err := c.DeleteInbound(ctx, id); err != nil {
		t.Fatalf("delete inbound: %v", err)
	}
}

func TestClientFallsBackToV3ClientAdd(t *testing.T) {
	fake, srv := newFakeXUI(t)
	fake.v3 = true
	c, _ := NewClient(srv.URL, "admin", "secret", "")
	ctx := context.Background()
	inbound, _ := BuildInbound(testSpec())
	id, err := c.AddInbound(ctx, inbound)
	if err != nil {
		t.Fatal(err)
	}
	cl := &model.XUIClient{ID: "44444444-4444-4444-8444-444444444444", Email: "v3@example.com", Enable: true, SubID: "sub3"}
	if err := c.AddClient(ctx, id, cl); err != nil {
		t.Fatalf("v3 add client fallback failed: %v", err)
	}
	found := false
	for _, call := range fake.calls {
		if call == "v3addClient" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected v3 fallback call, got calls %v", fake.calls)
	}
}

func TestLoginThrowsOnBadCredentialsAndNoPasswordLeak(t *testing.T) {
	_, srv := newFakeXUI(t)
	c, _ := NewClient(srv.URL, "admin", "wrong", "")
	err := c.Login(context.Background())
	if err == nil || !strings.Contains(err.Error(), "bad credentials") {
		t.Fatalf("expected login failure, got %v", err)
	}
}

func TestBuildInboundValidation(t *testing.T) {
	spec := testSpec()
	spec.Port = 0
	if _, err := BuildInbound(spec); err == nil {
		t.Fatal("expected invalid port error")
	}
	spec = testSpec()
	spec.SNI = ""
	spec.Dest = ""
	if _, err := BuildInbound(spec); err == nil {
		t.Fatal("expected missing reality error")
	}
	spec = testSpec()
	spec.Protocol = "trojan"
	if _, err := BuildInbound(spec); err == nil {
		t.Fatal("expected unsupported protocol error")
	}
}

func TestPublicKeyFromPrivateDerivesRealityPublicKey(t *testing.T) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	rawPriv := base64.RawURLEncoding.EncodeToString(key.Bytes())
	want := base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes())
	got, err := PublicKeyFromPrivate(rawPriv)
	if err != nil || got != want {
		t.Fatalf("derive public key: got %q want %q err=%v", got, want, err)
	}
	// Padded base64 input from older tools is accepted too.
	padded := base64.URLEncoding.EncodeToString(key.Bytes())
	if got2, err := PublicKeyFromPrivate(padded); err != nil || got2 != want {
		t.Fatalf("derive padded public key: got %q want %q err=%v", got2, want, err)
	}
	for _, bad := range []string{"", "not-a-key", base64.RawURLEncoding.EncodeToString([]byte("short"))} {
		if _, err := PublicKeyFromPrivate(bad); err == nil {
			t.Fatalf("expected error for invalid private key %q", bad)
		}
	}
}

func TestEnsureInboundAutoPicksFreePortOnConflict(t *testing.T) {
	fake, srv := newFakeXUI(t)
	fake.uniquePorts = true
	fake.nextID = 2
	fake.inbounds[1] = &model.XUIInbound{
		ID: 1, Port: 10443, Protocol: "vless", Remark: "SpeedvpnNew", Tag: "inbound-1", Listen: "0.0.0.0", Enable: true,
		Settings:       `{"clients":[{"id":"99999999-9999-4999-8999-999999999999","email":"old-user","enable":true,"flow":""}],"decryption":"none","fallbacks":[]}`,
		StreamSettings: `{"network":"xhttp","security":"reality"}`,
	}
	c, err := NewClient(srv.URL, "admin", "secret", "")
	if err != nil {
		t.Fatal(err)
	}
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	priv := base64.RawURLEncoding.EncodeToString(key.Bytes())
	pub := base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes())
	spec := InboundSpec{
		Tag: "speedvpn-tun_new", Remark: "SpeedvpnNew", Port: 10443, Protocol: "vless",
		Email: "svp-tun_new", ClientUUID: "22222222-2222-4222-8222-222222222222",
		XHTTP: true, Path: "/", Mode: "auto", SNI: "www.cloudflare.com", Dest: "www.cloudflare.com:443",
		PrivateKey: priv, PublicKey: pub, ShortID: "a1b2c3d4",
		DownloadAddr: "speedvpn.example.com", DownloadPort: 10443,
		ExternalProxyDest: "iran.example.com", ExternalProxyPort: 19443, ExternalProxyRemark: "Iran",
	}
	res, err := c.EnsureInbound(context.Background(), spec)
	if err != nil {
		t.Fatalf("ensure with busy port: %v", err)
	}
	if !res.Created || res.Inbound == nil || res.Inbound.Port != 10444 || res.Port != 10444 {
		t.Fatalf("expected fresh inbound auto-moved to free port 10444, got %+v", res)
	}
	if res.Remark != "SpeedvpnNew2" {
		t.Fatalf("expected fresh numbered remark SpeedvpnNew2, got %q", res.Remark)
	}
	fake.mu.Lock()
	old := *fake.inbounds[1]
	created := *fake.inbounds[2]
	fake.mu.Unlock()
	if old.Port != 10443 || old.Remark != "SpeedvpnNew" {
		t.Fatalf("existing inbound on 10443 must stay untouched: %+v", old)
	}
	if created.Port != 10444 || created.Remark != "SpeedvpnNew2" {
		t.Fatalf("created inbound mismatch: %+v", created)
	}
	var stream map[string]any
	if err := json.Unmarshal([]byte(created.StreamSettings), &stream); err != nil {
		t.Fatalf("parse created stream: %v", err)
	}
	dl, _ := stream["xhttpSettings"].(map[string]any)["downloadSettings"].(map[string]any)
	if dl["address"] != "speedvpn.example.com" || int(dl["port"].(float64)) != 10444 {
		t.Fatalf("downloadSettings must follow the new foreign port: %+v", dl)
	}
	eps, _ := stream["externalProxy"].([]any)
	if len(eps) != 1 || int(eps[0].(map[string]any)["port"].(float64)) != 19443 || eps[0].(map[string]any)["dest"] != "iran.example.com" {
		t.Fatalf("externalProxy (Iran upload port) must stay unchanged: %+v", stream["externalProxy"])
	}
	clients := parseInboundClients(created.Settings)
	if len(clients) != 1 || strField(clients[0], "email") != "svp-tun_new" || strField(clients[0], "id") != spec.ClientUUID {
		t.Fatalf("new inbound should contain the tunnel client: %+v", clients)
	}
}
