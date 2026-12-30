package panel

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/randutil"
	"speedvpntunell/internal/validate"
	"speedvpntunell/internal/version"
)

type nodeInput struct {
	Name       string `json:"name"`
	PublicIP   string `json:"public_ip"`
	Region     string `json:"region"`
	Provider   string `json:"provider"`
	AgentURL   string `json:"agent_url"`
	AgentToken string `json:"agent_token"`
	Enabled    *bool  `json:"enabled"`
}

func validShortText(s string, max int) bool {
	if len(s) > max {
		return false
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func (s *Server) handleNodesList(w http.ResponseWriter, r *http.Request) {
	nodes := s.store.Nodes()
	if nodes == nil {
		nodes = []model.Node{}
	}
	writeOK(w, map[string]any{"nodes": nodes})
}

func (s *Server) handleNodeCreate(w http.ResponseWriter, r *http.Request) {
	var in nodeInput
	if err := decodeJSON(r, &in, 32<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	settings := s.store.Settings()
	n := model.Node{
		ID:       model.NewID("node"),
		Name:     strings.TrimSpace(in.Name),
		PublicIP: strings.TrimSpace(in.PublicIP),
		Region:   strings.TrimSpace(in.Region),
		Provider: strings.TrimSpace(in.Provider),
		AgentURL: strings.TrimRight(strings.TrimSpace(in.AgentURL), "/"),
		Enabled:  true,
	}
	if in.Enabled != nil {
		n.Enabled = *in.Enabled
	}
	if err := validate.Name(n.Name); err != nil {
		writeErr(w, http.StatusBadRequest, "نام نود باید بین ۲ تا ۴۸ کاراکتر باشد")
		return
	}
	if err := validate.IPv4(n.PublicIP); err != nil {
		writeErr(w, http.StatusBadRequest, "آی‌پی عمومی نود باید یک IPv4 معتبر باشد")
		return
	}
	if !validShortText(n.Region, 64) || !validShortText(n.Provider, 64) {
		writeErr(w, http.StatusBadRequest, "مقدار منطقه یا ارائه‌دهنده نامعتبر است")
		return
	}
	if n.AgentURL == "" {
		n.AgentURL = "https://" + net.JoinHostPort(n.PublicIP, strconv.Itoa(settings.AgentPort))
	}
	if err := validateURLWithHost(n.AgentURL); err != nil {
		writeErr(w, http.StatusBadRequest, "آدرس عامل نود نامعتبر است: "+err.Error())
		return
	}
	for _, other := range s.store.Nodes() {
		if other.PublicIP == n.PublicIP && strings.EqualFold(hostOfURL(other.AgentURL), hostOfURL(n.AgentURL)) {
			writeErr(w, http.StatusConflict, "نودی با این آی‌پی و آدرس عامل قبلاً ثبت شده است")
			return
		}
	}
	token := strings.TrimSpace(in.AgentToken)
	if token == "" {
		token = randutil.Token(24)
	} else if len(token) < 16 {
		writeErr(w, http.StatusBadRequest, "توکن عامل نود باید حداقل ۱۶ کاراکتر باشد")
		return
	}
	n.AgentToken = token
	if err := s.store.UpsertNode(n); err != nil {
		writeErr(w, http.StatusInternalServerError, "ذخیره نود ناموفق بود")
		return
	}
	s.audit(r, sessionFrom(r).User, "node.create", n.ID, n.Name+" ("+n.PublicIP+")")
	writeJSON(w, http.StatusCreated, map[string]any{"node": n, "bundle": s.nodeBundle(n, r)})
}

func (s *Server) handleNodeUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, ok := s.store.Node(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "نود یافت نشد")
		return
	}
	var in nodeInput
	if err := decodeJSON(r, &in, 32<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	settings := s.store.Settings()
	n := existing
	n.Name = strings.TrimSpace(in.Name)
	n.PublicIP = strings.TrimSpace(in.PublicIP)
	n.Region = strings.TrimSpace(in.Region)
	n.Provider = strings.TrimSpace(in.Provider)
	n.AgentURL = strings.TrimRight(strings.TrimSpace(in.AgentURL), "/")
	if in.Enabled != nil {
		n.Enabled = *in.Enabled
	}
	if err := validate.Name(n.Name); err != nil {
		writeErr(w, http.StatusBadRequest, "نام نود باید بین ۲ تا ۴۸ کاراکتر باشد")
		return
	}
	if err := validate.IPv4(n.PublicIP); err != nil {
		writeErr(w, http.StatusBadRequest, "آی‌پی عمومی نود باید یک IPv4 معتبر باشد")
		return
	}
	if !validShortText(n.Region, 64) || !validShortText(n.Provider, 64) {
		writeErr(w, http.StatusBadRequest, "مقدار منطقه یا ارائه‌دهنده نامعتبر است")
		return
	}
	if n.AgentURL == "" {
		n.AgentURL = "https://" + net.JoinHostPort(n.PublicIP, strconv.Itoa(settings.AgentPort))
	}
	if err := validateURLWithHost(n.AgentURL); err != nil {
		writeErr(w, http.StatusBadRequest, "آدرس عامل نود نامعتبر است: "+err.Error())
		return
	}
	for _, other := range s.store.Nodes() {
		if other.ID == n.ID {
			continue
		}
		if other.PublicIP == n.PublicIP && strings.EqualFold(hostOfURL(other.AgentURL), hostOfURL(n.AgentURL)) {
			writeErr(w, http.StatusConflict, "نود دیگری با این آی‌پی و آدرس عامل ثبت شده است")
			return
		}
	}
	if t := strings.TrimSpace(in.AgentToken); t != "" {
		if len(t) < 16 {
			writeErr(w, http.StatusBadRequest, "توکن عامل نود باید حداقل ۱۶ کاراکتر باشد")
			return
		}
		n.AgentToken = t
	}
	if err := s.store.UpsertNode(n); err != nil {
		writeErr(w, http.StatusInternalServerError, "ذخیره نود ناموفق بود")
		return
	}
	s.audit(r, sessionFrom(r).User, "node.update", n.ID, n.Name)
	refreshed, _ := s.store.Node(n.ID)
	writeOK(w, map[string]any{
		"node":   refreshed,
		"bundle": s.nodeBundle(refreshed, r),
		"note":   "برای اعمال تغییرات آدرس یا توکن، عامل نود را روی سرور خارجی به‌روزرسانی و تونل‌های این نود را دوباره راه‌اندازی کنید.",
	})
}

func (s *Server) handleNodeDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	n, ok := s.store.Node(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "نود یافت نشد")
		return
	}
	for _, t := range s.store.Tunnels() {
		if t.NodeID == id {
			writeErr(w, http.StatusConflict, fmt.Sprintf("ابتدا تونل «%s» را که به این نود وصل است حذف کنید", t.Name))
			return
		}
	}
	if !ok || !s.store.DeleteNode(id) {
		writeErr(w, http.StatusNotFound, "نود یافت نشد")
		return
	}
	s.audit(r, sessionFrom(r).User, "node.delete", id, n.Name)
	writeOK(w, map[string]any{"ok": true})
}

