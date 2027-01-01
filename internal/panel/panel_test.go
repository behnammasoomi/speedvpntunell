package panel

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"speedvpntunell/internal/auth"
	"speedvpntunell/internal/backup"
	"speedvpntunell/internal/model"
	"speedvpntunell/internal/store"
	"speedvpntunell/internal/version"
)

const (
	testAdminUser = "admin"
	testAdminPass = "VeryStrongPass!2026"
)

type apiResp struct {
	status int
	body   []byte
	header http.Header
}

func (r apiResp) obj(t *testing.T) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(r.body, &out); err != nil {
		t.Fatalf("response is not a JSON object (status %d): %v\n%s", r.status, err, r.body)
	}
	return out
}

func (r apiResp) text() string { return strings.TrimSpace(string(r.body)) }

type testPanel struct {
	t     *testing.T
	dir   string
	store *store.Store
	srv   *Server
	ts    *httptest.Server
	hc    *http.Client
	csrf  string
}

func newTestPanel(t *testing.T, initialize bool) *testPanel {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	if initialize {
		hash, err := auth.HashPassword(testAdminPass)
		if err != nil {
			t.Fatalf("HashPassword: %v", err)
		}
		err = st.UpdateSettings(func(sp *model.Settings) error {
			sp.Version = model.StateVersion
			sp.Role = model.RoleHub
			sp.PanelPort = 8080
			sp.PanelPath = "panel"
			sp.ListenAddr = "0.0.0.0"
			sp.AgentPort = 8443
			sp.PublicIP = "203.0.113.10"
			sp.AdminUser = testAdminUser
			sp.AdminHash = hash
			sp.SessionSecret = "unit-test-session-secret-0123456789"
			return nil
		})
		if err != nil {
			t.Fatalf("seed settings: %v", err)
		}
	}
	srv, err := NewServer(st, Options{DataDir: dir, DryRun: true})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	jar, _ := cookiejar.New(nil)
	p := &testPanel{
		t: t, dir: dir, store: st, srv: srv, ts: ts,
		hc: &http.Client{Jar: jar, Timeout: 30 * time.Second},
	}
	t.Cleanup(func() {
		ts.Close()
		srv.Shutdown()
	})
	return p
}

