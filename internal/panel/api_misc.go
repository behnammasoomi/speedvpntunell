package panel

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"speedvpntunell/internal/backup"
	"speedvpntunell/internal/model"
	"speedvpntunell/internal/probe"
	"speedvpntunell/internal/validate"
	"speedvpntunell/internal/version"
)

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	settings := s.store.Settings()
	nodes := s.store.Nodes()
	tunnels := s.store.Tunnels()
	if nodes == nil {
		nodes = []model.Node{}
	}
	views := make([]tunnelView, 0, len(tunnels))
	onlineNodes, runningTunnels := 0, 0
	for _, n := range nodes {
		if n.Online {
			onlineNodes++
		}
	}
	for _, t := range tunnels {
		views = append(views, s.viewOf(t, nodes))
		if t.Status == model.StatusRunning {
			runningTunnels++
		}
	}
	writeOK(w, map[string]any{
		"version": version.Version,
		"commit":  version.Commit,
		"product": version.ProductName,
		"dry_run": s.dryRun,
		"role":    settings.Role,
		"metrics": s.collector.Collect(),
		"engines": s.mgr.EngineInfos(),
		"nodes":   nodes,
		"tunnels": views,
		"counts": map[string]int{
			"nodes":           len(nodes),
			"online_nodes":    onlineNodes,
			"tunnels":         len(tunnels),
			"running_tunnels": runningTunnels,
		},
		"panel": map[string]any{
			"base":       s.base,
			"port":       settings.PanelPort,
			"path":       settings.PanelPath,
			"public_ip":  settings.PublicIP,
			"admin_user": settings.AdminUser,
			"started_at": s.started.UTC(),
			"uptime_sec": int(time.Since(s.started).Seconds()),
		},
		"server_time": time.Now().UTC(),
	})
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	writeOK(w, map[string]any{"metrics": s.collector.Collect()})
}

func (s *Server) handleEngines(w http.ResponseWriter, r *http.Request) {
	writeOK(w, map[string]any{"engines": s.mgr.EngineInfos()})
}

// ---------- diagnostics ----------

type diagCheck struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
	Level  string `json:"level"` // ok, warn, error
}

