package panel

import (
	"bytes"
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"speedvpntunell/internal/auth"
	"speedvpntunell/internal/model"
	"speedvpntunell/internal/nodeclient"
	"speedvpntunell/internal/notify"
	"speedvpntunell/internal/randutil"
	"speedvpntunell/internal/store"
	"speedvpntunell/internal/system"
	"speedvpntunell/internal/tunnel"
	"speedvpntunell/internal/version"
)

//go:embed static templates
var assets embed.FS

const (
	sessionCookie = "svp_session"
	setupCodeFile = "setup-code.txt"
)

// Options tunes the panel server.
type Options struct {
	DataDir string
	DryRun  bool // force dry-run mode (preview without root/network changes)
}

type ctxKey int

const sessionKey ctxKey = 1

// Server is the hub control panel: REST API plus embedded Persian web UI.
type Server struct {
	store     *store.Store
	authMgr   *auth.Manager
	mgr       *tunnel.Manager
	collector *system.Collector
	nc        *nodeclient.Client
	notifier  *notify.Dispatcher
	opts      Options
	base      string
	dryRun    bool
	started   time.Time

	setupCode  string
	setupCodeM sync.Mutex

	opMu     sync.Mutex
	updateMu sync.Mutex

	// auto-repair job state (see repair.go)
	repairMu  sync.Mutex
	repairJob *repairJob

	// background health state
	healthMu       sync.Mutex
	lastNotify     map[string]time.Time
	restartAfter   map[string]time.Time
	statusSeen     map[string]string
	nodeSeen       map[string]bool
	nodeFailures   map[string]int
	tunnelFailures map[string]int

	// customer usage accounting (per-tunnel last seen RX+TX counter) and
	// serialization of customer entitlement enforcement.
	usageMu   sync.Mutex
	usageSeen map[string]uint64
	custMu    sync.Mutex

	tpl      *template.Template
	staticFS fs.FS
	handler  http.Handler
}

// NewServer prepares a hub panel server bound to the given store.
func NewServer(st *store.Store, opts Options) (*Server, error) {
	if err := EnsureServerSettings(st); err != nil {
		return nil, err
	}
	settings := st.Settings()
	base := "/" + strings.Trim(settings.PanelPath, "/")
	dry := opts.DryRun || settings.DryRun
	env := tunnel.Env{
		DataDir:  st.Dir(),
		Role:     model.RoleHub,
		Settings: settings,
		Runner:   &system.ExecRunner{Dry: dry},
		DryRun:   dry,
		Now:      time.Now,
	}
	staticFS, err := fs.Sub(assets, "static")
	if err != nil {
		return nil, err
	}
	tpl, err := template.New("").ParseFS(assets, "templates/*.html")
	if err != nil {
		return nil, err
	}
	s := &Server{
		store:          st,
		authMgr:        auth.NewManager(settings.SessionSecret, 24*time.Hour),
		mgr:            tunnel.NewManager(env),
		collector:      system.NewCollector(),
		nc:             nodeclient.New(),
		notifier:       notify.New(),
		opts:           opts,
		base:           base,
		dryRun:         dry,
		started:        time.Now(),
		lastNotify:     map[string]time.Time{},
		restartAfter:   map[string]time.Time{},
		statusSeen:     map[string]string{},
		nodeSeen:       map[string]bool{},
		nodeFailures:   map[string]int{},
		tunnelFailures: map[string]int{},
		usageSeen:      map[string]uint64{},
		tpl:            tpl,
		staticFS:       staticFS,
	}
	if !s.initialized() {
		s.prepareSetupCode()
	}
	s.buildHandler()
	return s, nil
}

