package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"speedvpntunell/internal/agent"
	"speedvpntunell/internal/auth"
	"speedvpntunell/internal/backup"
	"speedvpntunell/internal/config"
	"speedvpntunell/internal/model"
	"speedvpntunell/internal/panel"
	"speedvpntunell/internal/store"
	"speedvpntunell/internal/system"
	"speedvpntunell/internal/tlsutil"
	"speedvpntunell/internal/tunnel"
	"speedvpntunell/internal/validate"
	"speedvpntunell/internal/version"
)

const credentialsFile = "initial-credentials.txt"

var userRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{2,31}$`)

func main() {
	log.SetFlags(log.LstdFlags)
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(0)
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	var err error
	switch cmd {
	case "serve":
		err = cmdServe(args)
	case "init":
		err = cmdInit(args)
	case "agent":
		err = cmdAgent(args)
	case "backup":
		err = cmdBackup(args)
	case "status":
		err = cmdStatus(args)
	case "reset-password":
		err = cmdResetPassword(args)
	case "show-panel-url":
		err = cmdShowURL(args)
	case "version", "--version", "-v":
		printVersion()
	case "help", "--help", "-h":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "دستور ناشناخته: %s\n\n", cmd)
		printUsage()
		os.Exit(2)
	}
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintln(os.Stderr, "خطا:", err.Error())
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Printf(`%s %s

استفاده: %s <دستور> [گزینه‌ها]

دستورها:
  serve             اجرای پنل مرکزی روی سرور ایران (Hub)
  init              راه‌اندازی اولیه پنل و ساخت حساب مدیر
  agent             اجرای عامل تونل روی سرور خارجی (Node)
  backup export     ساخت بکاپ رمزنگاری‌شده از تنظیمات
  backup import     بازگردانی بکاپ روی پنل
  status            نمایش خلاصه وضعیت
  reset-password    تغییر یا بازنشانی رمز عبور مدیر
  show-panel-url    نمایش آدرس ورود به پنل
  version           نمایش نسخه