func (s *Server) handleDiagnostics(w http.ResponseWriter, r *http.Request) {
	settings := s.store.Settings()
	env := s.mgr.Env()
	var checks []diagCheck
	add := func(name string, ok bool, level, detail string) {
		checks = append(checks, diagCheck{Name: name, OK: ok, Level: level, Detail: detail})
	}

	if s.dryRun {
		add("حالت آزمایشی (Dry-run)", true, "warn", "پنل در حالت پیش‌نمایش اجرا می‌شود؛ دستورات واقعی GRE/FRP اجرا نمی‌شوند و فقط کانفیگ‌ها تولید می‌شوند.")
	} else {
		add("حالت اجرای واقعی", true, "ok", "تونل‌ها به‌صورت واقعی روی سیستم‌عامل اجرا می‌شوند.")
	}

	add("سیستم‌عامل", runtime.GOOS == "linux", pickLevel(runtime.GOOS == "linux", "ok", "warn"), runtime.GOOS+"/"+runtime.GOARCH+" — اجرای واقعی GRE فقط روی لینوکس پشتیبانی می‌شود.")

	if ip, err := exec.LookPath("ip"); err == nil || s.dryRun {
		add("ابزار iproute2 (ip)", true, "ok", firstNonEmptyStr(ip, "ip"))
	} else {
		add("ابزار iproute2 (ip)", false, "error", "دستور ip پیدا نشد؛ بسته iproute2 را نصب کنید (apt install iproute2 یا dnf install iproute).")
	}

	ipFwd := readTrim("/proc/sys/net/ipv4/ip_forward")
	if ipFwd == "1" {
		add("فورواردینگ IPv4", true, "ok", "ip_forward = 1")
	} else if ipFwd == "" {
		add("فورواردینگ IPv4", true, "warn", "قابل خواندن نبود (روی لینوکس مقدار /proc/sys/net/ipv4/ip_forward بررسی می‌شود)")
	} else {
		add("فورواردینگ IPv4", false, "warn", "ip_forward = "+ipFwd+"؛ برای عبور ترافیک از تونل مقدار 1 لازم است (sysctl -w net.ipv4.ip_forward=1).")
	}

	greOK := false
	if _, err := os.Stat("/sys/module/gre"); err == nil {
		greOK = true
	}
	if mods, err := os.ReadFile("/proc/modules"); err == nil {
		if strings.Contains(string(mods), "\ngre ") || strings.HasPrefix(string(mods), "gre ") || strings.Contains(string(mods), "ip_gre") {
			greOK = true
		}
	}
	if greOK {
		add("پشتیبانی هسته از GRE", true, "ok", "ماژول/قابلیت GRE در دسترس است.")
	} else if runtime.GOOS == "linux" {
		add("پشتیبانی هسته از GRE", false, "warn", "ماژول gre در فهرست ماژول‌های بارگذاری‌شده دیده نشد؛ در صورت نیاز modprobe gre را اجرا کنید (در بسیاری از کرنل‌ها به‌صورت داخلی فعال است).")
	} else {
		add("پشتیبانی هسته از GRE", true, "warn", "فقط روی لینوکس قابل بررسی است.")
	}

	// Binaries used by engines. frpc and Xray run only on the foreign node, so
	// a missing local binary on the Iran hub must not raise a misleading
	// warning here (the foreign node agent reports its own binaries).
	for _, b := range []struct {
		label    string
		conf     string
		def      string
		nodeOnly bool
	}{
		{"frps (سرور FRP روی ایران)", settings.FRPSBinary, "frps", false},
		{"frpc (کلاینت FRP روی خارج)", settings.FRPCBinary, "frpc", true},
		{"Backhaul", settings.BackhaulBinary, "backhaul", false},
		{"Xray (روی سرور خارج)", settings.XrayBinary, "xray", true},
	} {
		name := strings.TrimSpace(b.conf)
		if name == "" {
			name = b.def
		}
		if p, err := exec.LookPath(name); err == nil {
			add("باینری "+b.label, true, "ok", p)
			continue
		}
		if filepath.IsAbs(name) {
			if st, err := os.Stat(name); err == nil && !st.IsDir() {
				add("باینری "+b.label, true, "ok", name)
				continue
			}
		}
		if b.nodeOnly {
			add("باینری "+b.label, true, "ok", "این باینری فقط روی سرور خارج لازم است؛ وجودش روی سرور ایران بررسی نمی‌شود.")
			continue
		}
		if filepath.IsAbs(name) {
			add("باینری "+b.label, false, "warn", "فایل "+name+" پیدا نشد؛ اگر از این موتور استفاده می‌کنید آن را نصب کنید.")
		} else {
			add("باینری "+b.label, false, "warn", "دستور "+name+" در PATH نیست؛ فقط برای موتورهای وابسته لازم است.")
		}
	}

	if err := validate.IPv4(settings.PublicIP); err == nil {
		add("آی‌پی عمومی سرور ایران", true, "ok", settings.PublicIP)
	} else {
		add("آی‌پی عمومی سرور ایران", false, "error", "در تنظیمات ثبت نشده است؛ برای ساخت تونل GRE لازم است.")
	}

	nodes := s.store.Nodes()
	online := 0
	for _, n := range nodes {
		if n.Online {
			online++
		}
	}
	add("سرورهای خارجی", len(nodes) > 0, pickLevel(len(nodes) > 0, "ok", "warn"), fmt.Sprintf("%d نود ثبت‌شده، %d آنلاین", len(nodes), online))

	tunnels := s.store.Tunnels()
	running := 0
	for _, t := range tunnels {
		if t.Status == model.StatusRunning {
			running++
		}
	}
	add("تونل‌ها", true, "ok", fmt.Sprintf("%d تونل، %d فعال", len(tunnels), running))

	if f, err := os.OpenFile(filepath.Join(s.store.Dir(), ".write-test"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); err == nil {
		_ = f.Close()
		_ = os.Remove(filepath.Join(s.store.Dir(), ".write-test"))
		add("دسترسی نوشتن به پوشه داده", true, "ok", s.store.Dir())
	} else {
		add("دسترسی نوشتن به پوشه داده", false, "error", "پوشه "+s.store.Dir()+" قابل نوشتن نیست: "+err.Error())
	}
	_ = env

	writeOK(w, map[string]any{
		"checks":  checks,
		"dry_run": s.dryRun,
		"version": version.Version,
		"time":    time.Now().UTC(),
	})
}

func readTrim(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func pickLevel(ok bool, a, b string) string {
	if ok {
		return a
	}
	return b
}

// ---------- path test ----------

func (s *Server) handlePathTest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		NodeID string `json:"node_id"`
		Target string `json:"target"`
		Port   int    `json:"port"`
		Count  int    `json:"count"`
	}
	if err := decodeJSON(r, &req, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	target := strings.TrimSpace(req.Target)
	if err := validate.Host(target); err != nil {
		writeErr(w, http.StatusBadRequest, "آدرس مقصد نامعتبر است")
		return
	}
	if err := validate.Port(req.Port); err != nil {
		writeErr(w, http.StatusBadRequest, "پورت مقصد باید بین ۱ تا ۶۵۵۳۵ باشد")
		return
	}
	count := req.Count
	if count <= 0 {
		count = 4
	}
	if count > 10 {
		count = 10
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	var hubRes model.PathTestResult
	var nodeRes model.PathTestResult
	var nodeErr string
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		hubRes = probe.TCP(ctx, target, req.Port, count, 1200*time.Millisecond)
	}()

	node, nodeOK := s.store.Node(strings.TrimSpace(req.NodeID))
	if nodeOK && node.AgentURL != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := s.nc.PathTest(ctx, node, target, req.Port, count)
			if err != nil {
				nodeErr = err.Error()
				return
			}
			nodeRes = res
		}()
	} else {
		nodeErr = "سرور خارجی انتخاب نشده یا آدرس عامل آن تنظیم نشده است"
	}
	wg.Wait()

	resp := map[string]any{
		"target":     target,
		"port":       req.Port,
		"count":      count,
		"hub":        hubRes,
		"node_error": nodeErr,
		"node_name":  node.Name,
	}
	if nodeErr == "" {
		resp["node"] = nodeRes
	}
	writeOK(w, resp)
}