// EnsureServerSettings fills hub defaults and secrets into an empty store.
func EnsureServerSettings(st *store.Store) error {
	cur := st.Settings()
	s := cur
	changed := false
	if s.Role == "" {
		s.Role = model.RoleHub
		changed = true
	}
	if s.Role != model.RoleHub {
		return fmt.Errorf("this data directory is initialized as %q, not as a hub panel", s.Role)
	}
	if s.PanelPort == 0 {
		s.PanelPort = 8080
		changed = true
	}
	if s.PanelPath == "" {
		s.PanelPath = "panel"
		changed = true
	}
	if s.ListenAddr == "" {
		s.ListenAddr = "0.0.0.0"
		changed = true
	}
	if s.AgentPort == 0 {
		s.AgentPort = 8443
		changed = true
	}
	if s.AgentListen == "" {
		s.AgentListen = "0.0.0.0:8443"
		changed = true
	}
	if s.AdminUser == "" {
		s.AdminUser = "admin"
		changed = true
	}
	if s.SessionSecret == "" {
		s.SessionSecret = randutil.Token(32)
		changed = true
	}
	if s.AgentToken == "" {
		s.AgentToken = randutil.Token(24)
		changed = true
	}
	if s.Version == 0 {
		s.Version = model.StateVersion
		changed = true
	}
	if !changed {
		return nil
	}
	return st.UpdateSettings(func(sp *model.Settings) error {
		// Preserve any concurrent initialization fields.
		if sp.AdminHash != "" && s.AdminHash == "" {
			s.AdminHash = sp.AdminHash
			s.InitializedAt = sp.InitializedAt
		}
		*sp = s
		return nil
	})
}

func (s *Server) basePath() string { return s.base }

// Base returns the URL path prefix of the panel (for example "/panel").
func (s *Server) Base() string { return s.base }

// IsDry reports whether the panel is running in dry-run preview mode.
func (s *Server) IsDry() bool { return s.dryRun }

// SetupCode returns the one-time code required by the browser setup wizard.
func (s *Server) SetupCode() string {
	s.setupCodeM.Lock()
	defer s.setupCodeM.Unlock()
	return s.setupCode
}

func (s *Server) initialized() bool {
	st := s.store.Settings()
	return st.AdminHash != "" && st.AdminUser != ""
}

func (s *Server) prepareSetupCode() {
	code := randutil.Hex(5)
	s.setupCodeM.Lock()
	s.setupCode = code
	s.setupCodeM.Unlock()
	_ = os.WriteFile(filepath.Join(s.store.Dir(), setupCodeFile), []byte(code+"\n"), 0o600)
}

func (s *Server) clearSetupCode() {
	s.setupCodeM.Lock()
	s.setupCode = ""
	s.setupCodeM.Unlock()
	_ = os.Remove(filepath.Join(s.store.Dir(), setupCodeFile))
}

// Handler returns the complete HTTP handler (pages, static assets and API).
func (s *Server) Handler() http.Handler { return s.handler }

// RefreshSettings pushes the latest binary paths into the tunnel manager.
func (s *Server) RefreshSettings() {
	st := s.store.Settings()
	st.DryRun = s.dryRun
	s.mgr.SetSettings(st)
}

// Shutdown stops every process and relay owned by the panel.
func (s *Server) Shutdown() {
	s.mgr.Shutdown()
}

func (s *Server) buildHandler() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, s.base+"/", http.StatusFound)
	})
	// Page routes are registered without a method because Go's ServeMux rejects a
	// method-less subtree ("/panel/api/") that overlaps a method-specific page
	// subtree ("GET /panel/"). getOnly enforces GET/HEAD inside the handlers.
	mux.HandleFunc(s.base, getOnly(s.pageApp))
	mux.HandleFunc(s.base+"/", getOnly(s.pageApp))
	mux.HandleFunc(s.base+"/login", getOnly(s.pageLogin))
	mux.HandleFunc(s.base+"/setup", getOnly(s.pageSetup))
	staticServer := http.StripPrefix(s.base+"/static/", noCacheStatic(http.FileServer(http.FS(s.staticFS))))
	mux.Handle("GET "+s.base+"/static/", staticServer)
	mux.Handle(s.base+"/api/", http.StripPrefix(s.base, s.apiHandler()))
	s.handler = securityHeaders(mux)
}

// noCacheStatic prevents browsers from keeping stale embedded JS/CSS after a
// panel update. Templates also append ?v=<version> to asset URLs, but direct
// requests and previously cached unversioned assets must still revalidate.
func noCacheStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
		w.Header().Set("Pragma", "no-cache")
		w.Header().Set("Expires", "0")
		next.ServeHTTP(w, r)
	})
}

func getOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		next(w, r)
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) apiHandler() http.Handler {
	mux := http.NewServeMux()

	// Public endpoints.
	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("GET /api/setup/status", s.handleSetupStatus)
	mux.HandleFunc("POST /api/setup", s.handleSetup)

	// Authenticated endpoints.
	mux.HandleFunc("POST /api/logout", s.requireAuth(s.handleLogout))
	mux.HandleFunc("GET /api/me", s.requireAuth(s.handleMe))
	mux.HandleFunc("POST /api/account/password", s.requireAuth(s.handleChangePassword))
	mux.HandleFunc("GET /api/account/totp", s.requireAuth(s.handleTOTPSetup))
	mux.HandleFunc("POST /api/account/totp/enable", s.requireAuth(s.handleTOTPEnable))
	mux.HandleFunc("POST /api/account/totp/disable", s.requireAuth(s.handleTOTPDisable))

	mux.HandleFunc("GET /api/overview", s.requireAuth(s.handleOverview))
	mux.HandleFunc("GET /api/metrics", s.requireAuth(s.handleMetrics))
	mux.HandleFunc("GET /api/engines", s.requireAuth(s.handleEngines))
	mux.HandleFunc("GET /api/diagnostics", s.requireAuth(s.handleDiagnostics))

	mux.HandleFunc("GET /api/nodes", s.requireAuth(s.handleNodesList))
	mux.HandleFunc("POST /api/nodes", s.requireAuth(s.handleNodeCreate))
	mux.HandleFunc("PUT /api/nodes/{id}", s.requireAuth(s.handleNodeUpdate))
	mux.HandleFunc("DELETE /api/nodes/{id}", s.requireAuth(s.handleNodeDelete))
	mux.HandleFunc("POST /api/nodes/{id}/check", s.requireAuth(s.handleNodeCheck))
	mux.HandleFunc("GET /api/nodes/{id}/bundle", s.requireAuth(s.handleNodeBundle))

	mux.HandleFunc("GET /api/tunnels", s.requireAuth(s.handleTunnelsList))
	mux.HandleFunc("POST /api/tunnels", s.requireAuth(s.handleTunnelCreate))
	mux.HandleFunc("GET /api/tunnels/repair", s.requireAuth(s.handleTunnelRepairStatus))
	mux.HandleFunc("POST /api/tunnels/repair", s.requireAuth(s.handleTunnelRepairStart))
	mux.HandleFunc("GET /api/tunnels/{id}", s.requireAuth(s.handleTunnelGet))
	mux.HandleFunc("PUT /api/tunnels/{id}", s.requireAuth(s.handleTunnelUpdate))
	mux.HandleFunc("DELETE /api/tunnels/{id}", s.requireAuth(s.handleTunnelDelete))
	mux.HandleFunc("POST /api/tunnels/{id}/apply", s.requireAuth(s.handleTunnelApply))
	mux.HandleFunc("POST /api/tunnels/{id}/stop", s.requireAuth(s.handleTunnelStop))
	mux.HandleFunc("POST /api/tunnels/{id}/restart", s.requireAuth(s.handleTunnelRestart))
	mux.HandleFunc("POST /api/tunnels/{id}/status", s.requireAuth(s.handleTunnelStatus))

	mux.HandleFunc("POST /api/path-test", s.requireAuth(s.handlePathTest))

	mux.HandleFunc("POST /api/backup/export", s.requireAuth(s.handleBackupExport))
	mux.HandleFunc("POST /api/backup/import", s.requireAuth(s.handleBackupImport))

	mux.HandleFunc("GET /api/settings", s.requireAuth(s.handleSettingsGet))
	mux.HandleFunc("PUT /api/settings", s.requireAuth(s.handleSettingsUpdate))
	mux.HandleFunc("POST /api/notify/test", s.requireAuth(s.handleNotifyTest))

	// x-ui / 3x-ui integration (settings, manual inbound/client management, auto fallback).
	mux.HandleFunc("GET /api/xui/settings", s.requireAuth(s.handleXUISettingsGet))
	mux.HandleFunc("PUT /api/xui/settings", s.requireAuth(s.handleXUISettingsUpdate))
	mux.HandleFunc("POST /api/xui/test", s.requireAuth(s.handleXUITest))
	mux.HandleFunc("GET /api/xui/inbounds", s.requireAuth(s.handleXUIInboundsList))
	mux.HandleFunc("GET /api/xui/build-defaults", s.requireAuth(s.handleXUIBuildDefaults))
	mux.HandleFunc("POST /api/xui/inbounds", s.requireAuth(s.handleXUIInboundCreate))
	mux.HandleFunc("DELETE /api/xui/inbounds/{id}", s.requireAuth(s.handleXUIInboundDelete))
	mux.HandleFunc("POST /api/xui/inbounds/{id}/clients", s.requireAuth(s.handleXUIClientAdd))
	mux.HandleFunc("DELETE /api/xui/inbounds/{id}/clients/{clientId}", s.requireAuth(s.handleXUIClientDelete))
	mux.HandleFunc("POST /api/xui/ensure", s.requireAuth(s.handleXUIEnsure))
	mux.HandleFunc("GET /api/xui/xray/versions", s.requireAuth(s.handleXUIXrayStatus))
	mux.HandleFunc("POST /api/xui/xray/install", s.requireAuth(s.handleXUIXrayInstall))
	mux.HandleFunc("GET /api/plans", s.requireAuth(s.handlePlansList))
	mux.HandleFunc("POST /api/plans", s.requireAuth(s.handlePlanCreate))
	mux.HandleFunc("PUT /api/plans/{id}", s.requireAuth(s.handlePlanUpdate))
	mux.HandleFunc("DELETE /api/plans/{id}", s.requireAuth(s.handlePlanDelete))
	mux.HandleFunc("GET /api/customers", s.requireAuth(s.handleCustomersList))
	mux.HandleFunc("POST /api/customers", s.requireAuth(s.handleCustomerCreate))
	mux.HandleFunc("GET /api/customers/{id}", s.requireAuth(s.handleCustomerGet))
	mux.HandleFunc("PUT /api/customers/{id}", s.requireAuth(s.handleCustomerUpdate))
	mux.HandleFunc("DELETE /api/customers/{id}", s.requireAuth(s.handleCustomerDelete))
	mux.HandleFunc("POST /api/customers/{id}/renew", s.requireAuth(s.handleCustomerRenew))
	mux.HandleFunc("POST /api/customers/{id}/block", s.requireAuth(s.handleCustomerBlock))
	mux.HandleFunc("POST /api/customers/{id}/unblock", s.requireAuth(s.handleCustomerUnblock))
	mux.HandleFunc("POST /api/customers/{id}/reset-usage", s.requireAuth(s.handleCustomerResetUsage))
	mux.HandleFunc("POST /api/customers/{id}/tunnels", s.requireAuth(s.handleCustomerLinkTunnel))
	mux.HandleFunc("DELETE /api/customers/{id}/tunnels/{tunnelID}", s.requireAuth(s.handleCustomerUnlinkTunnel))

	mux.HandleFunc("GET /api/update/check", s.requireAuth(s.handleUpdateCheck))
	mux.HandleFunc("POST /api/update/apply", s.requireAuth(s.handleUpdateApply))

	mux.HandleFunc("GET /api/logs", s.requireAuth(s.handleLogsAudit))
	mux.HandleFunc("GET /api/logs/files", s.requireAuth(s.handleLogFiles))
	mux.HandleFunc("GET /api/logs/file", s.requireAuth(s.handleLogFile))

	// Unknown API paths must answer with a JSON error (never the SPA shell or
	// the default plain-text 404). More specific method+path patterns above win.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "مسیر یافت نشد")
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			if !sameOrigin(r) {
				writeErr(w, http.StatusForbidden, "درخواست از مبدأ نامعتبر رد شد")
				return
			}
		}
		if r.URL.Path == "/api/" || r.URL.Path == "/api" {
			writeErr(w, http.StatusNotFound, "مسیر یافت نشد")
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func sameOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	if origin == "null" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookie)
		if err != nil || cookie.Value == "" {
			writeErr(w, http.StatusUnauthorized, "برای دسترسی ابتدا وارد شوید")
			return
		}
		sess, err := s.authMgr.Parse(cookie.Value)
		if err != nil || sess.User != s.store.Settings().AdminUser {
			writeErr(w, http.StatusUnauthorized, "نشست شما منقضی یا نامعتبر شده است؛ دوباره وارد شوید")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			token := r.Header.Get("X-CSRF-Token")
			if subtle.ConstantTimeCompare([]byte(token), []byte(sess.CSRF)) != 1 {
				writeErr(w, http.StatusForbidden, "توکن امنیتی CSRF نامعتبر است؛ صفحه را تازه کنید")
				return
			}
		}
		ctx := context.WithValue(r.Context(), sessionKey, sess)
		next(w, r.WithContext(ctx))
	}
}