برای دیدن گزینه‌های هر دستور: %s <دستور> --help
`, version.ProductName, version.Version, version.BinaryName, version.BinaryName)
}

func printVersion() {
	fmt.Printf("%s %s (commit %s, built %s)\n", version.ProductName, version.Version, version.Commit, version.BuildTime)
	fmt.Printf("مخزن: https://github.com/%s\n", version.RepoSlug)
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	return fs
}

func ensureAbs(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

// ---------- init ----------

func cmdInit(args []string) error {
	fs := newFlagSet("init")
	dataDir := fs.String("data-dir", config.DefaultDataDir(), "پوشه داده پنل")
	role := fs.String("role", model.RoleHub, "نقش (فقط hub پشتیبانی می‌شود؛ برای سرور خارجی از agent استفاده کنید)")
	panelPort := fs.Int("panel-port", 8080, "پورت وب پنل")
	panelPath := fs.String("panel-path", "panel", "مسیر URL پنل")
	listen := fs.String("listen", "0.0.0.0", "آدرس شنود پنل")
	agentPort := fs.Int("agent-port", 8443, "پورت پیش‌فرض عامل روی سرورهای خارجی")
	publicIP := fs.String("public-ip", "", "آی‌پی عمومی سرور ایران")
	adminUser := fs.String("admin-user", "admin", "نام کاربری مدیر")
	password := fs.String("password", "", "رمز عبور مدیر (حداقل ۱۰ کاراکتر)")
	randomPass := fs.Bool("random-password", false, "ساخت رمز عبور تصادفی قوی")
	dryRun := fs.Bool("dry-run", false, "حالت آزمایشی بدون اعمال واقعی تونل‌ها")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*role) != model.RoleHub {
		return errors.New("init فقط برای نقش hub است؛ برای سرور خارجی دستور agent را با گزینه‌های --token و --node-id اجرا کنید")
	}
	if err := validate.Port(*panelPort); err != nil {
		return errors.New("پورت پنل باید بین ۱ تا ۶۵۵۳۵ باشد")
	}
	if err := validate.Port(*agentPort); err != nil {
		return errors.New("پورت عامل باید بین ۱ تا ۶۵۵۳۵ باشد")
	}
	if *panelPort == *agentPort {
		return errors.New("پورت پنل و پورت عامل نباید یکی باشند")
	}
	if err := validate.PanelPath(strings.Trim(*panelPath, "/")); err != nil {
		return errors.New("مسیر پنل باید ۴ تا ۶۴ کاراکتر شامل حروف انگلیسی، عدد، - یا _ باشد")
	}
	*panelPath = strings.Trim(*panelPath, "/")
	if err := validate.IPv4(*listen); err != nil && *listen != "0.0.0.0" && *listen != "127.0.0.1" {
		return errors.New("آدرس شنود پنل باید یک IPv4 معتبر باشد")
	}
	ip := strings.TrimSpace(*publicIP)
	if ip != "" {
		if err := validate.IPv4(ip); err != nil {
			return errors.New("آی‌پی عمومی سرور ایران باید IPv4 معتبر باشد")
		}
	}
	user := strings.TrimSpace(*adminUser)
	if !userRe.MatchString(user) {
		return errors.New("نام کاربری باید ۳ تا ۳۲ کاراکتر و شامل حروف انگلیسی، عدد، نقطه، خط تیره یا زیرخط باشد")
	}

	st, err := store.Open(*dataDir)
	if err != nil {
		return err
	}
	cur := st.Settings()
	if cur.AdminHash != "" {
		return errors.New("پنل قبلاً راه‌اندازی شده است؛ برای تغییر رمز از reset-password استفاده کنید")
	}

	pass := *password
	generated := false
	if pass == "" || *randomPass {
		pass = auth.RandomPassword()
		generated = true
	}
	if len(pass) < 10 {
		return errors.New("رمز عبور مدیر باید حداقل ۱۰ کاراکتر باشد")
	}
	hash, err := auth.HashPassword(pass)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	err = st.UpdateSettings(func(sp *model.Settings) error {
		sp.Version = model.StateVersion
		sp.Role = model.RoleHub
		sp.PanelPort = *panelPort
		sp.PanelPath = *panelPath
		sp.ListenAddr = *listen
		sp.AgentPort = *agentPort
		if sp.AgentListen == "" {
			sp.AgentListen = "0.0.0.0:" + strconv.Itoa(*agentPort)
		}
		sp.PublicIP = ip
		sp.AdminUser = user
		sp.AdminHash = hash
		sp.DryRun = *dryRun
		if sp.SessionSecret == "" {
			sp.SessionSecret = auth.RandomPassword() + auth.RandomPassword()
		}
		if sp.AgentToken == "" {
			sp.AgentToken = auth.RandomPassword() + auth.RandomPassword()
		}
		sp.InitializedAt = now
		return nil
	})
	if err != nil {
		return err
	}
	absDir := ensureAbs(*dataDir)
	url := fmt.Sprintf("http://%s:%d/%s/", displayHost(ip), *panelPort, *panelPath)
	creds := fmt.Sprintf(`%s %s - اطلاعات ورود اولیه
آدرس پنل: %s
نام کاربری: %s
رمز عبور: %s
پوشه داده: %s
تاریخ ساخت: %s