// ---------- backup ----------

func (s *Server) handleBackupExport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.Password) < 10 {
		writeErr(w, http.StatusBadRequest, "رمز عبور بکاپ باید حداقل ۱۰ کاراکتر باشد")
		return
	}
	state := s.store.View()
	data, err := backup.Encrypt(state, req.Password)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "ساخت بکاپ ناموفق بود: "+err.Error())
		return
	}
	s.audit(r, sessionFrom(r).User, "backup.export", "", fmt.Sprintf("%d نود، %d تونل", len(state.Nodes), len(state.Tunnels)))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="speedvpntunell-backup-%s.svpnbk"`, time.Now().UTC().Format("20060102-150405")))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleBackupImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
		Data     string `json:"data"`
	}
	if err := decodeJSON(r, &req, 16<<20); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "رمز عبور بکاپ را وارد کنید")
		return
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(req.Data))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "فایل بکاپ نامعتبر است")
		return
	}
	env, err := backup.Decrypt(raw, req.Password)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	st := env.State
	if st.Settings.Role != "" && st.Settings.Role != model.RoleHub {
		writeErr(w, http.StatusBadRequest, "این بکاپ مربوط به یک نود خارجی است و روی پنل مرکزی قابل بازگردانی نیست")
		return
	}
	st.Settings.Role = model.RoleHub

	// Always keep a safety copy of the current state, encrypted with the same
	// password supplied for the import.
	bdir := filepath.Join(s.store.Dir(), "backups")
	_ = os.MkdirAll(bdir, 0o700)
	preName := "pre-restore-" + time.Now().UTC().Format("20060102-150405") + ".svpnbk"
	prePath := filepath.Join(bdir, preName)
	if err := backup.WriteFile(prePath, s.store.View(), req.Password); err != nil {
		writeErr(w, http.StatusInternalServerError, "ذخیره نسخه پشتیبان پیش از بازگردانی ناموفق بود: "+err.Error())
		return
	}

	s.opMu.Lock()
	// Always keep the running server's session-signing secret: the in-memory
	// auth manager validates cookies with it, so replacing it would silently
	// log out every active browser session (and does not affect backup fidelity
	// of nodes/tunnels).
	current := s.store.Settings()
	if current.SessionSecret != "" {
		st.Settings.SessionSecret = current.SessionSecret
	}
	err = s.store.Restore(st)
	s.opMu.Unlock()
	if err != nil {
		writeErr(w, http.StatusBadRequest, "بازگردانی ناموفق بود: "+err.Error())
		return
	}
	_ = EnsureServerSettings(s.store)
	s.RefreshSettings()
	restored := s.store.Settings()
	note := "بکاپ با موفقیت بازگردانی شد. اگر نام کاربری مدیر در بکاپ متفاوت باشد باید دوباره وارد شوید."
	if restored.PanelPath != current.PanelPath || restored.PanelPort != current.PanelPort || restored.ListenAddr != current.ListenAddr {
		note += " مسیر/پورت پنل در بکاپ با تنظیمات فعلی متفاوت است؛ سرویس را یک بار ریاستارت کنید و از مسیر جدید وارد شوید."
	}
	s.audit(r, sessionFrom(r).User, "backup.import", "", "بازگردانی از فایل بکاپ")
	writeOK(w, map[string]any{
		"ok":                 true,
		"note":               note,
		"pre_restore_backup": filepath.ToSlash(filepath.Join("backups", preName)),
		"nodes":              len(s.store.Nodes()),
		"tunnels":            len(s.store.Tunnels()),
	})
}

// ---------- settings ----------

func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	st := s.store.Settings()
	writeOK(w, map[string]any{
		"settings": map[string]any{
			"admin_user":      st.AdminUser,
			"panel_port":      st.PanelPort,
			"panel_path":      st.PanelPath,
			"listen_addr":     st.ListenAddr,
			"agent_port":      st.AgentPort,
			"agent_listen":    st.AgentListen,
			"role":            st.Role,
			"public_ip":       st.PublicIP,
			"frps_binary":     st.FRPSBinary,
			"frpc_binary":     st.FRPCBinary,
			"backhaul_binary": st.BackhaulBinary,
			"xray_binary":     st.XrayBinary,
			"telegram_token":  st.TelegramToken,
			"telegram_chat":   st.TelegramChat,
			"webhook_url":     st.WebhookURL,
			"totp_enabled":    st.TOTPEnabled,
			"dry_run":         s.dryRun,
			"xui":             redactXUISettings(st.XUI),
			"initialized_at":  st.InitializedAt,
			"updated_at":      st.UpdatedAt,
		},
		"info": map[string]any{
			"version":     version.Version,
			"repo":        version.RepoSlug,
			"install_url": version.InstallURL(),
			"data_dir":    s.store.Dir(),
			"base":        s.base,
			"platform":    runtime.GOOS + "/" + runtime.GOARCH,
		},
	})
}

type settingsInput struct {
	PublicIP       string `json:"public_ip"`
	FRPSBinary     string `json:"frps_binary"`
	FRPCBinary     string `json:"frpc_binary"`
	BackhaulBinary string `json:"backhaul_binary"`
	XrayBinary     string `json:"xray_binary"`
	TelegramToken  string `json:"telegram_token"`
	TelegramChat   string `json:"telegram_chat"`
	WebhookURL     string `json:"webhook_url"`
}

func validBinaryField(v string) error {
	if len(v) > 400 {
		return errors.New("مسیر باینری بیش از حد طولانی است")
	}
	for _, r := range v {
		if r < 0x20 || r == 0x7f {
			return errors.New("مسیر باینری شامل کاراکتر غیرمجاز است")
		}
	}
	if strings.HasPrefix(v, "-") {
		return errors.New("مسیر باینری نباید با - شروع شود")
	}
	return nil
}

func (s *Server) handleSettingsUpdate(w http.ResponseWriter, r *http.Request) {
	var in settingsInput
	if err := decodeJSON(r, &in, 16<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	pubIP := strings.TrimSpace(in.PublicIP)
	if pubIP != "" {
		if err := validate.IPv4(pubIP); err != nil {
			writeErr(w, http.StatusBadRequest, "آی‌پی عمومی سرور ایران باید یک IPv4 معتبر باشد (مثلاً 203.0.113.10)")
			return
		}
	}
	binaries := map[string]string{
		"frps_binary":     strings.TrimSpace(in.FRPSBinary),
		"frpc_binary":     strings.TrimSpace(in.FRPCBinary),
		"backhaul_binary": strings.TrimSpace(in.BackhaulBinary),
		"xray_binary":     strings.TrimSpace(in.XrayBinary),
	}
	for label, v := range binaries {
		if err := validBinaryField(v); err != nil {
			writeErr(w, http.StatusBadRequest, label+": "+err.Error())
			return
		}
	}
	hook := strings.TrimSpace(in.WebhookURL)
	if hook != "" {
		if err := validateURLWithHost(hook); err != nil {
			writeErr(w, http.StatusBadRequest, "آدرس وب‌هوک نامعتبر است: "+err.Error())
			return
		}
	}
	tgToken := strings.TrimSpace(in.TelegramToken)
	if len(tgToken) > 200 || strings.ContainsAny(tgToken, " \t\r\n") {
		writeErr(w, http.StatusBadRequest, "توکن ربات تلگرام نامعتبر است")
		return
	}
	tgChat := strings.TrimSpace(in.TelegramChat)
	if len(tgChat) > 64 || !validShortText(tgChat, 64) {
		writeErr(w, http.StatusBadRequest, "شناسه چت تلگرام نامعتبر است")
		return
	}
	if (tgToken == "") != (tgChat == "") {
		writeErr(w, http.StatusBadRequest, "برای فعال‌سازی تلگرام هم توکن ربات و هم شناسه چت لازم است")
		return
	}

	err := s.store.UpdateSettings(func(sp *model.Settings) error {
		sp.PublicIP = pubIP
		sp.FRPSBinary = binaries["frps_binary"]
		sp.FRPCBinary = binaries["frpc_binary"]
		sp.BackhaulBinary = binaries["backhaul_binary"]
		sp.XrayBinary = binaries["xray_binary"]
		sp.TelegramToken = tgToken
		sp.TelegramChat = tgChat
		sp.WebhookURL = hook
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "ذخیره تنظیمات ناموفق بود")
		return
	}
	// Keep HostPublicIP on existing tunnels in sync with the new public IP so
	// client links and status messages stay accurate.
	if pubIP != "" {
		for _, t := range s.store.Tunnels() {
			if t.HubPublicIP != pubIP {
				_, _ = s.store.UpdateTunnel(t.ID, func(tun *model.Tunnel) { tun.HubPublicIP = pubIP })
			}
		}
	}
	s.RefreshSettings()
	s.audit(r, sessionFrom(r).User, "settings.update", "", "تنظیمات پنل به‌روزرسانی شد")
	writeOK(w, map[string]any{"ok": true, "note": "تنظیمات ذخیره شد. مسیر باینری‌ها از این پس در راه‌اندازی‌های بعدی تونل‌ها اعمال می‌شود."})
}

func (s *Server) handleNotifyTest(w http.ResponseWriter, r *http.Request) {
	st := s.store.Settings()
	if strings.TrimSpace(st.WebhookURL) == "" && (strings.TrimSpace(st.TelegramToken) == "" || strings.TrimSpace(st.TelegramChat) == "") {
		writeErr(w, http.StatusBadRequest, "هیچ کانال اعلانی تنظیم نشده است؛ ابتدا توکن/چت تلگرام یا آدرس وب‌هوک را ذخیره کنید")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	msg := fmt.Sprintf("🔔 پیام آزمایشی از %s\nسرور: %s\nزمان: %s", version.ProductName, s.store.Settings().PublicIP, time.Now().Format("2006-01-02 15:04:05"))
	if err := s.notifier.Send(ctx, st.TelegramToken, st.TelegramChat, st.WebhookURL, msg); err != nil {
		writeErr(w, http.StatusBadGateway, "ارسال اعلان ناموفق بود: "+err.Error())
		return
	}
	s.audit(r, sessionFrom(r).User, "notify.test", "", "پیام آزمایشی ارسال شد")
	writeOK(w, map[string]any{"ok": true})
}

// ---------- logs ----------

func (s *Server) handleLogsAudit(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	logs := s.store.AuditLogs(limit)
	if logs == nil {
		logs = []model.AuditEntry{}
	}
	writeOK(w, map[string]any{"logs": logs})
}

var logFileRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,119}$`)

