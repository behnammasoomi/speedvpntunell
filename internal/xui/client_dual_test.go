package xui

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"speedvpntunell/internal/model"
)

// ---------------------------------------------------------------------------
// alireza0/x-ui fake: /xui/API dialect, cookie "x-ui", no CSRF, tag rewrite.
// ---------------------------------------------------------------------------

type fakeAlireza struct {
	mu        sync.Mutex
	nextID    int64
	inbounds  map[int64]*model.XUIInbound
	creates   []string
	installed []string
	calls     []string
}

func newFakeAlireza(t *testing.T) (*fakeAlireza, *httptest.Server) {
	t.Helper()
	f := &fakeAlireza{nextID: 11, inbounds: map[int64]*model.XUIInbound{}}
	// Pre-existing inbound already using the base remark name.
	f.inbounds[10] = &model.XUIInbound{
		ID: 10, Port: 2053, Protocol: "vless", Tag: "inbound-2053", Remark: DefaultInboundRemark, Enable: true,
		Settings: `{"clients":[],"decryption":"none"}`, StreamSettings: `{"network":"tcp","security":"none"}`,
	}
	mux := http.NewServeMux()
	ok := func(w http.ResponseWriter, obj any) {
		writeJSON(w, 200, map[string]any{"success": true, "msg": "", "obj": obj})
	}
	authed := func(w http.ResponseWriter, r *http.Request) bool {
		c, err := r.Cookie("x-ui")
		if err != nil || c.Value != "alireza-session" {
			w.WriteHeader(http.StatusUnauthorized)
			return false
		}
		return true
	}
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Username, Password string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Username != "admin" || in.Password != "secret" {
			writeJSON(w, 200, map[string]any{"success": false, "msg": "wrong username or password"})
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "x-ui", Value: "alireza-session", Path: "/"})
		writeJSON(w, 200, map[string]any{"success": true, "msg": "login success", "obj": nil})
	})
	// alireza0 x-ui does not expose 3x-ui's v3 CSRF endpoint.
	mux.HandleFunc("/csrf-token", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	// 3x-ui API root does not exist on alireza0 x-ui.
	mux.HandleFunc("/panel/", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })

	listInbound := func(w http.ResponseWriter, r *http.Request) {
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
	}
	mux.HandleFunc("/xui/API/inbounds/get/", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/xui/API/inbounds/get/"), 10, 64)
		f.mu.Lock()
		inb := f.inbounds[id]
		f.mu.Unlock()
		if inb == nil {
			writeJSON(w, 200, map[string]any{"success": false, "msg": "inbound not found"})
			return
		}
		ok(w, inb)
	})
	mux.HandleFunc("/xui/API/inbounds/add", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		var inb model.XUIInbound
		_ = json.NewDecoder(r.Body).Decode(&inb)
		f.mu.Lock()
		defer f.mu.Unlock()
		inb.ID = f.nextID
		f.nextID++
		// alireza0 x-ui rewrites the tag to inbound-<port>.
		inb.Tag = "inbound-" + strconv.Itoa(inb.Port)
		f.inbounds[inb.ID] = &inb
		f.creates = append(f.creates, inb.Remark)
		ok(w, inb)
	})
	mux.HandleFunc("/xui/API/inbounds/update/", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/xui/API/inbounds/update/"), 10, 64)
		var inb model.XUIInbound
		_ = json.NewDecoder(r.Body).Decode(&inb)
		f.mu.Lock()
		defer f.mu.Unlock()
		cur := f.inbounds[id]
		if cur == nil {
			writeJSON(w, 200, map[string]any{"success": false, "msg": "inbound not found"})
			return
		}
		inb.ID = id
		inb.Tag = "inbound-" + strconv.Itoa(inb.Port)
		f.inbounds[id] = &inb
		ok(w, nil)
	})
	mux.HandleFunc("/xui/API/inbounds/del/", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/xui/API/inbounds/del/"), 10, 64)
		f.mu.Lock()
		delete(f.inbounds, id)
		f.mu.Unlock()
		ok(w, nil)
	})
	mux.HandleFunc("/xui/API/inbounds/addClient", func(w http.ResponseWriter, r *http.Request) {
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
		f.calls = append(f.calls, "addClient")
		inb := f.inbounds[payload.ID]
		if inb == nil {
			writeJSON(w, 200, map[string]any{"success": false, "msg": "inbound not found"})
			return
		}
		appendClientMaps(inb, incoming.Clients...)
		ok(w, nil)
	})
	mux.HandleFunc("/xui/API/inbounds/updateClient/", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		oldID := strings.TrimPrefix(r.URL.Path, "/xui/API/inbounds/updateClient/")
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
		f.calls = append(f.calls, "updateClient")
		inb := f.inbounds[payload.ID]
		if inb == nil || len(incoming.Clients) == 0 {
			writeJSON(w, 200, map[string]any{"success": false, "msg": "inbound not found"})
			return
		}
		replaceClientMap(inb, func(m map[string]any) bool {
			return strField(m, "id") == oldID || strField(m, "email") == strField(incoming.Clients[0], "email")
		}, incoming.Clients[0])
		ok(w, nil)
	})
	mux.HandleFunc("/xui/API/inbounds/", func(w http.ResponseWriter, r *http.Request) {
		// /xui/API/inbounds/ is the list route on alireza0 x-ui;
		// /xui/API/inbounds/{id}/delClient/{clientId} shares the prefix.
		if r.URL.Path == "/xui/API/inbounds/" {
			listInbound(w, r)
			return
		}
		if !authed(w, r) {
			return
		}
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/xui/API/inbounds/"), "/")
		if len(parts) == 3 && parts[1] == "delClient" {
			id, _ := strconv.ParseInt(parts[0], 10, 64)
			f.mu.Lock()
			defer f.mu.Unlock()
			f.calls = append(f.calls, "delClient")
			if inb := f.inbounds[id]; inb != nil {
				removeClientMap(inb, parts[2])
			}
			ok(w, nil)
			return
		}
		http.NotFound(w, r)
	})
	mux.HandleFunc("/xui/API/server/status", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		ok(w, map[string]any{"xray": map[string]any{"state": "running", "version": "26.12.31"}})
	})
	mux.HandleFunc("/xui/API/server/getXrayVersion", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		ok(w, []string{"v26.12.31", "v26.11.2"})
	})
	mux.HandleFunc("/xui/API/server/installXray/", func(w http.ResponseWriter, r *http.Request) {
		if !authed(w, r) {
			return
		}
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		v := strings.TrimPrefix(r.URL.Path, "/xui/API/server/installXray/")
		f.mu.Lock()
		f.installed = append(f.installed, v)
		f.mu.Unlock()
		ok(w, nil)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return f, srv
}

func appendClientMaps(inb *model.XUIInbound, clients ...map[string]any) {
	var doc map[string]any
	_ = json.Unmarshal([]byte(inb.Settings), &doc)
	if doc == nil {
		doc = map[string]any{}
	}
	existing, _ := doc["clients"].([]any)
	for _, cl := range clients {
		existing = append(existing, cl)
	}
	doc["clients"] = existing
	raw, _ := json.Marshal(doc)
	inb.Settings = string(raw)
}

func replaceClientMap(inb *model.XUIInbound, match func(map[string]any) bool, client map[string]any) {
	var doc map[string]any
	_ = json.Unmarshal([]byte(inb.Settings), &doc)
	clients, _ := doc["clients"].([]any)
	replaced := false
	for i, cl := range clients {
		if m, ok := cl.(map[string]any); ok && match(m) {
			clients[i] = client
			replaced = true
			break
		}
	}
	if !replaced {
		clients = append(clients, client)
	}
	doc["clients"] = clients
	raw, _ := json.Marshal(doc)
	inb.Settings = string(raw)
}

func removeClientMap(inb *model.XUIInbound, clientID string) {
	var doc map[string]any
	_ = json.Unmarshal([]byte(inb.Settings), &doc)
	clients, _ := doc["clients"].([]any)
	kept := make([]any, 0, len(clients))
	for _, cl := range clients {
		if m, ok := cl.(map[string]any); ok && (strField(m, "id") == clientID || strField(m, "email") == clientID) {
			continue
		}
		kept = append(kept, cl)
	}
	doc["clients"] = kept
	raw, _ := json.Marshal(doc)
	inb.Settings = string(raw)
}

func TestAlirezaPanelDetectionAutoNamingAndXrayVersions(t *testing.T) {
	fake, srv := newFakeAlireza(t)
	c, err := NewClient(srv.URL, "admin", "secret", "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := c.Login(ctx); err != nil {
		t.Fatalf("login: %v", err)
	}
	if c.PanelKind() != PanelXUI || c.PanelName() != "x-ui" {
		t.Fatalf("expected alireza0 x-ui detection, got kind=%q name=%q", c.PanelKind(), c.PanelName())
	}

	// Base name SpeedvpnNew is already taken by inbound #10 -> SpeedvpnNew2.
	spec := testSpec()
	spec.Tag = "speedvpn-tun_abc123"
	spec.Remark = DefaultInboundRemark
	res, err := c.EnsureInbound(ctx, spec)
	if err != nil {
		t.Fatalf("ensure: %v", err)
	}
	if !res.Created || res.Remark != "SpeedvpnNew2" || res.InboundID != 11 {
		t.Fatalf("expected created SpeedvpnNew2 (#11), got %+v", res)
	}
	if res.Tag != "inbound-10443" {
		t.Fatalf("expected alireza tag rewrite, got %q", res.Tag)
	}
	if res.Panel != "x-ui" {
		t.Fatalf("expected panel x-ui in result, got %q", res.Panel)
	}
	fake.mu.Lock()
	created := *fake.inbounds[11]
	fake.mu.Unlock()
	if created.Remark != "SpeedvpnNew2" || created.Port != 10443 {
		t.Fatalf("unexpected stored inbound: %+v", created)
	}
	clients := parseInboundClients(created.Settings)
	if len(clients) != 1 || strField(clients[0], "id") != spec.ClientUUID || strField(clients[0], "email") != spec.Email {
		t.Fatalf("created inbound missing tunnel client: %+v", clients)
	}

	// The panel persists the created inbound ID (xui_inbound_id) and passes it
	// back on later runs. Re-ensure then reuses the same inbound even though
	// the tag was rewritten.
	spec.PreferredID = res.InboundID
	spec.PreferredOwned = true
	res2, err := c.EnsureInbound(ctx, spec)
	if err != nil {
		t.Fatalf("re-ensure: %v", err)
	}
	if res2.Created || res2.InboundID != 11 || res2.Remark != "SpeedvpnNew2" {
		t.Fatalf("re-ensure should reuse #11 SpeedvpnNew2, got %+v", res2)
	}
	fake.mu.Lock()
	if len(fake.creates) != 1 {
		t.Fatalf("expected 1 create, got %v", fake.creates)
	}
	fake.mu.Unlock()

	// A different tunnel (no preferred ID) sharing the base remark must get a
	// fresh numbered name and tag.
	spec2 := testSpec()
	spec2.Tag = "speedvpn-tun_other"
	spec2.Remark = DefaultInboundRemark
	spec2.Email = "svp-tun_other"
	spec2.ClientUUID = "22222222-2222-4222-8222-222222222222"
	res3, err := c.EnsureInbound(ctx, spec2)
	if err != nil {
		t.Fatalf("second tunnel ensure: %v", err)
	}
	if !res3.Created || res3.Remark != "SpeedvpnNew3" || res3.InboundID != 12 {
		t.Fatalf("expected SpeedvpnNew3 (#12), got %+v", res3)
	}

	// Client add / update / delete through the legacy alireza0 endpoints.
	extra := &model.XUIClient{ID: "33333333-3333-4333-8333-333333333333", Email: "extra@example.com", Enable: true, SubID: "sub1"}
	if err := c.AddClient(ctx, 11, extra); err != nil {
		t.Fatalf("add client: %v", err)
	}
	extra.Enable = false
	if err := c.UpdateClient(ctx, 11, extra); err != nil {
		t.Fatalf("update client: %v", err)
	}
	got, err := c.GetClient(ctx, 11, "extra@example.com")
	if err != nil || got.Enable {
		t.Fatalf("client not updated: %+v err=%v", got, err)
	}
	if err := c.DeleteClient(ctx, 11, extra.ID); err != nil {
		t.Fatalf("delete client: %v", err)
	}
	if _, err := c.GetClient(ctx, 11, "extra@example.com"); err == nil {
		t.Fatal("client should be gone")
	}

	// Xray version management.
	versions, err := c.GetXrayVersions(ctx)
	if err != nil || len(versions) != 2 || versions[0] != "v26.12.31" {
		t.Fatalf("versions=%v err=%v", versions, err)
	}
	if err := c.InstallXray(ctx, "v26.12.31"); err != nil {
		t.Fatalf("install xray: %v", err)
	}
	fake.mu.Lock()
	installed := append([]string(nil), fake.installed...)
	fake.mu.Unlock()
	if len(installed) != 1 || installed[0] != "v26.12.31" {
		t.Fatalf("unexpected installed versions: %v", installed)
	}
}

// ---------------------------------------------------------------------------
// 3x-ui v3 fake: CSRF token flow, /panel/api dialect, nested client payloads.
// ---------------------------------------------------------------------------

type fake3xUIV3 struct {
	mu            sync.Mutex
	nextID        int64
	inbounds      map[int64]*model.XUIInbound
	token         string
	cookie        string
	forceStale    bool
	legacyTried   bool
	installed     []string
	v3adds        int
	v3updates     int
	v3deletes     int
	loginFailures int
}

func newFake3xUIV3(t *testing.T) (*fake3xUIV3, *httptest.Server) {
	t.Helper()
	f := &fake3xUIV3{
		nextID: 1, inbounds: map[int64]*model.XUIInbound{},
		token: "tok-0", cookie: "sess-0",
	}
	mux := http.NewServeMux()
	ok := func(w http.ResponseWriter, obj any) {
		writeJSON(w, 200, map[string]any{"success": true, "msg": "", "obj": obj})
	}
	fail := func(w http.ResponseWriter, msg string) {
		writeJSON(w, 200, map[string]any{"success": false, "msg": msg})
	}
	authedCookie := func(r *http.Request) bool {
		c, err := r.Cookie("3x-ui")
		return err == nil && c.Value == f.cookie
	}
	csrfOK := func(r *http.Request) bool {
		return r.Header.Get("X-CSRF-Token") == f.token && authedCookie(r)
	}
	// guard wraps unsafe endpoints: requires a valid CSRF token, and can
	// simulate a token rotation once so the client must refresh it.
	guard := func(w http.ResponseWriter, r *http.Request) bool {
		if !authedCookie(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return false
		}
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			return true
		}
		f.mu.Lock()
		if f.forceStale {
			f.forceStale = false
			f.token = "tok-rotated"
			f.mu.Unlock()
			w.WriteHeader(http.StatusForbidden)
			return false
		}
		f.mu.Unlock()
		if !csrfOK(r) {
			w.WriteHeader(http.StatusForbidden)
			return false
		}
		return true
	}
	mux.HandleFunc("/csrf-token", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		tok := f.token
		f.mu.Unlock()
		writeJSON(w, 200, map[string]any{"success": true, "obj": tok})
	})
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Username, Password string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.mu.Lock()
		defer f.mu.Unlock()
		if in.Username != "admin" || in.Password != "secret" {
			f.loginFailures++
			fail(w, "wrong username or password")
			return
		}
		if r.Header.Get("X-CSRF-Token") != f.token {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		f.token = "tok-" + strconv.Itoa(len(f.token)+1)
		f.cookie = "sess-login"
		http.SetCookie(w, &http.Cookie{Name: "3x-ui", Value: f.cookie, Path: "/"})
		ok(w, nil)
	})
	mux.HandleFunc("/panel/api/inbounds/list", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		f.mu.Lock()
		list := make([]model.XUIInbound, 0, len(f.inbounds))
		for _, inb := range f.inbounds {
			list = append(list, *inb)
		}
		f.mu.Unlock()
		ok(w, list)
	})
	mux.HandleFunc("/panel/api/inbounds/get/", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/panel/api/inbounds/get/"), 10, 64)
		f.mu.Lock()
		inb := f.inbounds[id]
		f.mu.Unlock()
		if inb == nil {
			fail(w, "not found")
			return
		}
		ok(w, inb)
	})
	mux.HandleFunc("/panel/api/inbounds/add", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		var inb model.XUIInbound
		_ = json.NewDecoder(r.Body).Decode(&inb)
		f.mu.Lock()
		inb.ID = f.nextID
		f.nextID++
		// 3x-ui rewrites the tag to inbound-<id>.
		inb.Tag = "inbound-" + strconv.FormatInt(inb.ID, 10)
		f.inbounds[inb.ID] = &inb
		f.mu.Unlock()
		ok(w, inb)
	})
	mux.HandleFunc("/panel/api/inbounds/update/", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/panel/api/inbounds/update/"), 10, 64)
		var inb model.XUIInbound
		_ = json.NewDecoder(r.Body).Decode(&inb)
		f.mu.Lock()
		cur := f.inbounds[id]
		if cur == nil {
			f.mu.Unlock()
			fail(w, "not found")
			return
		}
		inb.ID = id
		inb.Tag = "inbound-" + strconv.FormatInt(id, 10)
		f.inbounds[id] = &inb
		f.mu.Unlock()
		ok(w, nil)
	})
	mux.HandleFunc("/panel/api/inbounds/del/", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/panel/api/inbounds/del/"), 10, 64)
		f.mu.Lock()
		delete(f.inbounds, id)
		f.mu.Unlock()
		ok(w, nil)
	})
	// Legacy v2 client endpoints are gone in v3.
	mux.HandleFunc("/panel/api/inbounds/addClient", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		f.mu.Lock()
		f.legacyTried = true
		f.mu.Unlock()
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc("/panel/api/inbounds/updateClient/", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		f.mu.Lock()
		f.legacyTried = true
		f.mu.Unlock()
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc("/panel/api/inbounds/", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		f.mu.Lock()
		f.legacyTried = true
		f.mu.Unlock()
		http.NotFound(w, r)
	})
	mux.HandleFunc("/panel/api/clients/add", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		var body struct {
			Client     map[string]any `json:"client"`
			InboundIDs []int64        `json:"inboundIds"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Client == nil || len(body.InboundIDs) == 0 {
			fail(w, "invalid client payload")
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		f.v3adds++
		inb := f.inbounds[body.InboundIDs[0]]
		if inb == nil {
			fail(w, "inbound not found")
			return
		}
		appendClientMaps(inb, body.Client)
		ok(w, nil)
	})
	mux.HandleFunc("/panel/api/clients/update/", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		email := strings.TrimPrefix(r.URL.Path, "/panel/api/clients/update/")
		ids := r.URL.Query().Get("inboundIds")
		id, _ := strconv.ParseInt(ids, 10, 64)
		raw, _ := io.ReadAll(r.Body)
		var partial map[string]any
		_ = json.Unmarshal(raw, &partial)
		f.mu.Lock()
		defer f.mu.Unlock()
		inb := f.inbounds[id]
		if inb == nil {
			fail(w, "inbound not found")
			return
		}
		var doc map[string]any
		_ = json.Unmarshal([]byte(inb.Settings), &doc)
		clients, _ := doc["clients"].([]any)
		found := false
		for i, cl := range clients {
			m, ok := cl.(map[string]any)
			if !ok || strField(m, "email") != email {
				continue
			}
			// 3x-ui v3 applies the JSON body as a partial update by key.
			for k, v := range partial {
				m[k] = v
			}
			clients[i] = m
			found = true
			break
		}
		if !found {
			fail(w, "client not found")
			return
		}
		doc["clients"] = clients
		b, _ := json.Marshal(doc)
		inb.Settings = string(b)
		f.v3updates++
		ok(w, nil)
	})
	mux.HandleFunc("/panel/api/clients/del/", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) || r.Method != http.MethodPost {
			if r.Method != http.MethodPost {
				w.WriteHeader(http.StatusMethodNotAllowed)
			}
			return
		}
		email := strings.TrimPrefix(r.URL.Path, "/panel/api/clients/del/")
		f.mu.Lock()
		defer f.mu.Unlock()
		removed := false
		for _, inb := range f.inbounds {
			before := len(parseInboundClients(inb.Settings))
			removeClientMap(inb, email)
			if len(parseInboundClients(inb.Settings)) < before {
				removed = true
			}
		}
		if !removed {
			fail(w, "client not found")
			return
		}
		f.v3deletes++
		ok(w, nil)
	})
	mux.HandleFunc("/panel/api/server/status", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		ok(w, map[string]any{"xray": map[string]any{"state": "running", "version": "v26.12.31"}})
	})
	mux.HandleFunc("/panel/api/server/getXrayVersion", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) {
			return
		}
		ok(w, []string{"v26.13.1", "v26.12.31"})
	})
	mux.HandleFunc("/panel/api/server/installXray/", func(w http.ResponseWriter, r *http.Request) {
		if !guard(w, r) || r.Method != http.MethodPost {
			if r.Method != http.MethodPost {
				w.WriteHeader(http.StatusMethodNotAllowed)
			}
			return
		}
		v := strings.TrimPrefix(r.URL.Path, "/panel/api/server/installXray/")
		f.mu.Lock()
		f.installed = append(f.installed, v)
		f.mu.Unlock()
		ok(w, nil)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return f, srv
}

func TestV3CSRFFlowNestedClientsAndXrayVersions(t *testing.T) {
	fake, srv := newFake3xUIV3(t)
	c, err := NewClient(srv.URL, "admin", "secret", "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := c.Login(ctx); err != nil {
		t.Fatalf("login with CSRF: %v", err)
	}
	if c.PanelKind() != Panel3XUI || c.PanelName() != "3x-ui" {
		t.Fatalf("expected 3x-ui detection, got %q / %q", c.PanelKind(), c.PanelName())
	}

	// Xray version status: installed v26.12.31 is older than v26.13.1.
	st, err := c.GetXrayStatus(ctx)
	if err != nil {
		t.Fatalf("xray status: %v", err)
	}
	if st.Current != "26.12.31" && st.Current != "v26.12.31" {
		t.Fatalf("unexpected current version %q", st.Current)
	}
	if st.Latest != "v26.13.1" || !st.Outdated || len(st.Versions) != 2 {
		t.Fatalf("unexpected xray status: %+v", st)
	}
	if err := c.InstallXray(ctx, "v26.13.1"); err != nil {
		t.Fatalf("install xray: %v", err)
	}
	fake.mu.Lock()
	installed := append([]string(nil), fake.installed...)
	fake.mu.Unlock()
	if len(installed) != 1 || installed[0] != "v26.13.1" {
		t.Fatalf("unexpected installed versions: %v", installed)
	}

	spec := testSpec()
	spec.Remark = DefaultInboundRemark
	spec.XHTTP = true
	spec.Path = "/xhttp"
	spec.Host = "panel.example.com"
	spec.Mode = "stream-up"
	res, err := c.EnsureInbound(ctx, spec)
	if err != nil {
		t.Fatalf("ensure: %v", err)
	}
	if !res.Created || res.InboundID != 1 || res.Remark != "SpeedvpnNew" || res.Panel != "3x-ui" {
		t.Fatalf("unexpected ensure result: %+v", res)
	}
	fake.mu.Lock()
	inb := fake.inbounds[1]
	creates := len(fake.inbounds)
	fake.mu.Unlock()
	if creates != 1 {
		t.Fatalf("expected one inbound, got %d", creates)
	}
	clients := parseInboundClients(inb.Settings)
	if len(clients) != 1 || strField(clients[0], "id") != spec.ClientUUID || strField(clients[0], "flow") != "" {
		t.Fatalf("created xhttp client mismatch: %+v", clients)
	}
	var stream map[string]any
	_ = json.Unmarshal([]byte(inb.StreamSettings), &stream)
	xs, _ := stream["xhttpSettings"].(map[string]any)
	if stream["network"] != "xhttp" || xs["host"] != "panel.example.com" || xs["path"] != "/xhttp" || xs["mode"] != "stream-up" {
		t.Fatalf("unexpected stream settings: %v", stream)
	}
	if _, hasLegacy := xs["headerType"]; hasLegacy {
		t.Fatalf("legacy xhttp knobs must not be sent: %v", xs)
	}

	// A rotated CSRF token once returns 403; the client must refresh via
	// /csrf-token and replay the unsafe request transparently.
	fake.mu.Lock()
	fake.forceStale = true
	fake.mu.Unlock()
	if err := c.DeleteClient(ctx, 1, spec.ClientUUID); err != nil {
		t.Fatalf("delete client with stale CSRF: %v", err)
	}
	if got := len(parseInboundClients(inb.Settings)); got != 0 {
		t.Fatalf("client should be deleted, have %d", got)
	}

	// Re-ensure re-adds the missing client through the nested v3 endpoint.
	// Like the panel, remember the created inbound ID for later runs.
	spec.PreferredID = res.InboundID
	spec.PreferredOwned = true
	res2, err := c.EnsureInbound(ctx, spec)
	if err != nil {
		t.Fatalf("re-ensure: %v", err)
	}
	if !res2.ClientAdded || res2.ClientID != spec.ClientUUID || res2.Created {
		t.Fatalf("expected client re-added, got %+v", res2)
	}
	fake.mu.Lock()
	adds := fake.v3adds
	fake.mu.Unlock()
	if adds != 1 {
		t.Fatalf("expected 1 v3 client add, got %d", adds)
	}
	clients = parseInboundClients(inb.Settings)
	if len(clients) != 1 || strField(clients[0], "id") != spec.ClientUUID || strField(clients[0], "email") != spec.Email {
		t.Fatalf("re-added client mismatch: %v", clients)
	}

	// Rotating the tunnel UUID updates the existing client in place by email.
	spec.ClientUUID = "22222222-2222-4222-8222-222222222222"
	res3, err := c.EnsureInbound(ctx, spec)
	if err != nil {
		t.Fatalf("ensure rotate: %v", err)
	}
	if !res3.ClientAdded || res3.ClientID != spec.ClientUUID {
		t.Fatalf("expected client update, got %+v", res3)
	}
	fake.mu.Lock()
	updates := fake.v3updates
	deletes := fake.v3deletes
	fake.mu.Unlock()
	if updates != 1 || deletes != 1 {
		t.Fatalf("expected exactly one v3 update and one delete, got updates=%d deletes=%d", updates, deletes)
	}
	clients = parseInboundClients(inb.Settings)
	if len(clients) != 1 || strField(clients[0], "id") != spec.ClientUUID {
		t.Fatalf("client uuid was not updated in place: %v", clients)
	}

	// Naming dedup on 3x-ui as well: another tunnel gets SpeedvpnNew2.
	spec2 := testSpec()
	spec2.Remark = DefaultInboundRemark
	spec2.Email = "svp-tun_second"
	spec2.ClientUUID = "55555555-5555-4555-8555-555555555555"
	spec2.Tag = "speedvpn-tun_second"
	res4, err := c.EnsureInbound(ctx, spec2)
	if err != nil {
		t.Fatalf("second ensure: %v", err)
	}
	if !res4.Created || res4.Remark != "SpeedvpnNew2" || res4.InboundID != 2 {
		t.Fatalf("expected SpeedvpnNew2 on 3x-ui, got %+v", res4)
	}
}

func TestV3LoginFailureAnd401Relogin(t *testing.T) {
	fake, srv := newFake3xUIV3(t)
	bad, _ := NewClient(srv.URL, "admin", "wrong", "")
	if err := bad.Login(context.Background()); err == nil || !strings.Contains(err.Error(), "wrong username or password") {
		t.Fatalf("expected login failure, got %v", err)
	}
	c, _ := NewClient(srv.URL, "admin", "secret", "")
	ctx := context.Background()
	if _, err := c.ListInbounds(ctx); err != nil {
		t.Fatalf("list: %v", err)
	}
	// Expire the session server-side: the client must auto re-login on 401.
	fake.mu.Lock()
	fake.cookie = "sess-new-after-expiry"
	fake.mu.Unlock()
	// The cookie jar still holds the old cookie; server rejects with 401,
	// client resets the session, logs in again and replays.
	if _, err := c.ListInbounds(ctx); err != nil {
		t.Fatalf("list after session expiry: %v", err)
	}
}

func TestBuildVLESSInboundXHTTPMinimalSettings(t *testing.T) {
	spec := testSpec()
	spec.XHTTP = true
	spec.Path = "xhttp"
	spec.Host = "Iran.Example.com"
	spec.Mode = ""
	ib, err := BuildInbound(spec)
	if err != nil {
		t.Fatal(err)
	}
	var stream map[string]any
	if err := json.Unmarshal([]byte(ib.StreamSettings), &stream); err != nil {
		t.Fatal(err)
	}
	xs, _ := stream["xhttpSettings"].(map[string]any)
	if xs["path"] != "/xhttp" || xs["mode"] != "auto" || xs["host"] != "Iran.Example.com" {
		t.Fatalf("unexpected xhttpSettings: %v", xs)
	}
	// The flat client-side knobs mirror 3x-ui v3 defaults so both panels accept
	// the inbound, while downloadSettings stays absent without a download leg.
	for _, key := range []string{"headers", "xPaddingBytes", "xPaddingObfsMode", "uplinkHTTPMethod", "sessionIDPlacement", "seqPlacement", "noSSEHeader", "serverMaxHeaderBytes", "noGRPCHeader", "scMinPostsIntervalMs"} {
		if _, ok := xs[key]; !ok {
			t.Fatalf("xhttpSettings missing %q: %v", key, xs)
		}
	}
	if _, ok := xs["downloadSettings"]; ok {
		t.Fatalf("downloadSettings should be omitted without DownloadAddr: %v", xs)
	}
	if sock, _ := stream["sockopt"].(map[string]any); sock["tcpcongestion"] != "bbr" {
		t.Fatalf("expected sockopt tcpcongestion bbr, got %v", stream["sockopt"])
	}
}