نکته: پس از اولین ورود، رمز عبور را از بخش «حساب کاربری» تغییر دهید و این فایل را حذف یا محافظت کنید.
`, version.ProductName, version.Version, url, user, pass, absDir, now.Format(time.RFC3339))
	credPath := filepath.Join(absDir, credentialsFile)
	if err := os.WriteFile(credPath, []byte(creds), 0o600); err != nil {
		return fmt.Errorf("ذخیره فایل اطلاعات ورود ناموفق بود: %w", err)
	}
	if generated {
		fmt.Printf("رمز عبور تصادفی ساخته شد و در فایل %s ذخیره شد.\n\n", credPath)
	}
	fmt.Print(creds)
	fmt.Printf("\nگام بعدی: سرویس پنل را اجرا کنید:\n  sudo %s serve --data-dir %s\n", version.BinaryName, *dataDir)
	return nil
}

func displayHost(ip string) string {
	if strings.TrimSpace(ip) == "" {
		return "SERVER_IP"
	}
	return ip
}

// ---------- serve ----------

func cmdServe(args []string) error {
	fs := newFlagSet("serve")
	dataDir := fs.String("data-dir", config.DefaultDataDir(), "پوشه داده پنل")
	listen := fs.String("listen", "", "بازنویسی آدرس شنود پنل (مثلاً 127.0.0.1:8080)")
	dryRun := fs.Bool("dry-run", false, "حالت آزمایشی بدون اعمال واقعی تونل‌ها")
	tlsCert := fs.String("tls-cert", "", "مسیر فایل گواهی TLS برای سرویس HTTPS (اختیاری)")
	tlsKey := fs.String("tls-key", "", "مسیر فایل کلید TLS (اختیاری)")
	noAutoStart := fs.Bool("no-autostart", false, "راه‌اندازی خودکار تونل‌ها در شروع را غیرفعال می‌کند")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if (*tlsCert == "") != (*tlsKey == "") {
		return errors.New("برای HTTPS باید هم --tls-cert و هم --tls-key را وارد کنید")
	}

	st, err := store.Open(*dataDir)
	if err != nil {
		return err
	}
	cur := st.Settings()
	if cur.Role == model.RoleNode {
		return errors.New("این پوشه داده متعلق به یک نود خارجی است؛ روی سرور ایران از دستور serve استفاده کنید")
	}
	srv, err := panel.NewServer(st, panel.Options{DataDir: *dataDir, DryRun: *dryRun})
	if err != nil {
		return err
	}
	settings := st.Settings()

	addr := strings.TrimSpace(*listen)
	if addr == "" {
		addr = net.JoinHostPort(settings.ListenAddr, strconv.Itoa(settings.PanelPort))
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("شنود روی %s ناموفق بود: %w", addr, err)
	}
	if *tlsCert != "" {
		cert, err := tls.LoadX509KeyPair(*tlsCert, *tlsKey)
		if err != nil {
			_ = ln.Close()
			return fmt.Errorf("بارگذاری گواهی TLS ناموفق بود: %w", err)
		}
		ln = tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	scheme := "http"
	if *tlsCert != "" {
		scheme = "https"
	}
	host := displayHost(settings.PublicIP)
	if host == "SERVER_IP" {
		host = "SERVER_IP"
	}
	baseURL := fmt.Sprintf("%s://%s:%d%s/", scheme, host, settings.PanelPort, srv.Base())
	log.Printf("%s %s در حال اجراست", version.ProductName, version.Version)
	log.Printf("آدرس پنل: %s (شنود روی %s)", baseURL, ln.Addr().String())
	if !srvInitialized(st) {
		log.Printf("پنل هنوز راه‌اندازی نشده است. کد راه‌اندازی اولیه: %s", srv.SetupCode())
		log.Printf("برای ساخت حساب مدیر یا دستور init را اجرا کنید یا به آدرس %ssetup بروید (کد در فایل %s نیز هست).",
			baseURL, filepath.Join(st.Dir(), "setup-code.txt"))
	} else {
		log.Printf("نام کاربری مدیر: %s (پورت پنل: %d، مسیر: %s)", settings.AdminUser, settings.PanelPort, srv.Base())
	}
	if srv.IsDry() {
		log.Printf("حالت آزمایشی (dry-run) فعال است: دستورات GRE/FRP/Backhaul/Xray واقعاً اجرا نمی‌شوند.")
	}

	httpSrv := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       45 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		if !*noAutoStart {
			srv.AutoStartEnabled(ctx)
		}
		srv.StartBackground(ctx)
	}()

	errCh := make(chan error, 1)
	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		log.Printf("در حال توقف پنل…")
	case err := <-errCh:
		if err != nil {
			srv.Shutdown()
			return err
		}
	}
	shutCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutCtx)
	srv.Shutdown()
	return nil
}

func srvInitialized(st *store.Store) bool {
	s := st.Settings()
	return s.AdminHash != "" && s.AdminUser != ""
}

// ---------- agent ----------

func cmdAgent(args []string) error {
	fs := newFlagSet("agent")
	dataDir := fs.String("data-dir", config.DefaultDataDir(), "پوشه داده عامل")
	listen := fs.String("listen", "", "آدرس و پورت شنود عامل (پیش‌فرض :8443)")
	token := fs.String("token", "", "توکن عامل (از پنل مرکزی دریافت می‌شود)")
	nodeID := fs.String("node-id", "", "شناسه نود (از پنل مرکزی دریافت می‌شود)")
	nodeName := fs.String("node-name", "", "نام نمایشی نود")
	publicIP := fs.String("public-ip", "", "آی‌پی عمومی سرور خارجی")
	hubURL := fs.String("hub-url", "", "آدرس پنل مرکزی برای بررسی دسترس‌پذیری")
	dryRun := fs.Bool("dry-run", false, "حالت آزمایشی بدون اعمال واقعی تونل‌ها")
	saveOnly := fs.Bool("save-only", false, "فقط ذخیره تنظیمات عامل و خروج (بدون اجرای سرور؛ برای نصب‌کننده)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ip := strings.TrimSpace(*publicIP)
	if ip != "" {
		if err := validate.IPv4(ip); err != nil {
			return errors.New("آی‌پی عمومی سرور خارجی باید IPv4 معتبر باشد")
		}
	}
	if *hubURL != "" {
		if err := validate.URL(*hubURL); err != nil {
			return errors.New("آدرس پنل مرکزی (--hub-url) باید با http:// یا https:// شروع شود")
		}
	}

	st, err := store.Open(*dataDir)
	if err != nil {
		return err
	}
	cur := st.Settings()
	if cur.Role == model.RoleHub {
		return errors.New("این پوشه داده متعلق به پنل مرکزی (hub) است؛ برای سرور خارجی یک پوشه داده جداگانه (پیش‌فرض /etc/speedvpntunell) بدهید")
	}
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "foreign-node"
	}
	tok := strings.TrimSpace(*token)
	if tok == "" {
		tok = cur.AgentToken
	}
	if len(tok) < 16 {
		return errors.New("توکن عامل لازم است (--token)؛ آن را از بخش «سرورهای خارجی» در پنل کپی کنید")
	}
	nid := strings.TrimSpace(*nodeID)
	if nid == "" {
		nid = cur.NodeID
	}
	if nid == "" {
		nid = model.NewID("node")
	}
	nm := strings.TrimSpace(*nodeName)
	if nm == "" {
		nm = cur.NodeName
	}
	if nm == "" {
		nm = hostname
	}
	effectiveListen := strings.TrimSpace(*listen)
	if effectiveListen == "" {
		effectiveListen = cur.AgentListen
	}
	if effectiveListen == "" {
		effectiveListen = ":8443"
	}
	if _, _, err := net.SplitHostPort(effectiveListen); err != nil {
		return fmt.Errorf("آدرس شنود عامل نامعتبر است (%s): %w", effectiveListen, err)
	}
	if len(effectiveListen) > 0 && effectiveListen[0] == ':' {
		effectiveListen = "0.0.0.0" + effectiveListen
	}

	dry := *dryRun || cur.DryRun
	err = st.UpdateSettings(func(sp *model.Settings) error {
		sp.Role = model.RoleNode
		sp.Version = model.StateVersion
		sp.NodeID = nid
		sp.NodeName = nm
		sp.AgentToken = tok
		sp.AgentListen = effectiveListen
		if ip != "" {
			sp.PublicIP = ip
		}
		if *hubURL != "" {
			sp.HubAgentURL = strings.TrimRight(*hubURL, "/") + "/"
		}
		sp.DryRun = dry
		return nil
	})
	if err != nil {
		return err
	}
	settings := st.Settings()
	if *saveOnly {
		fmt.Printf("تنظیمات عامل ذخیره شد: نود %s (%s) روی %s، آی‌پی عمومی %s، پوشه داده %s\n",
			settings.NodeName, settings.NodeID, settings.AgentListen, firstNonEmpty(settings.PublicIP, "—"), ensureAbs(*dataDir))
		return nil
	}
	env := tunnel.Env{
		DataDir:  st.Dir(),
		Role:     model.RoleNode,
		Settings: settings,
		Runner:   &system.ExecRunner{Dry: dry},
		DryRun:   dry,
	}
	mgr := tunnel.NewManager(env)
	ag := agent.New(st, mgr)

	certPath := filepath.Join(st.Dir(), "agent-tls.crt")
	keyPath := filepath.Join(st.Dir(), "agent-tls.key")
	hosts := []string{"localhost", "127.0.0.1", hostname}
	if settings.PublicIP != "" {
		hosts = append(hosts, settings.PublicIP)
	}
	cert, err := tlsutil.EnsureSelfSigned(certPath, keyPath, hosts)
	if err != nil {
		return fmt.Errorf("ساخت گواهی TLS عامل ناموفق بود: %w", err)
	}
	ln, err := net.Listen("tcp", effectiveListen)
	if err != nil {
		return fmt.Errorf("شنود عامل روی %s ناموفق بود: %w", effectiveListen, err)
	}
	tlsLn := tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Printf("%s agent %s در حال اجراست (نود %s / %s)", version.ProductName, version.Version, settings.NodeName, settings.NodeID)
	log.Printf("شنود TLS روی https://%s (توکن عامل فعال است)", tlsLn.Addr().String())
	if settings.PublicIP == "" {
		log.Printf("هشدار: --public-ip تنظیم نشده است؛ برای ساخت تونل GRE آن را تنظیم کنید.")
	}
	if dry {
		log.Printf("حالت آزمایشی (dry-run) برای عامل فعال است.")
	}

	httpSrv := &http.Server{
		Handler:           ag.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
	go func() {
		ag.Resume(ctx)
	}()
	errCh := make(chan error, 1)
	go func() {
		if err := httpSrv.Serve(tlsLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()
	select {
	case <-ctx.Done():
		log.Printf("در حال توقف عامل…")
	case err := <-errCh:
		if err != nil {
			mgr.Shutdown()
			return err
		}
	}
	shutCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutCtx)
	mgr.Shutdown()
	return nil
}

// ---------- backup ----------

func cmdBackup(args []string) error {
	if len(args) == 0 {
		return errors.New("استفاده: backup export|import [گزینه‌ها]")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "export":
		fs := newFlagSet("backup export")
		dataDir := fs.String("data-dir", config.DefaultDataDir(), "پوشه داده")
		out := fs.String("out", "", "مسیر فایل خروجی بکاپ")
		password := fs.String("password", "", "رمز عبور بکاپ (حداقل ۱۰ کاراکتر)")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if strings.TrimSpace(*out) == "" {
			return errors.New("مسیر فایل خروجی (--out) را مشخص کنید")
		}
		pass := *password
		if pass == "" {
			pass = readPassword("رمز عبور بکاپ: ")
		}
		if len(pass) < 10 {
			return errors.New("رمز عبور بکاپ باید حداقل ۱۰ کاراکتر باشد")
		}
		st, err := store.Open(*dataDir)
		if err != nil {
			return err
		}
		state := st.View()
		if state.Settings.AdminHash == "" {
			return errors.New("پنل هنوز راه‌اندازی نشده است")
		}
		data, err := backup.Encrypt(state, pass)
		if err != nil {
			return err
		}
		if dir := filepath.Dir(*out); dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return err
			}
		}
		if err := os.WriteFile(*out, data, 0o600); err != nil {
			return err
		}
		st.Audit(model.AuditEntry{User: "cli", Action: "backup.export", Detail: *out})
		fmt.Printf("بکاپ رمزنگاری‌شده ساخته شد: %s (%d بایت، %d نود، %d تونل)\n", *out, len(data), len(state.Nodes), len(state.Tunnels))
		return nil
	case "import":
		fs := newFlagSet("backup import")
		dataDir := fs.String("data-dir", config.DefaultDataDir(), "پوشه داده")
		in := fs.String("in", "", "مسیر فایل بکاپ")
		password := fs.String("password", "", "رمز عبور بکاپ")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if strings.TrimSpace(*in) == "" {
			return errors.New("مسیر فایل ورودی (--in) را مشخص کنید")
		}
		pass := *password
		if pass == "" {
			pass = readPassword("رمز عبور بکاپ: ")
		}
		data, err := os.ReadFile(*in)
		if err != nil {
			return err
		}
		env, err := backup.Decrypt(data, pass)
		if err != nil {
			return err
		}
		state := env.State
		if state.Settings.Role != "" && state.Settings.Role != model.RoleHub {
			return errors.New("این بکاپ مربوط به نود خارجی است و روی پنل قابل بازگردانی نیست")
		}
		st, err := store.Open(*dataDir)
		if err != nil {
			return err
		}
		bdir := filepath.Join(st.Dir(), "backups")
		_ = os.MkdirAll(bdir, 0o700)
		pre := filepath.Join(bdir, "pre-restore-"+time.Now().UTC().Format("20060102-150405")+".svpnbk")
		if st.Settings().AdminHash != "" {
			if err := backup.WriteFile(pre, st.View(), pass); err != nil {
				return fmt.Errorf("ذخیره بکاپ ایمنی پیش از بازگردانی ناموفق بود: %w", err)
			}
		}
		if err := st.Restore(state); err != nil {
			return err
		}
		if err := panel.EnsureServerSettings(st); err != nil {
			return err
		}
		st.Audit(model.AuditEntry{User: "cli", Action: "backup.import", Detail: *in})
		after := st.View()
		fmt.Printf("بکاپ بازگردانی شد: %d نود، %d تونل\n", len(after.Nodes), len(after.Tunnels))
		fmt.Printf("بکاپ ایمنی از وضعیت قبلی: %s\n", pre)
		fmt.Println("اگر سرویس پنل در حال اجراست، آن را ریاستارت کنید تا وضعیت جدید بارگذاری شود.")
		return nil
	default:
		return fmt.Errorf("زیرفرمان ناشناخته backup: %s", sub)
	}
}

func readPassword(prompt string) string {
	if v := os.Getenv("SPEEDVPNTUNELL_BACKUP_PASSWORD"); v != "" {
		return v
	}
	fmt.Fprint(os.Stderr, prompt)
	rd := bufio.NewReader(os.Stdin)
	line, _ := rd.ReadString('\n')
	return strings.TrimRight(line, "\r\n")
}

// ---------- status ----------

func cmdStatus(args []string) error {
	fs := newFlagSet("status")
	dataDir := fs.String("data-dir", config.DefaultDataDir(), "پوشه داده")
	asJSON := fs.Bool("json", false, "خروجی JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := store.Open(*dataDir)
	if err != nil {
		return err
	}
	state := st.View()
	s := state.Settings
	running, stopped, other := 0, 0, 0
	for _, t := range state.Tunnels {
		switch t.Status {
		case model.StatusRunning:
			running++
		case model.StatusStopped, "":
			stopped++
		default:
			other++
		}
	}
	online := 0
	for _, n := range state.Nodes {
		if n.Online {
			online++
		}
	}
	if *asJSON {
		out := map[string]any{
			"version":     version.Version,
			"role":        s.Role,
			"initialized": s.AdminHash != "",
			"admin_user":  s.AdminUser,
			"public_ip":   s.PublicIP,
			"panel_url":   panelURL(s),
			"data_dir":    st.Dir(),
			"nodes":       len(state.Nodes),
			"online":      online,
			"tunnels":     len(state.Tunnels),
			"running":     running,
			"stopped":     stopped,
			"other":       other,
			"dry_run":     s.DryRun,
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	}
	fmt.Printf("%s %s\n", version.ProductName, version.Version)
	fmt.Printf("نقش: %s | راه‌اندازی‌شده: %s | حالت آزمایشی: %s\n", s.Role, yesNo(s.AdminHash != ""), yesNo(s.DryRun))
	fmt.Printf("پوشه داده: %s\n", st.Dir())
	if s.Role == model.RoleHub {
		fmt.Printf("آدرس پنل: %s\n", panelURL(s))
		fmt.Printf("مدیر: %s | آی‌پی عمومی: %s\n", firstNonEmpty(s.AdminUser, "—"), firstNonEmpty(s.PublicIP, "—"))
		fmt.Printf("سرورهای خارجی: %d (%d آنلاین)\n", len(state.Nodes), online)
		fmt.Printf("تونل‌ها: %d (فعال: %d، متوقف: %d، هشدار/خطا: %d)\n", len(state.Tunnels), running, stopped, other)
		for _, t := range state.Tunnels {
			fmt.Printf("  - %s [%s] روی %s:%d → %s (%s)\n", t.Name, t.Engine, firstNonEmpty(s.PublicIP, t.HubPublicIP, "?"), t.PublicPort, firstNonEmpty(t.TargetHost, "127.0.0.1")+":"+strconv.Itoa(t.TargetPort), t.Status)
		}
	} else {
		fmt.Printf("نود: %s (%s) | آی‌پی عمومی: %s\n", firstNonEmpty(s.NodeName, "—"), firstNonEmpty(s.NodeID, "—"), firstNonEmpty(s.PublicIP, "—"))
		fmt.Printf("شنود عامل: %s\n", firstNonEmpty(s.AgentListen, ":8443"))
		fmt.Printf("تونل‌های اعمال‌شده: %d (فعال: %d)\n", len(state.AppliedTunnels), runningApplied(state.AppliedTunnels))
	}
	return nil
}

func runningApplied(list []model.Tunnel) int {
	c := 0
	for _, t := range list {
		if t.Status == model.StatusRunning {
			c++
		}
	}
	return c
}

func panelURL(s model.Settings) string {
	if s.PanelPort == 0 {
		return ""
	}
	path := strings.Trim(s.PanelPath, "/")
	if path == "" {
		path = "panel"
	}
	return fmt.Sprintf("http://%s:%d/%s/", displayHost(s.PublicIP), s.PanelPort, path)
}

func yesNo(b bool) string {
	if b {
		return "بله"
	}
	return "خیر"
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// ---------- reset-password ----------

func cmdResetPassword(args []string) error {
	fs := newFlagSet("reset-password")
	dataDir := fs.String("data-dir", config.DefaultDataDir(), "پوشه داده")
	password := fs.String("password", "", "رمز عبور جدید (حداقل ۱۰ کاراکتر)")
	randomPass := fs.Bool("random-password", false, "ساخت رمز عبور تصادفی")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := store.Open(*dataDir)
	if err != nil {
		return err
	}
	cur := st.Settings()
	if cur.Role != model.RoleHub || cur.AdminHash == "" {
		return errors.New("این پوشه داده یک پنل راه‌اندازی‌شده نیست")
	}
	pass := *password
	if pass == "" && !*randomPass {
		pass = readPassword("رمز عبور جدید (حداقل ۱۰ کاراکتر): ")
	}
	if pass == "" || *randomPass {
		pass = auth.RandomPassword()
	}
	if len(pass) < 10 {
		return errors.New("رمز عبور جدید باید حداقل ۱۰ کاراکتر باشد")
	}
	hash, err := auth.HashPassword(pass)
	if err != nil {
		return err
	}
	if err := st.UpdateSettings(func(sp *model.Settings) error {
		sp.AdminHash = hash
		return nil
	}); err != nil {
		return err
	}
	st.Audit(model.AuditEntry{User: "cli", Action: "account.password.reset", Target: cur.AdminUser, Detail: "بازنشانی رمز عبور از خط فرمان"})
	fmt.Printf("رمز عبور مدیر «%s» تغییر کرد.\nنام کاربری: %s\nرمز عبور جدید: %s\n", cur.AdminUser, cur.AdminUser, pass)
	absDir := ensureAbs(*dataDir)
	credPath := filepath.Join(absDir, credentialsFile)
	_ = os.WriteFile(credPath, []byte(fmt.Sprintf("نام کاربری: %s\nرمز عبور: %s\nتغییر یافته در: %s\n", cur.AdminUser, pass, time.Now().UTC().Format(time.RFC3339))), 0o600)
	return nil
}

// ---------- show-panel-url ----------

func cmdShowURL(args []string) error {
	fs := newFlagSet("show-panel-url")
	dataDir := fs.String("data-dir", config.DefaultDataDir(), "پوشه داده")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := store.Open(*dataDir)
	if err != nil {
		return err
	}
	s := st.Settings()
	if s.Role != model.RoleHub {
		return errors.New("این پوشه داده مربوط به پنل مرکزی نیست")
	}
	base := panelURL(s)
	fmt.Println(base)
	if s.AdminHash == "" {
		fmt.Printf("پنل هنوز راه‌اندازی نشده است. آدرس راه‌اندازی اولیه: %ssetup\n", base)
		if code := strings.TrimSpace(readTrim(filepath.Join(st.Dir(), "setup-code.txt"))); code != "" {
			fmt.Printf("کد راه‌اندازی اولیه: %s\n", code)
		}
	}
	return nil
}

func readTrim(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}