func (s *Server) handleLogFiles(w http.ResponseWriter, r *http.Request) {
	dir := filepath.Join(s.store.Dir(), "logs")
	entries, err := os.ReadDir(dir)
	if err != nil {
		writeOK(w, map[string]any{"files": []any{}, "dir": dir})
		return
	}
	type fileInfo struct {
		Name    string    `json:"name"`
		Size    int64     `json:"size"`
		ModTime time.Time `json:"mod_time"`
	}
	files := make([]fileInfo, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, fileInfo{Name: e.Name(), Size: info.Size(), ModTime: info.ModTime().UTC()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime.After(files[j].ModTime) })
	writeOK(w, map[string]any{"files": files, "dir": dir})
}

func (s *Server) handleLogFile(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if !logFileRe.MatchString(name) || strings.Contains(name, "..") {
		writeErr(w, http.StatusBadRequest, "نام فایل لاگ نامعتبر است")
		return
	}
	path := filepath.Join(s.store.Dir(), "logs", name)
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() {
		writeErr(w, http.StatusNotFound, "فایل لاگ یافت نشد")
		return
	}
	f, err := os.Open(path)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "باز کردن فایل لاگ ناموفق بود")
		return
	}
	defer f.Close()
	const maxRead = 64 << 10
	truncated := false
	if st.Size() > maxRead {
		truncated = true
		_, _ = f.Seek(st.Size()-maxRead, io.SeekStart)
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxRead))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "خواندن فایل لاگ ناموفق بود")
		return
	}
	writeOK(w, map[string]any{"name": name, "content": string(raw), "truncated": truncated, "size": st.Size()})
}