func sessionFrom(r *http.Request) *auth.Session {
	if v, ok := r.Context().Value(sessionKey).(*auth.Session); ok {
		return v
	}
	return nil
}

func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     s.base,
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int((24 * time.Hour).Seconds()),
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     s.base,
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

func isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func decodeJSON(r *http.Request, dst any, maxBytes int64) error {
	if r.Body == nil {
		return errors.New("بدنه درخواست خالی است")
	}
	defer r.Body.Close()
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if ct != "" && !strings.HasPrefix(ct, "application/json") {
		return errors.New("نوع محتوای درخواست باید JSON باشد")
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if err != nil {
		return err
	}
	if int64(len(raw)) > maxBytes {
		return errors.New("حجم درخواست بیش از حد مجاز است")
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return errors.New("بدنه درخواست خالی است")
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return errors.New("ساختار JSON درخواست نامعتبر است")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"error": msg})
}

func writeOK(w http.ResponseWriter, v any) {
	writeJSON(w, http.StatusOK, v)
}

// ---------- pages ----------

type pageData struct {
	Base    string
	Version string
	User    string
	CSRF    string
	Product string
}

func (s *Server) render(w http.ResponseWriter, name string, data pageData) {
	var buf bytes.Buffer
	if err := s.tpl.ExecuteTemplate(&buf, name, data); err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func (s *Server) pageApp(w http.ResponseWriter, r *http.Request) {
	if !s.initialized() {
		http.Redirect(w, r, s.base+"/setup", http.StatusFound)
		return
	}
	var sess *auth.Session
	if c, err := r.Cookie(sessionCookie); err == nil {
		if parsed, err := s.authMgr.Parse(c.Value); err == nil && parsed.User == s.store.Settings().AdminUser {
			sess = parsed
		}
	}
	if sess == nil {
		http.Redirect(w, r, s.base+"/login", http.StatusFound)
		return
	}
	s.render(w, "app.html", pageData{
		Base: s.base, Version: version.Version, User: sess.User, CSRF: sess.CSRF, Product: version.ProductName,
	})
}

func (s *Server) pageLogin(w http.ResponseWriter, r *http.Request) {
	if !s.initialized() {
		http.Redirect(w, r, s.base+"/setup", http.StatusFound)
		return
	}
	if c, err := r.Cookie(sessionCookie); err == nil {
		if parsed, err := s.authMgr.Parse(c.Value); err == nil && parsed.User == s.store.Settings().AdminUser {
			http.Redirect(w, r, s.base+"/", http.StatusFound)
			return
		}
	}
	s.render(w, "login.html", pageData{Base: s.base, Version: version.Version, Product: version.ProductName})
}

func (s *Server) pageSetup(w http.ResponseWriter, r *http.Request) {
	if s.initialized() {
		http.Redirect(w, r, s.base+"/login", http.StatusFound)
		return
	}
	s.render(w, "setup.html", pageData{Base: s.base, Version: version.Version, Product: version.ProductName})
}

func (s *Server) audit(r *http.Request, user, action, target, detail string) {
	ip := ""
	if r != nil {
		ip = clientIP(r)
	}
	s.store.Audit(model.AuditEntry{
		User: user, Action: action, Target: target, Detail: detail, IP: ip,
	})
}