func (s *Server) handleNodeCheck(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	node, ok := s.store.Node(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "نود یافت نشد")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	online := s.checkNode(ctx, node)
	refreshed, _ := s.store.Node(id)
	writeOK(w, map[string]any{"online": online, "node": refreshed})
}

// checkNode polls a node agent and persists the result. It returns true when
// the agent answered successfully.
func (s *Server) checkNode(ctx context.Context, node model.Node) bool {
	st, latency, err := s.nc.Status(ctx, node)
	if err != nil {
		s.noteNodeFailure(node.ID)
		_, _ = s.store.UpdateNode(node.ID, func(n *model.Node) {
			n.Online = false
			n.LastError = err.Error()
			n.LatencyMS = 0
		})
		return false
	}
	s.clearNodeFailure(node.ID)
	lastSeen := st.Time
	if lastSeen.IsZero() {
		lastSeen = time.Now().UTC()
	}
	_, _ = s.store.UpdateNode(node.ID, func(n *model.Node) {
		n.Online = true
		n.LastSeen = lastSeen
		n.LatencyMS = roundTo1(latency)
		n.Metrics = st.Metrics
		n.LastError = ""
	})
	return true
}

func roundTo1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}

func (s *Server) handleNodeBundle(w http.ResponseWriter, r *http.Request) {
	node, ok := s.store.Node(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "نود یافت نشد")
		return
	}
	writeOK(w, map[string]any{"bundle": s.nodeBundle(node, r)})
}