func (p *testPanel) request(method, path string, body any, opts ...func(*http.Request)) apiResp {
	p.t.Helper()
	var rdr io.Reader
	if body != nil {
		raw, ok := body.([]byte)
		if !ok {
			var err error
			raw, err = json.Marshal(body)
			if err != nil {
				p.t.Fatalf("marshal body: %v", err)
			}
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, p.ts.URL+path, rdr)
	if err != nil {
		p.t.Fatalf("NewRequest: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if method != http.MethodGet && p.csrf != "" {
		req.Header.Set("X-CSRF-Token", p.csrf)
	}
	for _, o := range opts {
		o(req)
	}
	resp, err := p.hc.Do(req)
	if err != nil {
		p.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return apiResp{status: resp.StatusCode, body: raw, header: resp.Header}
}

func withoutCSRF(req *http.Request) { req.Header.Del("X-CSRF-Token") }

func (p *testPanel) login(user, pass, totp string) apiResp {
	p.t.Helper()
	body := map[string]any{"username": user, "password": pass}
	if totp != "" {
		body["totp"] = totp
	}
	resp := p.request(http.MethodPost, "/panel/api/login", body)
	if resp.status == http.StatusOK {
		p.csrf = resp.obj(p.t)["csrf"].(string)
	}
	return resp
}

func (p *testPanel) rawGet(path string, withCookies bool) (int, string, http.Header) {
	p.t.Helper()
	hc := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	if withCookies {
		hc.Jar = p.hc.Jar
	}
	resp, err := hc.Get(p.ts.URL + path)
	if err != nil {
		p.t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw), resp.Header
}

func (p *testPanel) sessionToken() string {
	p.t.Helper()
	// The session cookie is scoped to the panel base path, so query the jar
	// with a URL inside that path.
	u, err := url.Parse(p.ts.URL + "/panel/")
	if err != nil {
		p.t.Fatal(err)
	}
	for _, c := range p.hc.Jar.Cookies(u) {
		if c.Name == sessionCookie {
			return c.Value
		}
	}
	return ""
}

func expectStatus(t *testing.T, label string, got apiResp, want int) {
	t.Helper()
	if got.status != want {
		t.Fatalf("%s: status %d, want %d\n%s", label, got.status, want, got.body)
	}
}

func expectErrMsg(t *testing.T, label string, got apiResp, substr string) {
	t.Helper()
	m := got.obj(t)
	msg, _ := m["error"].(string)
	if msg == "" {
		t.Fatalf("%s: expected error message, got %s", label, got.body)
	}
	if substr != "" && !strings.Contains(msg, substr) {
		t.Fatalf("%s: error %q does not contain %q", label, msg, substr)
	}
}

// ---------------------------------------------------------------------------

func TestPanelSetupFlowAndEmbeddedAssets(t *testing.T) {
	p := newTestPanel(t, false)

	// Unauthenticated navigation: / -> /panel/ -> /panel/setup.
	code, _, hdr := p.rawGet("/", false)
	if code != http.StatusFound || hdr.Get("Location") != "/panel/" {
		t.Fatalf("GET / = %d Location %q", code, hdr.Get("Location"))
	}
	code, _, hdr = p.rawGet("/panel/", false)
	if code != http.StatusFound || hdr.Get("Location") != "/panel/setup" {
		t.Fatalf("GET /panel/ = %d Location %q", code, hdr.Get("Location"))
	}
	code, body, hdr := p.rawGet("/panel/setup", false)
	if code != http.StatusOK || !strings.Contains(body, `dir="rtl"`) || !strings.Contains(body, "/panel/static/setup.js") {
		t.Fatalf("setup page broken: %d", code)
	}
	if csp := hdr.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Fatalf("unexpected CSP: %q", csp)
	}
	if hdr.Get("X-Frame-Options") != "DENY" || hdr.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing security headers: %+v", hdr)
	}

	// Status endpoint and protection before setup.
	resp := p.request(http.MethodGet, "/panel/api/setup/status", nil)
	expectStatus(t, "setup status", resp, http.StatusOK)
	if m := resp.obj(t); m["initialized"] != false {
		t.Fatalf("expected initialized=false: %+v", m)
	}
	expectStatus(t, "overview before setup", p.request(http.MethodGet, "/panel/api/overview", nil), http.StatusUnauthorized)

	// Wrong setup code is rejected.
	resp = p.request(http.MethodPost, "/panel/api/setup", map[string]any{
		"setup_code": "wrong", "username": "admin", "password": testAdminPass,
	})
	expectStatus(t, "setup wrong code", resp, http.StatusForbidden)

	setupCode := p.srv.SetupCode()
	if len(setupCode) < 6 {
		t.Fatalf("setup code missing or too short: %q", setupCode)
	}
	// Weak password / invalid username rejected with the right code.
	resp = p.request(http.MethodPost, "/panel/api/setup", map[string]any{
		"setup_code": setupCode, "username": "admin", "password": "short",
	})
	expectStatus(t, "setup short password", resp, http.StatusBadRequest)
	resp = p.request(http.MethodPost, "/panel/api/setup", map[string]any{
		"setup_code": setupCode, "username": "a", "password": testAdminPass,
	})
	expectStatus(t, "setup bad username", resp, http.StatusBadRequest)

	// Valid setup creates the admin and signs the browser in.
	resp = p.request(http.MethodPost, "/panel/api/setup", map[string]any{
		"setup_code": setupCode, "username": testAdminUser, "password": testAdminPass,
	})
	expectStatus(t, "setup", resp, http.StatusOK)
	m := resp.obj(t)
	p.csrf, _ = m["csrf"].(string)
	if m["user"] != testAdminUser || p.csrf == "" || m["base"] != "/panel" {
		t.Fatalf("unexpected setup response: %+v", m)
	}
	if p.sessionToken() == "" {
		t.Fatal("setup did not set a session cookie")
	}
	if _, err := os.Stat(p.dir + "/setup-code.txt"); !os.IsNotExist(err) {
		t.Fatalf("setup-code.txt should be removed after setup (err=%v)", err)
	}
	// A second setup attempt is refused.
	resp = p.request(http.MethodPost, "/panel/api/setup", map[string]any{
		"setup_code": setupCode, "username": "other", "password": testAdminPass,
	})
	expectStatus(t, "second setup", resp, http.StatusConflict)

	// Setup page now redirects to login; login page renders.
	code, _, hdr = p.rawGet("/panel/setup", false)
	if code != http.StatusFound || hdr.Get("Location") != "/panel/login" {
		t.Fatalf("setup after init = %d Location %q", code, hdr.Get("Location"))
	}
	code, body, _ = p.rawGet("/panel/login", false)
	if code != http.StatusOK || !strings.Contains(body, "/panel/static/login.js") {
		t.Fatalf("login page broken: %d", code)
	}

	// /api/me works with the fresh session cookie.
	resp = p.request(http.MethodGet, "/panel/api/me", nil)
	expectStatus(t, "me after setup", resp, http.StatusOK)
	me := resp.obj(t)
	for k, want := range map[string]any{
		"user": testAdminUser, "base": "/panel", "role": "hub", "dry_run": true,
		"totp_enabled": false, "product": version.ProductName,
	} {
		if me[k] != want {
			t.Errorf("me[%q] = %v, want %v", k, me[k], want)
		}
	}

	// App shell is served with every referenced static asset available.
	code, body, _ = p.rawGet("/panel/", true)
	if code != http.StatusOK || !strings.Contains(body, `id="app"`) || !strings.Contains(body, `dir="rtl"`) {
		t.Fatalf("app page broken: %d", code)
	}
	if !strings.Contains(body, "/panel/static/page-tunnels.js?v="+version.Version) {
		t.Fatalf("app page does not version page-tunnels.js for cache busting")
	}
	assetRe := regexp.MustCompile(`(?:src|href)="(/panel/static/[^"#]+)"`)
	matches := assetRe.FindAllStringSubmatch(body, -1)
	if len(matches) < 8 {
		t.Fatalf("expected all static assets referenced, found %d", len(matches))
	}
	for _, mt := range matches {
		if !strings.Contains(mt[1], "?v=") {
			t.Errorf("asset %s is not versioned for cache busting", mt[1])
		}
		code, asset, hdr := p.rawGet(mt[1], false)
		if code != http.StatusOK || len(asset) == 0 {
			t.Errorf("asset %s not served: %d", mt[1], code)
		}
		assetPath := strings.SplitN(mt[1], "?", 2)[0]
		if strings.HasSuffix(assetPath, ".js") && !strings.Contains(hdr.Get("Content-Type"), "javascript") {
			t.Errorf("asset %s has unexpected content type %q", mt[1], hdr.Get("Content-Type"))
		}
		if cc := hdr.Get("Cache-Control"); !strings.Contains(cc, "no-cache") {
			t.Errorf("asset %s has non-revalidating Cache-Control %q", mt[1], cc)
		}
	}
	// Unknown API paths return JSON 404, not the SPA shell.
	resp = p.request(http.MethodGet, "/panel/api/nope", nil)
	expectStatus(t, "unknown api", resp, http.StatusNotFound)
	expectErrMsg(t, "unknown api", resp, "")
}

func TestPanelLoginCSRFAndOrigin(t *testing.T) {
	p := newTestPanel(t, true)

	// Unauthenticated access is rejected with 401 JSON for API and redirect for pages.
	expectStatus(t, "overview anonymous", p.request(http.MethodGet, "/panel/api/overview", nil), http.StatusUnauthorized)
	code, _, hdr := p.rawGet("/panel/", false)
	if code != http.StatusFound || hdr.Get("Location") != "/panel/login" {
		t.Fatalf("anonymous app page = %d Location %q", code, hdr.Get("Location"))
	}

	// Wrong password is 401 and does not set a session.
	resp := p.login(testAdminUser, "wrong-password", "")
	expectStatus(t, "login wrong password", resp, http.StatusUnauthorized)
	expectErrMsg(t, "login wrong password", resp, "")
	if p.sessionToken() != "" {
		t.Fatal("session cookie set on failed login")
	}

	// Non-JSON content type is rejected.
	resp = p.request(http.MethodPost, "/panel/api/login", []byte(`{"username":"admin","password":"x"}`), func(r *http.Request) {
		r.Header.Set("Content-Type", "text/plain")
	})
	expectStatus(t, "login wrong content type", resp, http.StatusBadRequest)

	// Correct credentials.
	resp = p.login(testAdminUser, testAdminPass, "")
	expectStatus(t, "login", resp, http.StatusOK)
	m := resp.obj(t)
	if m["user"] != testAdminUser || p.csrf == "" {
		t.Fatalf("unexpected login response: %+v", m)
	}
	if p.sessionToken() == "" {
		t.Fatal("login did not set session cookie")
	}

	// CSRF: missing token and wrong token are rejected for mutations.
	newNode := map[string]any{"name": "Node One", "public_ip": "198.51.100.20", "agent_url": "https://127.0.0.1:1"}
	expectStatus(t, "node without csrf", p.request(http.MethodPost, "/panel/api/nodes", newNode, withoutCSRF), http.StatusForbidden)
	expectStatus(t, "node wrong csrf", p.request(http.MethodPost, "/panel/api/nodes", newNode, func(r *http.Request) {
		r.Header.Set("X-CSRF-Token", "not-the-token")
	}), http.StatusForbidden)

	// Origin check: a cross-origin browser request is refused even with a valid CSRF token.
	expectStatus(t, "node evil origin", p.request(http.MethodPost, "/panel/api/nodes", newNode, func(r *http.Request) {
		r.Header.Set("Origin", "http://evil.example")
	}), http.StatusForbidden)
	expectStatus(t, "node null origin", p.request(http.MethodPost, "/panel/api/nodes", newNode, func(r *http.Request) {
		r.Header.Set("Origin", "null")
	}), http.StatusForbidden)

	// Same-origin request with CSRF succeeds.
	resp = p.request(http.MethodPost, "/panel/api/nodes", newNode, func(r *http.Request) {
		r.Header.Set("Origin", p.ts.URL)
	})
	expectStatus(t, "node same origin", resp, http.StatusCreated)
	nodeID := resp.obj(t)["node"].(map[string]any)["id"].(string)

	// Logout revokes the session server-side, not just the cookie.
	token := p.sessionToken()
	resp = p.request(http.MethodPost, "/panel/api/logout", nil)
	expectStatus(t, "logout", resp, http.StatusOK)
	expectStatus(t, "me after logout", p.request(http.MethodGet, "/panel/api/me", nil), http.StatusUnauthorized)
	// Replaying the revoked cookie must fail.
	resp = p.request(http.MethodGet, "/panel/api/overview", nil, func(r *http.Request) {
		r.SetBasicAuth("", "")
		r.Header.Set("Cookie", sessionCookie+"="+token)
	})
	expectStatus(t, "replayed revoked cookie", resp, http.StatusUnauthorized)
	_ = nodeID
}

func TestPanelLoginRateLimit(t *testing.T) {
	p := newTestPanel(t, true)
	for i := 0; i < 6; i++ {
		resp := p.login(testAdminUser, "definitely-wrong", "")
		expectStatus(t, "failed login", resp, http.StatusUnauthorized)
	}
	// Even the correct password is now throttled for this IP.
	resp := p.login(testAdminUser, testAdminPass, "")
	expectStatus(t, "rate limited login", resp, http.StatusTooManyRequests)
	if p.sessionToken() != "" {
		t.Fatal("session created while rate limited")
	}
}

func TestPanelFullFlow(t *testing.T) {
	p := newTestPanel(t, true)
	resp := p.login(testAdminUser, testAdminPass, "")
	expectStatus(t, "login", resp, http.StatusOK)

	// ---------- overview ----------
	resp = p.request(http.MethodGet, "/panel/api/overview", nil)
	expectStatus(t, "overview", resp, http.StatusOK)
	ov := resp.obj(t)
	if ov["dry_run"] != true || ov["role"] != "hub" {
		t.Fatalf("unexpected overview flags: %+v", ov)
	}
	engines := ov["engines"].([]any)
	if len(engines) != 5 {
		t.Fatalf("expected 5 engines, got %d", len(engines))
	}
	panelInfo := ov["panel"].(map[string]any)
	if panelInfo["base"] != "/panel" || panelInfo["public_ip"] != "203.0.113.10" {
		t.Fatalf("unexpected panel info: %+v", panelInfo)
	}
	counts := ov["counts"].(map[string]any)
	if counts["nodes"].(float64) != 0 || counts["tunnels"].(float64) != 0 {
		t.Fatalf("unexpected initial counts: %+v", counts)
	}

	// engines endpoint mirrors overview.
	resp = p.request(http.MethodGet, "/panel/api/engines", nil)
	expectStatus(t, "engines", resp, http.StatusOK)
	gotEngines := map[string]bool{}
	for _, raw := range resp.obj(t)["engines"].([]any) {
		e := raw.(map[string]any)
		gotEngines[e["name"].(string)] = true
		if e["ready"] != true || e["label"] == "" {
			t.Errorf("engine not ready or unlabeled in dry-run: %+v", e)
		}
	}
	for _, name := range []string{"gre-frp", "backhaul", "xray", "gre-link", "sarab"} {
		if !gotEngines[name] {
			t.Errorf("engine %s missing", name)
		}
	}

	// diagnostics returns checks.
	resp = p.request(http.MethodGet, "/panel/api/diagnostics", nil)
	expectStatus(t, "diagnostics", resp, http.StatusOK)
	diag := resp.obj(t)
	checks := diag["checks"].([]any)
	if len(checks) < 6 || diag["dry_run"] != true {
		t.Fatalf("unexpected diagnostics: %+v", diag)
	}
	for _, raw := range checks {
		c := raw.(map[string]any)
		if c["name"] == "" || c["level"] == "" || c["detail"] == "" {
			t.Errorf("incomplete diagnostic check: %+v", c)
		}
	}

	// ---------- nodes ----------
	resp = p.request(http.MethodPost, "/panel/api/nodes", map[string]any{
		"name": "Germany 1", "public_ip": "198.51.100.20", "region": "EU", "provider": "Hetzner",
		"agent_url": "https://127.0.0.1:1",
	})
	expectStatus(t, "create node", resp, http.StatusCreated)
	created := resp.obj(t)
	node := created["node"].(map[string]any)
	nodeID := node["id"].(string)
	token := node["agent_token"].(string)
	if !strings.HasPrefix(nodeID, "node_") || len(token) < 32 {
		t.Fatalf("unexpected node identity: id=%q token len=%d", nodeID, len(token))
	}
	if node["enabled"] != true || node["agent_url"] != "https://127.0.0.1:1" || node["public_ip"] != "198.51.100.20" {
		t.Fatalf("unexpected node fields: %+v", node)
	}
	bundle := created["bundle"].(map[string]any)
	cfg := bundle["config"].(map[string]any)
	if cfg["token"] != token || cfg["node_id"] != nodeID || cfg["node_name"] != "Germany 1" ||
		cfg["public_ip"] != "198.51.100.20" || cfg["listen"] != ":8443" ||
		cfg["hub_url"] != "http://203.0.113.10:8080/panel/" {
		t.Fatalf("unexpected bundle config: %+v", cfg)
	}
	cmd := bundle["command"].(string)
	for _, want := range []string{
		"curl -fsSL " + version.InstallURL(), "| sudo bash -s -- agent",
		"--token '" + token + "'", "--node-id '" + nodeID + "'", "--node-name 'Germany 1'",
		"--public-ip 198.51.100.20", "--listen :8443", "--hub-url 'http://203.0.113.10:8080/panel/'",
	} {
		if !strings.Contains(cmd, want) {
			t.Errorf("bundle command missing %q:\n%s", want, cmd)
		}
	}
	if bundle["install_url"] != version.InstallURL() || !strings.HasPrefix(bundle["local_command"].(string), "sudo speedvpntunell agent --token '") {
		t.Errorf("unexpected bundle fields: %+v", bundle)
	}
	steps := bundle["steps"].([]any)
	if len(steps) < 3 {
		t.Errorf("expected setup steps, got %+v", steps)
	}

	// Invalid node inputs.
	badNodes := []struct {
		label string
		body  map[string]any
		want  int
	}{
		{"bad ip", map[string]any{"name": "Bad", "public_ip": "999.1.1.1"}, http.StatusBadRequest},
		{"bad name", map[string]any{"name": "x", "public_ip": "198.51.100.30"}, http.StatusBadRequest},
		{"bad agent url", map[string]any{"name": "Bad", "public_ip": "198.51.100.31", "agent_url": "ftp://x"}, http.StatusBadRequest},
		{"short token", map[string]any{"name": "Bad", "public_ip": "198.51.100.32", "agent_token": "short"}, http.StatusBadRequest},
		{"duplicate", map[string]any{"name": "Dup", "public_ip": "198.51.100.20", "agent_url": "https://127.0.0.1:1"}, http.StatusConflict},
	}
	for _, tc := range badNodes {
		resp = p.request(http.MethodPost, "/panel/api/nodes", tc.body)
		expectStatus(t, tc.label, resp, tc.want)
	}

	// Node list + bundle fetch.
	resp = p.request(http.MethodGet, "/panel/api/nodes", nil)
	expectStatus(t, "list nodes", resp, http.StatusOK)
	if len(resp.obj(t)["nodes"].([]any)) != 1 {
		t.Fatal("expected exactly one node")
	}
	resp = p.request(http.MethodGet, "/panel/api/nodes/"+nodeID+"/bundle", nil)
	expectStatus(t, "get bundle", resp, http.StatusOK)
	if resp.obj(t)["bundle"].(map[string]any)["agent_token"] != token {
		t.Fatal("bundle token mismatch")
	}
	expectStatus(t, "bundle unknown node", p.request(http.MethodGet, "/panel/api/nodes/node_missing/bundle", nil), http.StatusNotFound)

	// Check an unreachable agent: answers 200 with online=false and a stored error.
	resp = p.request(http.MethodPost, "/panel/api/nodes/"+nodeID+"/check", nil)
	expectStatus(t, "check node", resp, http.StatusOK)
	chk := resp.obj(t)
	if chk["online"] != false {
		t.Fatalf("expected unreachable node to be offline: %+v", chk)
	}
	nodeAfter := chk["node"].(map[string]any)
	if nodeAfter["last_error"] == "" || nodeAfter["online"] != false {
		t.Fatalf("expected persisted last_error: %+v", nodeAfter)
	}

	// Update node name, preserving the token.
	resp = p.request(http.MethodPut, "/panel/api/nodes/"+nodeID, map[string]any{
		"name": "Germany 2", "public_ip": "198.51.100.20", "region": "EU", "provider": "Hetzner",
		"agent_url": "https://127.0.0.1:1",
	})
	expectStatus(t, "update node", resp, http.StatusOK)
	upd := resp.obj(t)
	if upd["node"].(map[string]any)["name"] != "Germany 2" || upd["node"].(map[string]any)["agent_token"] != token {
		t.Fatalf("node update failed: %+v", upd["node"])
	}
	if !strings.Contains(upd["bundle"].(map[string]any)["command"].(string), "--node-name 'Germany 2'") {
		t.Fatal("bundle not refreshed after node update")
	}
	expectStatus(t, "update unknown node", p.request(http.MethodPut, "/panel/api/nodes/node_missing", map[string]any{
		"name": "X", "public_ip": "198.51.100.20",
	}), http.StatusNotFound)

	// ---------- tunnels: gre-frp ----------
	frpBody := map[string]any{
		"name": "SSH Tunnel", "node_id": nodeID, "engine": "gre-frp", "protocol": "tcp",
		"public_port": 2022, "target_port": 22, "auto_start": false, "enabled": true,
	}
	resp = p.request(http.MethodPost, "/panel/api/tunnels", frpBody)
	expectStatus(t, "create gre-frp tunnel", resp, http.StatusCreated)
	createdTun := resp.obj(t)
	if createdTun["apply"] != nil {
		t.Fatalf("auto_start=false should not apply: %+v", createdTun["apply"])
	}
	frp := createdTun["tunnel"].(map[string]any)
	frpID := frp["id"].(string)
	if !strings.HasPrefix(frpID, "tun_") {
		t.Fatalf("unexpected tunnel id: %q", frpID)
	}
	if frp["status"] != "stopped" || frp["control_port"].(float64) != 7100 ||
		frp["gre_local_ip"] != "10.210.0.1" || frp["gre_remote_ip"] != "10.210.0.2" ||
		frp["hub_public_ip"] != "203.0.113.10" || frp["node_name"] != "Germany 2" {
		t.Fatalf("unexpected gre-frp defaults: %+v", frp)
	}
	if len(frp["secret"].(string)) < 16 {
		t.Fatalf("secret was not generated: %q", frp["secret"])
	}

	// Invalid tunnel inputs (all 400).
	tunnelCases := []struct {
		label string
		body  map[string]any
		want  int
	}{
		{"missing node", map[string]any{"name": "T", "node_id": "node_missing", "engine": "gre-frp", "public_port": 2022, "target_port": 22}, http.StatusBadRequest},
		{"bad engine", map[string]any{"name": "T", "node_id": nodeID, "engine": "wireguard", "public_port": 2023, "target_port": 22}, http.StatusBadRequest},
		{"bad protocol", map[string]any{"name": "T", "node_id": nodeID, "engine": "gre-frp", "protocol": "icmp", "public_port": 2023, "target_port": 22}, http.StatusBadRequest},
		{"bad name", map[string]any{"name": "x", "node_id": nodeID, "engine": "gre-frp", "public_port": 2023, "target_port": 22}, http.StatusBadRequest},
		{"panel port", map[string]any{"name": "T", "node_id": nodeID, "engine": "gre-frp", "public_port": 8080, "target_port": 22}, http.StatusBadRequest},
		{"agent port", map[string]any{"name": "T", "node_id": nodeID, "engine": "gre-frp", "public_port": 8443, "target_port": 22}, http.StatusBadRequest},
		{"duplicate public port", map[string]any{"name": "T", "node_id": nodeID, "engine": "gre-frp", "public_port": 2022, "target_port": 22}, http.StatusBadRequest},
		{"duplicate control port", map[string]any{"name": "T", "node_id": nodeID, "engine": "gre-frp", "public_port": 2024, "target_port": 22, "control_port": 7100}, http.StatusBadRequest},
		{"control equals public", map[string]any{"name": "T", "node_id": nodeID, "engine": "gre-frp", "public_port": 2025, "target_port": 22, "control_port": 2025}, http.StatusBadRequest},
		{"control is panel port", map[string]any{"name": "T", "node_id": nodeID, "engine": "gre-frp", "public_port": 2026, "target_port": 22, "control_port": 8080}, http.StatusBadRequest},
		{"missing target port", map[string]any{"name": "T", "node_id": nodeID, "engine": "gre-frp", "public_port": 2027}, http.StatusBadRequest},
		{"short secret", map[string]any{"name": "T", "node_id": nodeID, "engine": "gre-frp", "public_port": 2028, "target_port": 22, "secret": "short"}, http.StatusBadRequest},
		{"only local gre", map[string]any{"name": "T", "node_id": nodeID, "engine": "gre-frp", "public_port": 2029, "target_port": 22, "gre_local_ip": "10.210.8.1"}, http.StatusBadRequest},
		{"mismatched gre subnets", map[string]any{"name": "T", "node_id": nodeID, "engine": "gre-frp", "public_port": 2030, "target_port": 22, "gre_local_ip": "10.210.0.1", "gre_remote_ip": "10.210.4.2"}, http.StatusBadRequest},
		{"same gre host bits", map[string]any{"name": "T", "node_id": nodeID, "engine": "gre-frp", "public_port": 2031, "target_port": 22, "gre_local_ip": "10.210.8.1", "gre_remote_ip": "10.210.8.1"}, http.StatusBadRequest},
		{"gre host bits .3", map[string]any{"name": "T", "node_id": nodeID, "engine": "gre-frp", "public_port": 2032, "target_port": 22, "gre_local_ip": "10.210.8.3", "gre_remote_ip": "10.210.8.2"}, http.StatusBadRequest},
		{"duplicate gre subnet", map[string]any{"name": "T", "node_id": nodeID, "engine": "gre-frp", "public_port": 2033, "target_port": 22, "gre_local_ip": "10.210.0.2", "gre_remote_ip": "10.210.0.1"}, http.StatusBadRequest},
		{"bad iface", map[string]any{"name": "T", "node_id": nodeID, "engine": "gre-frp", "public_port": 2034, "target_port": 22, "hub_iface": "Bad-Iface"}, http.StatusBadRequest},
		{"bad target host", map[string]any{"name": "T", "node_id": nodeID, "engine": "gre-frp", "public_port": 2035, "target_port": 22, "target_host": "bad host!"}, http.StatusBadRequest},
		{"xray udp", map[string]any{"name": "T", "node_id": nodeID, "engine": "xray", "protocol": "udp", "public_port": 2036}, http.StatusBadRequest},
		{"backhaul udp on tcp", map[string]any{"name": "T", "node_id": nodeID, "engine": "backhaul", "protocol": "tcp", "public_port": 2037, "target_port": 53, "engine_config": map[string]any{"transport": "udp"}}, http.StatusBadRequest},
		{"backhaul bad transport", map[string]any{"name": "T", "node_id": nodeID, "engine": "backhaul", "protocol": "tcp", "public_port": 2038, "target_port": 80, "engine_config": map[string]any{"transport": "smtp"}}, http.StatusBadRequest},
		{"xray bad sni", map[string]any{"name": "T", "node_id": nodeID, "engine": "xray", "protocol": "tcp", "public_port": 2039, "engine_config": map[string]any{"server_name": "bad host!"}}, http.StatusBadRequest},
		{"xray bad flow", map[string]any{"name": "T", "node_id": nodeID, "engine": "xray", "protocol": "tcp", "public_port": 2040, "engine_config": map[string]any{"flow": "bogus-flow"}}, http.StatusBadRequest},
		{"gre-link udp", map[string]any{"name": "T", "node_id": nodeID, "engine": "gre-link", "protocol": "udp", "public_port": 2041, "target_port": 80}, http.StatusBadRequest},
	}
	for _, tc := range tunnelCases {
		resp = p.request(http.MethodPost, "/panel/api/tunnels", tc.body)
		if resp.status != tc.want {
			t.Errorf("%s: status %d, want %d\n%s", tc.label, resp.status, tc.want, resp.body)
		}
	}
	if got := len(p.store.Tunnels()); got != 1 {
		t.Fatalf("failed validations created tunnels: %d", got)
	}

	// ---------- apply / status / stop (dry-run, unreachable node) ----------
	resp = p.request(http.MethodPost, "/panel/api/tunnels/"+frpID+"/apply", nil)
	expectStatus(t, "apply gre-frp", resp, http.StatusOK)
	ap := resp.obj(t)
	apply := ap["apply"].(map[string]any)
	if apply["ok"] != false || apply["hub"] == nil || apply["node_error"] == "" {
		t.Fatalf("expected hub-side dry-run success and node failure: %+v", apply)
	}
	hub := apply["hub"].(map[string]any)
	if hub["active"] != true || hub["state"] != "running" {
		t.Fatalf("hub side not running in dry-run: %+v", hub)
	}
	if st := ap["tunnel"].(map[string]any); st["status"] != "degraded" || st["status_message"] == "" {
		t.Fatalf("expected degraded tunnel after node failure: %+v", st)
	}

	resp = p.request(http.MethodPost, "/panel/api/tunnels/"+frpID+"/status", nil)
	expectStatus(t, "status gre-frp", resp, http.StatusOK)
	sp := resp.obj(t)
	if sp["apply"].(map[string]any)["hub"].(map[string]any)["active"] != true {
		t.Fatalf("expected active hub side in status: %+v", sp)
	}
	if sp["tunnel"].(map[string]any)["status"] != "degraded" {
		t.Fatalf("expected degraded status, got %+v", sp["tunnel"])
	}

	resp = p.request(http.MethodPost, "/panel/api/tunnels/"+frpID+"/stop", nil)
	expectStatus(t, "stop gre-frp", resp, http.StatusOK)
	stp := resp.obj(t)
	if stp["tunnel"].(map[string]any)["status"] != "stopped" {
		t.Fatalf("expected stopped after stop: %+v", stp)
	}
	if warnings, _ := stp["warnings"].([]any); len(warnings) == 0 || stp["ok"] != false {
		t.Fatalf("expected node warning while stopping: %+v", stp)
	}

	// ---------- other engines ----------
	// Backhaul over UDP.
	resp = p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "DNS Tunnel", "node_id": nodeID, "engine": "backhaul", "protocol": "udp",
		"public_port": 5353, "target_port": 53, "auto_start": false,
		"engine_config": map[string]any{"transport": "udp", "extra": "ignored"},
	})
	expectStatus(t, "create backhaul udp", resp, http.StatusCreated)
	bhUDP := resp.obj(t)["tunnel"].(map[string]any)
	bhUDPID := bhUDP["id"].(string)
	ec := bhUDP["engine_config"].(map[string]any)
	if len(ec) != 1 || ec["transport"] != "udp" {
		t.Fatalf("engine_config must be sanitized to transport only: %+v", ec)
	}
	if bhUDP["control_port"].(float64) != 7101 || bhUDP["gre_local_ip"] != "10.210.4.1" || bhUDP["gre_remote_ip"] != "10.210.4.2" {
		t.Fatalf("unexpected second tunnel defaults: %+v", bhUDP)
	}

	// Backhaul defaults to tcp transport when no engine_config is provided.
	resp = p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Web Tunnel", "node_id": nodeID, "engine": "backhaul", "protocol": "tcp",
		"public_port": 2023, "target_port": 80, "auto_start": false,
	})
	expectStatus(t, "create backhaul tcp", resp, http.StatusCreated)
	bhTCP := resp.obj(t)["tunnel"].(map[string]any)
	bhTCPID := bhTCP["id"].(string)
	if bhTCP["engine_config"].(map[string]any)["transport"] != "tcp" || bhTCP["control_port"].(float64) != 7102 ||
		bhTCP["gre_local_ip"] != "10.210.8.1" || bhTCP["gre_remote_ip"] != "10.210.8.2" {
		t.Fatalf("unexpected third tunnel defaults: %+v", bhTCP)
	}
	// A caller-supplied secret is preserved and a fixed control port is honored.
	resp = p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Custom Tunnel", "node_id": nodeID, "engine": "gre-frp", "protocol": "tcp",
		"public_port": 2024, "target_port": 2222, "control_port": 7200, "secret": "custom-secret-value-123456",
		"auto_start": false, "enabled": false,
	})
	expectStatus(t, "create custom tunnel", resp, http.StatusCreated)
	custom := resp.obj(t)["tunnel"].(map[string]any)
	customID := custom["id"].(string)
	if custom["control_port"].(float64) != 7200 || custom["secret"] != "custom-secret-value-123456" || custom["enabled"] != false {
		t.Fatalf("unexpected custom tunnel: %+v", custom)
	}
	// Disabled tunnel cannot be applied or restarted.
	expectStatus(t, "apply disabled", p.request(http.MethodPost, "/panel/api/tunnels/"+customID+"/apply", nil), http.StatusConflict)
	expectStatus(t, "restart disabled", p.request(http.MethodPost, "/panel/api/tunnels/"+customID+"/restart", nil), http.StatusConflict)

	// ---------- Xray ----------
	resp = p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Xray Main", "node_id": nodeID, "engine": "xray", "protocol": "tcp",
		"public_port": 9443, "auto_start": false,
		"engine_config": map[string]any{
			"server_name": "Example.COM", "flow": "xtls-rprx-vision",
			"uuid": "attacker-supplied", "private_key": "attacker-supplied", "public_key": "attacker-supplied", "short_id": "evil",
		},
	})
	expectStatus(t, "create xray", resp, http.StatusCreated)
	xr := resp.obj(t)["tunnel"].(map[string]any)
	xrID := xr["id"].(string)
	xc := xr["engine_config"].(map[string]any)
	if xc["server_name"] != "example.com" || xc["dest"] != "example.com:443" || xc["flow"] != "xtls-rprx-vision" {
		t.Fatalf("unexpected xray engine config: %+v", xc)
	}
	if xc["uuid"] == "attacker-supplied" || xc["private_key"] == "attacker-supplied" || xc["public_key"] == "attacker-supplied" || xc["short_id"] == "evil" {
		t.Fatalf("incoming key material must be ignored: %+v", xc)
	}
	uuidRe := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if !uuidRe.MatchString(xc["uuid"].(string)) {
		t.Fatalf("uuid is not a v4 UUID: %v", xc["uuid"])
	}
	for _, k := range []string{"private_key", "public_key", "short_id"} {
		if len(xc[k].(string)) < 6 {
			t.Errorf("generated %s missing: %+v", k, xc)
		}
	}
	if xr["target_port"].(float64) != 10443 || xr["control_port"].(float64) != 0 {
		t.Fatalf("unexpected xray ports: target=%v control=%v", xr["target_port"], xr["control_port"])
	}
	link, _ := xr["client_link"].(string)
	for _, want := range []string{
		"vless://" + xc["uuid"].(string) + "@203.0.113.10:9443?",
		"security=reality", "sni=example.com", "pbk=" + xc["public_key"].(string),
		"sid=" + xc["short_id"].(string), "flow=xtls-rprx-vision", "#Xray Main",
	} {
		if !strings.Contains(link, want) {
			t.Errorf("xray client link missing %q: %s", want, link)
		}
	}
	privBefore := xc["private_key"].(string)

	// Update: disabling flow ("none") and keeping generated keys.
	xrayUpdate := func(engineConfig map[string]any) apiResp {
		body := map[string]any{
			"name": "Xray Main", "node_id": nodeID, "engine": "xray", "protocol": "tcp",
			"public_port": 9443, "target_port": 10443, "auto_start": false, "enabled": true,
		}
		if engineConfig != nil {
			body["engine_config"] = engineConfig
		}
		return p.request(http.MethodPut, "/panel/api/tunnels/"+xrID, body)
	}
	resp = xrayUpdate(map[string]any{"flow": "none"})
	expectStatus(t, "xray disable flow", resp, http.StatusOK)
	xrUpd := resp.obj(t)["tunnel"].(map[string]any)
	xcUpd := xrUpd["engine_config"].(map[string]any)
	if xcUpd["flow"] != "" || xcUpd["private_key"] != privBefore || xcUpd["server_name"] != "example.com" {
		t.Fatalf("flow=none update broke config: %+v", xcUpd)
	}
	if strings.Contains(xrUpd["client_link"].(string), "flow=") {
		t.Fatalf("client link must not contain flow when disabled: %s", xrUpd["client_link"])
	}
	// Update: new SNI, flow re-enabled, other keys preserved.
	resp = xrayUpdate(map[string]any{"server_name": "www.cloudflare.com", "flow": "xtls-rprx-vision"})
	expectStatus(t, "xray update sni", resp, http.StatusOK)
	xc2 := resp.obj(t)["tunnel"].(map[string]any)["engine_config"].(map[string]any)
	if xc2["server_name"] != "www.cloudflare.com" || xc2["dest"] != "www.cloudflare.com:443" ||
		xc2["flow"] != "xtls-rprx-vision" || xc2["private_key"] != privBefore || xc2["uuid"] != xc["uuid"] {
		t.Fatalf("unexpected xray config after update: %+v", xc2)
	}
	// Update without engine_config keeps everything.
	resp = xrayUpdate(nil)
	expectStatus(t, "xray update without config", resp, http.StatusOK)
	if got := resp.obj(t)["tunnel"].(map[string]any)["engine_config"].(map[string]any); got["server_name"] != "www.cloudflare.com" || got["private_key"] != privBefore {
		t.Fatalf("engine config lost when omitted: %+v", got)
	}
	expectStatus(t, "xray update bad sni", xrayUpdate(map[string]any{"server_name": "bad host!"}), http.StatusBadRequest)
	expectStatus(t, "xray update bad flow", xrayUpdate(map[string]any{"flow": "bogus"}), http.StatusBadRequest)

	// ---------- Xray Direct Download (XHTTP + REALITY) ----------
	resp = p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Xray Direct", "node_id": nodeID, "engine": "xray", "protocol": "tcp",
		"public_port": 9444, "target_port": 10444, "auto_start": false,
		"engine_config": map[string]any{
			"direct_download": true, "path": "custom/xhttp", "flow": "xtls-rprx-vision",
			"uuid": "attacker-supplied",
		},
	})
	expectStatus(t, "create xray direct", resp, http.StatusCreated)
	xd := resp.obj(t)["tunnel"].(map[string]any)
	xdID := xd["id"].(string)
	xdc := xd["engine_config"].(map[string]any)
	if xd["direct_download"] != true || xd["node_public_ip"] != "198.51.100.20" ||
		xdc["direct_download"] != true || xdc["path"] != "/custom/xhttp" || xdc["uuid"] == "attacker-supplied" {
		t.Fatalf("unexpected xray direct tunnel: %+v", xd)
	}
	directLink, _ := xd["direct_link"].(string)
	spareLink, _ := xd["spare_link"].(string)
	clientLink, _ := xd["client_link"].(string)
	if directLink == "" || spareLink == "" || directLink != clientLink {
		t.Fatalf("expected direct + spare links with client_link=direct_link: direct=%q spare=%q client=%q", directLink, spareLink, clientLink)
	}
	du, err := url.Parse(directLink)
	if err != nil {
		t.Fatalf("parse direct link: %v", err)
	}
	dq := du.Query()
	if du.Host != "203.0.113.10:9444" || dq.Get("type") != "xhttp" || dq.Get("path") != "/custom/xhttp" ||
		dq.Get("mode") != "auto" || dq.Get("flow") != "" {
		t.Fatalf("unexpected direct link: %s", directLink)
	}
	var directExtra map[string]any
	if err := json.Unmarshal([]byte(dq.Get("extra")), &directExtra); err != nil {
		t.Fatalf("direct link extra is not JSON: %v (%q)", err, dq.Get("extra"))
	}
	ds, ok := directExtra["downloadSettings"].(map[string]any)
	if !ok {
		t.Fatalf("direct link missing downloadSettings: %+v", directExtra)
	}
	if ds["address"] != "198.51.100.20" || ds["port"].(float64) != 10444 || ds["network"] != "xhttp" || ds["security"] != "reality" {
		t.Fatalf("unexpected downloadSettings: %+v", ds)
	}
	drs := ds["realitySettings"].(map[string]any)
	if drs["password"] != xdc["public_key"] || drs["shortId"] != xdc["short_id"] || drs["serverName"] != "www.cloudflare.com" {
		t.Fatalf("unexpected download realitySettings: %+v", drs)
	}
	su, err := url.Parse(spareLink)
	if err != nil {
		t.Fatalf("parse spare link: %v", err)
	}
	sq := su.Query()
	var spareExtra map[string]any
	if err := json.Unmarshal([]byte(sq.Get("extra")), &spareExtra); err != nil {
		t.Fatalf("spare link extra is not JSON: %v", err)
	}
	if su.Host != "203.0.113.10:9444" || sq.Get("type") != "xhttp" || sq.Get("flow") != "" {
		t.Fatalf("unexpected spare link: %s", spareLink)
	}
	if _, hasDownload := spareExtra["downloadSettings"]; hasDownload {
		t.Fatalf("spare link must not carry downloadSettings: %+v", spareExtra)
	}

	// Enabling Direct Download on an existing TCP+Vision tunnel via edit gives
	// it XHTTP links; disabling it restores the plain TCP link.
	resp = xrayUpdate(map[string]any{"direct_download": true})
	expectStatus(t, "xray enable direct", resp, http.StatusOK)
	xrDirect := resp.obj(t)["tunnel"].(map[string]any)
	if xrDirect["direct_download"] != true || xrDirect["direct_link"] == nil ||
		!strings.Contains(xrDirect["direct_link"].(string), "type=xhttp") ||
		!strings.Contains(xrDirect["client_link"].(string), "@203.0.113.10:9443?") {
		t.Fatalf("enabling direct did not produce XHTTP links: %+v", xrDirect)
	}
	resp = xrayUpdate(map[string]any{"direct_download": false})
	expectStatus(t, "xray disable direct", resp, http.StatusOK)
	xrPlain := resp.obj(t)["tunnel"].(map[string]any)
	if xrPlain["direct_download"] == true || xrPlain["direct_link"] != nil ||
		!strings.Contains(xrPlain["client_link"].(string), "type=tcp") {
		t.Fatalf("disabling direct did not restore the TCP link: %+v", xrPlain)
	}

	// Direct download validation: bad flag, bad path, and target port clashes on
	// the same foreign server (in both directions) are refused.
	expectStatus(t, "xray direct bad flag", p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Bad Direct", "node_id": nodeID, "engine": "xray", "public_port": 9445, "target_port": 10445, "auto_start": false,
		"engine_config": map[string]any{"direct_download": "maybe"},
	}), http.StatusBadRequest)
	expectStatus(t, "xray direct bad path", p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Bad Path", "node_id": nodeID, "engine": "xray", "public_port": 9445, "target_port": 10445, "auto_start": false,
		"engine_config": map[string]any{"direct_download": true, "path": "bad path!"},
	}), http.StatusBadRequest)
	expectStatus(t, "xray direct target clash", p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Clash Direct", "node_id": nodeID, "engine": "xray", "public_port": 9446, "target_port": 10444, "auto_start": false,
		"engine_config": map[string]any{"direct_download": true},
	}), http.StatusBadRequest)
	expectStatus(t, "xray plain vs direct target clash", p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Clash Plain", "node_id": nodeID, "engine": "xray", "public_port": 9447, "target_port": 10444, "auto_start": false,
	}), http.StatusBadRequest)

	// ---------- GRE link ----------
	resp = p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Local Web", "node_id": nodeID, "engine": "gre-link", "protocol": "tcp",
		"public_port": 8081, "target_port": 80, "target_host": "10.210.0.2", "auto_start": false,
	})
	expectStatus(t, "create gre-link", resp, http.StatusCreated)
	gl := resp.obj(t)["tunnel"].(map[string]any)
	glID := gl["id"].(string)
	if gl["target_host"] != "10.210.0.2" || gl["control_port"].(float64) != 0 || gl["status"] != "stopped" {
		t.Fatalf("unexpected gre-link tunnel: %+v", gl)
	}

	// Node deletion is refused while tunnels depend on it.
	expectStatus(t, "delete node with tunnels", p.request(http.MethodDelete, "/panel/api/nodes/"+nodeID, nil), http.StatusConflict)

	// ---------- lists & counts ----------
	resp = p.request(http.MethodGet, "/panel/api/tunnels", nil)
	expectStatus(t, "list tunnels", resp, http.StatusOK)
	tunList := resp.obj(t)["tunnels"].([]any)
	if len(tunList) != 7 { // gre-frp, backhaul udp, backhaul tcp, custom frp, xray, xray direct, gre-link
		t.Fatalf("expected 7 tunnels, got %d", len(tunList))
	}
	ids := map[string]bool{}
	for _, raw := range tunList {
		ids[raw.(map[string]any)["id"].(string)] = true
	}
	for _, id := range []string{frpID, bhUDPID, bhTCPID, customID, xrID, xdID, glID} {
		if !ids[id] {
			t.Errorf("tunnel %s missing from list", id)
		}
	}
	resp = p.request(http.MethodGet, "/panel/api/tunnels/"+frpID, nil)
	expectStatus(t, "get tunnel", resp, http.StatusOK)
	if resp.obj(t)["tunnel"].(map[string]any)["name"] != "SSH Tunnel" {
		t.Fatal("unexpected tunnel payload")
	}
	expectStatus(t, "get missing tunnel", p.request(http.MethodGet, "/panel/api/tunnels/tun_missing", nil), http.StatusNotFound)

	resp = p.request(http.MethodGet, "/panel/api/overview", nil)
	expectStatus(t, "overview after creates", resp, http.StatusOK)
	counts = resp.obj(t)["counts"].(map[string]any)
	if counts["nodes"].(float64) != 1 || counts["tunnels"].(float64) != 7 || counts["running_tunnels"].(float64) != 0 {
		t.Fatalf("unexpected counts: %+v", counts)
	}

	// ---------- path test ----------
	expectStatus(t, "path test bad target", p.request(http.MethodPost, "/panel/api/path-test", map[string]any{"node_id": nodeID, "target": "bad host", "port": 80}), http.StatusBadRequest)
	expectStatus(t, "path test bad port", p.request(http.MethodPost, "/panel/api/path-test", map[string]any{"node_id": nodeID, "target": "127.0.0.1", "port": 0}), http.StatusBadRequest)
	resp = p.request(http.MethodPost, "/panel/api/path-test", map[string]any{"node_id": nodeID, "target": "127.0.0.1", "port": 1, "count": 1})
	expectStatus(t, "path test", resp, http.StatusOK)
	pt := resp.obj(t)
	if pt["target"] != "127.0.0.1" || pt["hub"] == nil || pt["node_error"] == "" || pt["node_name"] != "Germany 2" {
		t.Fatalf("unexpected path test response: %+v", pt)
	}

	// ---------- settings ----------
	resp = p.request(http.MethodGet, "/panel/api/settings", nil)
	expectStatus(t, "get settings", resp, http.StatusOK)
	settingsResp := resp.obj(t)
	if settingsResp["settings"].(map[string]any)["public_ip"] != "203.0.113.10" ||
		settingsResp["info"].(map[string]any)["install_url"] != version.InstallURL() ||
		settingsResp["info"].(map[string]any)["repo"] != version.RepoSlug {
		t.Fatalf("unexpected settings payload: %+v", settingsResp)
	}
	settingsBody := map[string]any{
		"public_ip": "203.0.113.11", "frps_binary": "/usr/local/bin/frps", "frpc_binary": "/usr/local/bin/frpc",
		"backhaul_binary": "/usr/local/bin/backhaul", "xray_binary": "/usr/local/bin/xray",
		"telegram_token": "", "telegram_chat": "", "webhook_url": "",
	}
	resp = p.request(http.MethodPut, "/panel/api/settings", settingsBody)
	expectStatus(t, "update settings", resp, http.StatusOK)
	if resp.obj(t)["ok"] != true {
		t.Fatalf("settings update not ok: %s", resp.body)
	}
	resp = p.request(http.MethodGet, "/panel/api/tunnels/"+xrID, nil)
	expectStatus(t, "get xray after settings", resp, http.StatusOK)
	xrAfterSettings := resp.obj(t)["tunnel"].(map[string]any)
	if xrAfterSettings["hub_public_ip"] != "203.0.113.11" || !strings.Contains(xrAfterSettings["client_link"].(string), "@203.0.113.11:9443?") {
		t.Fatalf("tunnel hub IP / client link not synced: %+v", xrAfterSettings)
	}
	resp = p.request(http.MethodGet, "/panel/api/tunnels/"+xdID, nil)
	expectStatus(t, "get xray direct after settings", resp, http.StatusOK)
	xdAfterSettings := resp.obj(t)["tunnel"].(map[string]any)
	if dl, _ := xdAfterSettings["direct_link"].(string); !strings.Contains(dl, "@203.0.113.11:9444?") || !strings.Contains(dl, "198.51.100.20") {
		t.Fatalf("direct link not synced after hub IP change: %s", dl)
	}
	resp = p.request(http.MethodGet, "/panel/api/settings", nil)
	if got := resp.obj(t)["settings"].(map[string]any); got["public_ip"] != "203.0.113.11" || got["frps_binary"] != "/usr/local/bin/frps" {
		t.Fatalf("settings not persisted: %+v", got)
	}
	// Invalid settings.
	badSettings := []struct {
		label string
		mut   func(map[string]any)
	}{
		{"bad public ip", func(b map[string]any) { b["public_ip"] = "not-an-ip" }},
		{"telegram token without chat", func(b map[string]any) { b["telegram_token"] = "123:abc" }},
		{"bad webhook", func(b map[string]any) { b["webhook_url"] = "ftp://example.com/hook" }},
		{"binary option injection", func(b map[string]any) { b["frps_binary"] = "--help" }},
	}
	for _, tc := range badSettings {
		b := map[string]any{}
		for k, v := range settingsBody {
			b[k] = v
		}
		tc.mut(b)
		expectStatus(t, tc.label, p.request(http.MethodPut, "/panel/api/settings", b), http.StatusBadRequest)
	}
	// Restore the original public IP for the remaining assertions.
	settingsBody["public_ip"] = "203.0.113.10"
	expectStatus(t, "restore settings", p.request(http.MethodPut, "/panel/api/settings", settingsBody), http.StatusOK)

	// ---------- backup export / import ----------
	resp = p.request(http.MethodPost, "/panel/api/backup/export", map[string]any{"password": "short"})
	expectStatus(t, "backup export short password", resp, http.StatusBadRequest)
	resp = p.request(http.MethodPost, "/panel/api/backup/export", map[string]any{"password": "backup-pass-123"})
	expectStatus(t, "backup export", resp, http.StatusOK)
	if ct := resp.header.Get("Content-Type"); ct != "application/octet-stream" {
		t.Fatalf("unexpected backup content type: %q", ct)
	}
	if cd := resp.header.Get("Content-Disposition"); !strings.Contains(cd, "attachment") || !strings.Contains(cd, ".svpnbk") {
		t.Fatalf("unexpected Content-Disposition: %q", cd)
	}
	if !bytes.HasPrefix(resp.body, []byte("SVPNBK1\n")) {
		t.Fatalf("backup does not start with magic: %q", resp.body[:min(16, len(resp.body))])
	}
	backupData := base64.StdEncoding.EncodeToString(resp.body)

	// Diverge state, then restore: the extra node must disappear and a pre-restore copy must be written.
	resp = p.request(http.MethodPost, "/panel/api/nodes", map[string]any{"name": "Temporary", "public_ip": "198.51.100.21", "agent_url": "https://127.0.0.1:2"})
	expectStatus(t, "create temp node", resp, http.StatusCreated)
	if len(p.store.Nodes()) != 2 {
		t.Fatalf("expected 2 nodes before restore, got %d", len(p.store.Nodes()))
	}
	sessionBefore := p.sessionToken()

	expectStatus(t, "import wrong password", p.request(http.MethodPost, "/panel/api/backup/import", map[string]any{
		"password": "wrong-password-1", "data": backupData,
	}), http.StatusBadRequest)
	expectStatus(t, "import bad base64", p.request(http.MethodPost, "/panel/api/backup/import", map[string]any{
		"password": "backup-pass-123", "data": "!!!not-base64!!!",
	}), http.StatusBadRequest)
	expectStatus(t, "import garbage bytes", p.request(http.MethodPost, "/panel/api/backup/import", map[string]any{
		"password": "backup-pass-123", "data": base64.StdEncoding.EncodeToString([]byte("this is not an encrypted backup file at all")),
	}), http.StatusBadRequest)

	resp = p.request(http.MethodPost, "/panel/api/backup/import", map[string]any{"password": "backup-pass-123", "data": backupData})
	expectStatus(t, "import backup", resp, http.StatusOK)
	imp := resp.obj(t)
	if imp["ok"] != true || imp["nodes"].(float64) != 1 || imp["tunnels"].(float64) != 7 {
		t.Fatalf("unexpected import result: %+v", imp)
	}
	preRestore, _ := imp["pre_restore_backup"].(string)
	if !strings.HasPrefix(preRestore, "backups/pre-restore-") || !strings.HasSuffix(preRestore, ".svpnbk") {
		t.Fatalf("unexpected pre-restore path: %q", preRestore)
	}
	prePath := filepath.Join(p.dir, filepath.FromSlash(preRestore))
	if _, err := os.Stat(prePath); err != nil {
		t.Fatalf("pre-restore backup missing: %v", err)
	}
	if env, err := backup.ReadFile(prePath, "backup-pass-123"); err != nil || len(env.State.Nodes) != 2 {
		t.Fatalf("pre-restore backup must contain the diverged state (2 nodes): %+v %v", env.State.Nodes, err)
	}
	if len(p.store.Nodes()) != 1 || len(p.store.Tunnels()) != 7 {
		t.Fatalf("state not restored: nodes=%d tunnels=%d", len(p.store.Nodes()), len(p.store.Tunnels()))
	}
	// Session survives the restore because the server keeps its signing secret.
	if p.sessionToken() != sessionBefore {
		t.Fatal("session cookie changed during restore")
	}
	expectStatus(t, "me after restore", p.request(http.MethodGet, "/panel/api/me", nil), http.StatusOK)
	if got := p.store.Tunnels(); len(got) != 7 {
		t.Fatalf("tunnel count after restore: %d", len(got))
	}

	// A node-role backup must be refused on the hub.
	nodeState := p.store.Snapshot()
	nodeState.Settings.Role = model.RoleNode
	nodeBackup, err := backup.Encrypt(nodeState, "backup-pass-123")
	if err != nil {
		t.Fatalf("encrypt node backup: %v", err)
	}
	resp = p.request(http.MethodPost, "/panel/api/backup/import", map[string]any{
		"password": "backup-pass-123", "data": base64.StdEncoding.EncodeToString(nodeBackup),
	})
	expectStatus(t, "import node backup", resp, http.StatusBadRequest)
	expectErrMsg(t, "import node backup", resp, "")

	// Importing panel A's backup into an independent panel B must keep B's session
	// valid (B's session secret is preserved) and bring over A's nodes/tunnels.
	other := newTestPanel(t, true)
	expectStatus(t, "login B", other.login(testAdminUser, testAdminPass, ""), http.StatusOK)
	otherSecret := other.store.Settings().SessionSecret
	resp = other.request(http.MethodPost, "/panel/api/backup/import", map[string]any{"password": "backup-pass-123", "data": backupData})
	expectStatus(t, "import into panel B", resp, http.StatusOK)
	if other.store.Settings().SessionSecret != otherSecret {
		t.Fatal("panel B session secret was replaced by the backup")
	}
	expectStatus(t, "me on B after import", other.request(http.MethodGet, "/panel/api/me", nil), http.StatusOK)
	if len(other.store.Nodes()) != 1 || len(other.store.Tunnels()) != 7 {
		t.Fatalf("panel B did not receive backup state: nodes=%d tunnels=%d", len(other.store.Nodes()), len(other.store.Tunnels()))
	}

	// ---------- audit logs & log files ----------
	resp = p.request(http.MethodGet, "/panel/api/logs?limit=500", nil)
	expectStatus(t, "audit logs", resp, http.StatusOK)
	logs := resp.obj(t)["logs"].([]any)
	if len(logs) == 0 {
		t.Fatal("audit log is empty")
	}
	actions := map[string]bool{}
	for _, raw := range logs {
		entry := raw.(map[string]any)
		actions[entry["action"].(string)] = true
		if entry["user"] == "" || entry["time"] == nil {
			t.Errorf("incomplete audit entry: %+v", entry)
		}
	}
	for _, want := range []string{"login.success", "node.create", "tunnel.create", "settings.update", "backup.export", "backup.import"} {
		if !actions[want] {
			t.Errorf("audit log missing action %q (have %v)", want, actions)
		}
	}

	logDir := filepath.Join(p.dir, "logs")
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logDir, "frps-"+frpID+".log"), []byte("line one\nline two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	resp = p.request(http.MethodGet, "/panel/api/logs/files", nil)
	expectStatus(t, "log files", resp, http.StatusOK)
	filesRaw, _ := resp.obj(t)["files"].([]any)
	found := false
	for _, raw := range filesRaw {
		if raw.(map[string]any)["name"] == "frps-"+frpID+".log" {
			found = true
		}
	}
	if !found {
		t.Fatalf("log file not listed: %s", resp.body)
	}
	resp = p.request(http.MethodGet, "/panel/api/logs/file?name=frps-"+frpID+".log", nil)
	expectStatus(t, "read log file", resp, http.StatusOK)
	lf := resp.obj(t)
	if !strings.Contains(lf["content"].(string), "line two") || lf["truncated"] != false {
		t.Fatalf("unexpected log file payload: %+v", lf)
	}
	for _, bad := range []string{"../state.json", "..%2Fstate.json", "sub/dir.log", "", "-bad"} {
		resp = p.request(http.MethodGet, "/panel/api/logs/file?name="+bad, nil)
		if resp.status != http.StatusBadRequest && resp.status != http.StatusNotFound {
			t.Errorf("log file traversal %q: status %d", bad, resp.status)
		}
	}
	expectStatus(t, "missing log file", p.request(http.MethodGet, "/panel/api/logs/file?name=does-not-exist.log", nil), http.StatusNotFound)

	// ---------- TOTP ----------
	resp = p.request(http.MethodGet, "/panel/api/account/totp", nil)
	expectStatus(t, "totp setup", resp, http.StatusOK)
	totpInfo := resp.obj(t)
	if totpInfo["enabled"] != false || totpInfo["account"] != testAdminUser || totpInfo["issuer"] != version.ProductName {
		t.Fatalf("unexpected totp setup: %+v", totpInfo)
	}
	totpSecret := totpInfo["secret"].(string)
	if !strings.HasPrefix(totpInfo["uri"].(string), "otpauth://totp/") || !strings.Contains(totpInfo["uri"].(string), "secret="+totpSecret) {
		t.Fatalf("unexpected totp uri: %+v", totpInfo)
	}
	totpCode := func() string {
		code, err := auth.TOTPCode(totpSecret, time.Now())
		if err != nil {
			t.Fatalf("TOTPCode: %v", err)
		}
		return code
	}
	expectStatus(t, "totp enable wrong code", p.request(http.MethodPost, "/panel/api/account/totp/enable", map[string]any{"secret": totpSecret, "code": "123"}), http.StatusBadRequest)
	expectStatus(t, "totp enable bad secret", p.request(http.MethodPost, "/panel/api/account/totp/enable", map[string]any{"secret": "!!!", "code": "123456"}), http.StatusBadRequest)
	resp = p.request(http.MethodPost, "/panel/api/account/totp/enable", map[string]any{"secret": totpSecret, "code": totpCode()})
	expectStatus(t, "totp enable", resp, http.StatusOK)
	if resp.obj(t)["enabled"] != true {
		t.Fatalf("totp not enabled: %s", resp.body)
	}
	resp = p.request(http.MethodGet, "/panel/api/account/totp", nil)
	if resp.obj(t)["enabled"] != true {
		t.Fatal("totp status not enabled")
	}

	// A fresh browser needs the TOTP code to log in.
	jar, _ := cookiejar.New(nil)
	fresh := &http.Client{Jar: jar, Timeout: 15 * time.Second}
	loginAs := func(pass, totp string) (int, map[string]any) {
		body, _ := json.Marshal(map[string]any{"username": testAdminUser, "password": pass, "totp": totp})
		r, err := fresh.Post(p.ts.URL+"/panel/api/login", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		raw, _ := io.ReadAll(r.Body)
		out := map[string]any{}
		_ = json.Unmarshal(raw, &out)
		return r.StatusCode, out
	}
	if code, _ := loginAs(testAdminPass, ""); code != http.StatusUnauthorized {
		t.Fatalf("login without TOTP must fail, got %d", code)
	}
	if code, _ := loginAs(testAdminPass, "000000"); code != http.StatusUnauthorized && totpCode() != "000000" {
		t.Fatalf("login with wrong TOTP must fail, got %d", code)
	}
	if code, out := loginAs(testAdminPass, totpCode()); code != http.StatusOK || out["csrf"] == nil {
		t.Fatalf("login with valid TOTP failed: %d %+v", code, out)
	}

	// Disable TOTP (password + code required).
	expectStatus(t, "totp disable wrong password", p.request(http.MethodPost, "/panel/api/account/totp/disable", map[string]any{"password": "wrong-password", "code": totpCode()}), http.StatusBadRequest)
	expectStatus(t, "totp disable wrong code", p.request(http.MethodPost, "/panel/api/account/totp/disable", map[string]any{"password": testAdminPass, "code": "12"}), http.StatusBadRequest)
	resp = p.request(http.MethodPost, "/panel/api/account/totp/disable", map[string]any{"password": testAdminPass, "code": totpCode()})
	expectStatus(t, "totp disable", resp, http.StatusOK)
	if resp.obj(t)["enabled"] != false || p.store.Settings().TOTPEnabled {
		t.Fatal("totp still enabled")
	}

	// ---------- change password ----------
	oldToken := p.sessionToken()
	oldCSRF := p.csrf
	expectStatus(t, "password wrong current", p.request(http.MethodPost, "/panel/api/account/password", map[string]any{"current": "nope-nope-nope", "new": "AnotherStrongPass#1"}), http.StatusBadRequest)
	expectStatus(t, "password too short", p.request(http.MethodPost, "/panel/api/account/password", map[string]any{"current": testAdminPass, "new": "short"}), http.StatusBadRequest)
	expectStatus(t, "password same as current", p.request(http.MethodPost, "/panel/api/account/password", map[string]any{"current": testAdminPass, "new": testAdminPass}), http.StatusBadRequest)
	const newPass = "AnotherStrongPass#1"
	resp = p.request(http.MethodPost, "/panel/api/account/password", map[string]any{"current": testAdminPass, "new": newPass})
	expectStatus(t, "change password", resp, http.StatusOK)
	cp := resp.obj(t)
	newCSRF, _ := cp["csrf"].(string)
	if cp["ok"] != true || newCSRF == "" || newCSRF == oldCSRF {
		t.Fatalf("unexpected change password response: %+v", cp)
	}
	p.csrf = newCSRF
	expectStatus(t, "me after password change", p.request(http.MethodGet, "/panel/api/me", nil), http.StatusOK)
	// The old cookie was revoked and must no longer work.
	resp = p.request(http.MethodGet, "/panel/api/me", nil, func(r *http.Request) {
		r.Header.Set("Cookie", sessionCookie+"="+oldToken)
	})
	expectStatus(t, "old cookie after password change", resp, http.StatusUnauthorized)

	// ---------- logout / login with new password ----------
	resp = p.request(http.MethodPost, "/panel/api/logout", nil)
	expectStatus(t, "logout", resp, http.StatusOK)
	expectStatus(t, "me after logout", p.request(http.MethodGet, "/panel/api/me", nil), http.StatusUnauthorized)
	expectStatus(t, "login old password", p.login(testAdminUser, testAdminPass, ""), http.StatusUnauthorized)
	expectStatus(t, "login new password", p.login(testAdminUser, newPass, ""), http.StatusOK)

	// ---------- restart / stop / delete ----------
	resp = p.request(http.MethodPost, "/panel/api/tunnels/"+glID+"/restart", nil)
	expectStatus(t, "restart gre-link", resp, http.StatusOK)
	rr := resp.obj(t)
	if rr["apply"].(map[string]any)["hub"].(map[string]any)["active"] != true {
		t.Fatalf("restart should bring the hub side up in dry-run: %+v", rr)
	}
	// Deleting an existing tunnel stops it and removes it.
	for _, id := range []string{frpID, bhUDPID, bhTCPID, customID, xrID, xdID, glID} {
		resp = p.request(http.MethodDelete, "/panel/api/tunnels/"+id, nil)
		expectStatus(t, "delete tunnel "+id, resp, http.StatusOK)
		if resp.obj(t)["ok"] != true {
			t.Fatalf("delete tunnel %s not ok: %s", id, resp.body)
		}
	}
	expectStatus(t, "delete missing tunnel", p.request(http.MethodDelete, "/panel/api/tunnels/"+frpID, nil), http.StatusNotFound)
	if got := len(p.store.Tunnels()); got != 0 {
		t.Fatalf("tunnels left after deletes: %d", got)
	}
	resp = p.request(http.MethodDelete, "/panel/api/nodes/"+nodeID, nil)
	expectStatus(t, "delete node", resp, http.StatusOK)
	expectStatus(t, "delete missing node", p.request(http.MethodDelete, "/panel/api/nodes/"+nodeID, nil), http.StatusNotFound)
	resp = p.request(http.MethodGet, "/panel/api/overview", nil)
	counts = resp.obj(t)["counts"].(map[string]any)
	if counts["nodes"].(float64) != 0 || counts["tunnels"].(float64) != 0 {
		t.Fatalf("expected empty state at the end: %+v", counts)
	}
}

// TestPanelGREKeyPerServer verifies that tunnels sharing a foreign server get
// distinct GRE keys. The Linux GRE driver keys tunnels by (local IP, remote IP,
// GRE key) and refuses a second interface with the same tuple ("File exists"),
// so a blank key on another tunnel to the same node must not stay 0.
func TestPanelGREKeyPerServer(t *testing.T) {
	p := newTestPanel(t, true)
	expectStatus(t, "login", p.login(testAdminUser, testAdminPass, ""), http.StatusOK)

	newNode := func(name, ip string) string {
		t.Helper()
		resp := p.request(http.MethodPost, "/panel/api/nodes", map[string]any{
			"name": name, "public_ip": ip, "agent_url": "https://127.0.0.1:1",
		})
		expectStatus(t, "create node "+name, resp, http.StatusCreated)
		return resp.obj(t)["node"].(map[string]any)["id"].(string)
	}
	node1 := newNode("Germany", "198.51.100.20")
	node2 := newNode("France", "198.51.100.21")

	create := func(body map[string]any) apiResp {
		t.Helper()
		req := map[string]any{
			"engine": "gre-frp", "protocol": "tcp", "target_port": 22,
			"auto_start": false, "enabled": true,
		}
		for k, v := range body {
			req[k] = v
		}
		return p.request(http.MethodPost, "/panel/api/tunnels", req)
	}
	greKey := func(m map[string]any) int {
		if v, ok := m["gre_key"].(float64); ok {
			return int(v)
		}
		return 0
	}
	tunKey := func(resp apiResp) int {
		t.Helper()
		return greKey(resp.obj(t)["tunnel"].(map[string]any))
	}

	// Every tunnel always gets a positive unique GRE key; an unkeyed (0)
	// tunnel conflicts with keyed tunnels sharing the same endpoints on Linux.
	resp := create(map[string]any{"name": "T1", "node_id": node1, "public_port": 3001})
	expectStatus(t, "create T1", resp, http.StatusCreated)
	t1 := resp.obj(t)["tunnel"].(map[string]any)
	t1ID := t1["id"].(string)
	if greKey(t1) != 1 {
		t.Fatalf("first tunnel gre_key = %d, want 1", greKey(t1))
	}

	// Second and third tunnels to the same node automatically get free keys.
	resp = create(map[string]any{"name": "T2", "node_id": node1, "public_port": 3002})
	expectStatus(t, "create T2", resp, http.StatusCreated)
	t2 := resp.obj(t)["tunnel"].(map[string]any)
	t2ID := t2["id"].(string)
	if greKey(t2) != 2 {
		t.Fatalf("second tunnel gre_key = %d, want 2", greKey(t2))
	}
	resp = create(map[string]any{"name": "T3", "node_id": node1, "public_port": 3003})
	expectStatus(t, "create T3", resp, http.StatusCreated)
	if k := tunKey(resp); k != 3 {
		t.Fatalf("third tunnel gre_key = %d, want 3", k)
	}

	// Explicit duplicate key on the same foreign server is rejected clearly.
	resp = create(map[string]any{"name": "T4", "node_id": node1, "public_port": 3004, "gre_key": 2})
	expectStatus(t, "duplicate gre key", resp, http.StatusBadRequest)
	expectErrMsg(t, "duplicate gre key", resp, "کلید GRE 2")

	// Explicit unique key is kept.
	resp = create(map[string]any{"name": "T5", "node_id": node1, "public_port": 3005, "gre_key": 42})
	expectStatus(t, "explicit gre key", resp, http.StatusCreated)
	if k := tunKey(resp); k != 42 {
		t.Fatalf("explicit gre_key = %d, want 42", k)
	}

	// A different node has different public endpoints, so the same explicit key
	// is allowed and a blank key gets its own positive key.
	resp = create(map[string]any{"name": "T6", "node_id": node2, "public_port": 3006, "gre_key": 42})
	expectStatus(t, "other node explicit key", resp, http.StatusCreated)
	resp = create(map[string]any{"name": "T7", "node_id": node2, "public_port": 3007})
	expectStatus(t, "other node blank key", resp, http.StatusCreated)
	if k := tunKey(resp); k != 1 {
		t.Fatalf("other node blank gre_key = %d, want 1", k)
	}

	// Editing the first tunnel with a blank key re-allocates the smallest free
	// positive key on the same server (key 1 is free because T1 itself is excluded).
	update := func(id string, body map[string]any) apiResp {
		t.Helper()
		req := map[string]any{
			"engine": "gre-frp", "protocol": "tcp", "target_port": 22,
			"auto_start": false, "enabled": true,
		}
		for k, v := range body {
			req[k] = v
		}
		return p.request(http.MethodPut, "/panel/api/tunnels/"+id, req)
	}
	resp = update(t1ID, map[string]any{"name": "T1 renamed", "node_id": node1, "public_port": 3001})
	expectStatus(t, "update T1", resp, http.StatusOK)
	if k := tunKey(resp); k != 1 {
		t.Fatalf("updated T1 gre_key = %d, want 1", k)
	}

	// Legacy state: a tunnel saved with key 0 on a server that already has
	// keyed tunnels. Saving with a blank key must pick a free positive key now.
	if _, ok := p.store.UpdateTunnel(t2ID, func(tun *model.Tunnel) { tun.GreKey = 0 }); !ok {
		t.Fatal("seed legacy gre_key: tunnel not found")
	}
	resp = update(t2ID, map[string]any{"name": "T2 healed", "node_id": node1, "public_port": 3002})
	expectStatus(t, "update T2 legacy", resp, http.StatusOK)
	if k := tunKey(resp); k != 2 {
		t.Fatalf("healed T2 gre_key = %d, want 2", k)
	}

	// Reserved kernel names are refused as manual interface names.
	resp = create(map[string]any{"name": "T8", "node_id": node1, "public_port": 3008, "hub_iface": "gre0"})
	expectStatus(t, "reserved iface", resp, http.StatusBadRequest)
	expectErrMsg(t, "reserved iface", resp, "رزرو")
}

// TestPanelAdoptsNodeDirectDownloadPort verifies that when the node agent
// moves a Direct Download listener off an occupied foreign port, the hub
// persists the effective target_port and regenerates links with it.
func TestPanelAdoptsNodeDirectDownloadPort(t *testing.T) {
	p := newTestPanel(t, true)
	expectStatus(t, "login", p.login(testAdminUser, testAdminPass, ""), http.StatusOK)

	fakeAgent := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": map[string]any{
				"id": "tun_direct", "engine": "xray", "active": true, "status": "running",
				"message": "Xray running", "target_port": 10443,
			},
		})
	}))
	defer fakeAgent.Close()

	resp := p.request(http.MethodPost, "/panel/api/nodes", map[string]any{
		"name": "Direct Node", "public_ip": "127.0.0.1", "agent_url": fakeAgent.URL,
	})
	expectStatus(t, "create direct node", resp, http.StatusCreated)
	nodeID := resp.obj(t)["node"].(map[string]any)["id"].(string)

	resp = p.request(http.MethodPost, "/panel/api/tunnels", map[string]any{
		"name": "Direct Conflict", "node_id": nodeID, "engine": "xray", "protocol": "tcp",
		"public_port": 16953, "target_port": 16953, "auto_start": false, "enabled": true,
		"engine_config": map[string]any{"direct_download": true},
	})
	expectStatus(t, "create direct tunnel", resp, http.StatusCreated)
	tunnelID := resp.obj(t)["tunnel"].(map[string]any)["id"].(string)

	resp = p.request(http.MethodPost, "/panel/api/tunnels/"+tunnelID+"/apply", nil)
	expectStatus(t, "apply direct tunnel", resp, http.StatusOK)
	out := resp.obj(t)
	apply := out["apply"].(map[string]any)
	if apply["ok"] != true {
		t.Fatalf("apply did not succeed: %+v", apply)
	}
	view := out["tunnel"].(map[string]any)
	if int(view["target_port"].(float64)) != 10443 {
		t.Fatalf("tunnel target_port = %v, want 10443", view["target_port"])
	}
	stored, ok := p.store.Tunnel(tunnelID)
	if !ok || stored.TargetPort != 10443 {
		t.Fatalf("stored target_port = %d (ok=%v), want 10443", stored.TargetPort, ok)
	}
	warnings, _ := apply["warnings"].([]any)
	foundPortWarning := false
	for _, w := range warnings {
		if s, ok := w.(string); ok && strings.Contains(s, "10443") && strings.Contains(s, "16953") {
			foundPortWarning = true
		}
	}
	if !foundPortWarning {
		t.Fatalf("missing port-change warning: %+v", warnings)
	}
	link, _ := view["direct_link"].(string)
	u, err := url.Parse(link)
	if err != nil {
		t.Fatalf("parse direct link: %v", err)
	}
	var extra map[string]any
	if err := json.Unmarshal([]byte(u.Query().Get("extra")), &extra); err != nil {
		t.Fatalf("parse extra: %v", err)
	}
	ds := extra["downloadSettings"].(map[string]any)
	if ds["address"] != "127.0.0.1" || int(ds["port"].(float64)) != 10443 {
		t.Fatalf("direct link downloadSettings not updated: %+v", ds)
	}
	if u.Host != "203.0.113.10:16953" {
		t.Fatalf("public upload endpoint changed unexpectedly: %s", u.Host)
	}
}