// hubHTTPURL is the externally reachable panel URL of this hub, used by the
// node agent for a lightweight reachability check.
func (s *Server) hubHTTPURL(r *http.Request) string {
	settings := s.store.Settings()
	host := strings.TrimSpace(settings.PublicIP)
	if host == "" {
		host = hostOnly(r.Host)
	}
	scheme := "http"
	if isHTTPS(r) {
		scheme = "https"
	}
	return scheme + "://" + net.JoinHostPort(host, strconv.Itoa(settings.PanelPort)) + s.base + "/"
}

func (s *Server) nodeBundle(node model.Node, r *http.Request) map[string]any {
	settings := s.store.Settings()
	hubURL := s.hubHTTPURL(r)
	hubIP := strings.TrimSpace(settings.PublicIP)
	if hubIP == "" {
		hubIP = hostOnly(r.Host)
	}
	installURL := version.InstallURL()
	args := []string{
		"agent",
		"--token", shQuote(node.AgentToken),
		"--node-id", shQuote(node.ID),
		"--node-name", shQuote(node.Name),
		"--public-ip", node.PublicIP,
		"--listen", ":" + strconv.Itoa(settings.AgentPort),
		"--hub-url", shQuote(hubURL),
	}
	cmd := "curl -fsSL " + installURL + " | sudo bash -s -- " + strings.Join(args, " ")
	localCmd := "sudo speedvpntunell " + strings.Join(args, " ")
	config := map[string]any{
		"node_id":   node.ID,
		"node_name": node.Name,
		"public_ip": node.PublicIP,
		"token":     node.AgentToken,
		"listen":    ":" + strconv.Itoa(settings.AgentPort),
		"hub_url":   hubURL,
	}
	return map[string]any{
		"node_id":       node.ID,
		"node_name":     node.Name,
		"agent_url":     node.AgentURL,
		"agent_token":   node.AgentToken,
		"agent_listen":  ":" + strconv.Itoa(settings.AgentPort),
		"hub_url":       hubURL,
		"hub_ip":        hubIP,
		"hub_public_ip": hubIP,
		"install_url":   installURL,
		"command":       cmd,
		"local_command": localCmd,
		"config":        config,
		"steps": []string{
			"روی سرور خارجی (لینوکس Ubuntu/Debian یا Rocky/Alma) با کاربر root دستور نصب عامل را اجرا کنید.",
			"پورت " + strconv.Itoa(settings.AgentPort) + " را روی سرور خارجی برای آی‌پی سرور ایران در فایروال باز کنید.",
			"پروتکل GRE (شماره ۴۷) را بین دو سرور در فایروال هر دو طرف مجاز کنید.",
			"سپس در پنل روی «بررسی اتصال» بزنید تا وضعیت نود آنلاین شود.",
		},
	}
}

func validateURLWithHost(raw string) error {
	if err := validate.URL(raw); err != nil {
		return err
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return fmt.Errorf("آدرس باید شامل میزبان باشد")
	}
	return nil
}

func hostOfURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func hostOnly(hostport string) string {
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		return h
	}
	return hostport
}

func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}
