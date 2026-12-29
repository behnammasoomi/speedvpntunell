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
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", cmd)
		printUsage()
		os.Exit(2)
	}
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintln(os.Stderr, "error:", err.Error())
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Printf(`%s %s

Usage: %s <command> [options]

Commands:
  serve             run the central panel on the Iran server (hub)
  init              initialize the panel and create the admin account
  agent             run the tunnel agent on a foreign server (node)
  backup export     create an encrypted backup of the panel state
  backup import     restore a backup on the panel
  status            show a summary of the current state
  reset-password    change or reset the admin password
  show-panel-url    print the panel URL
  version           print the version

For the options of a command: %s <command> --help
`, version.ProductName, version.Version, version.BinaryName, version.BinaryName)
}

func printVersion() {
	fmt.Printf("%s %s (commit %s, built %s)\n", version.ProductName, version.Version, version.Commit, version.BuildTime)
	fmt.Printf("Repository: https://github.com/%s\n", version.RepoSlug)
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
	dataDir := fs.String("data-dir", config.DefaultDataDir(), "panel data directory")
	role := fs.String("role", model.RoleHub, "role (only hub is supported; use the agent command for foreign servers)")
	panelPort := fs.Int("panel-port", 8080, "panel web port")
	panelPath := fs.String("panel-path", "panel", "panel URL path")
	listen := fs.String("listen", "0.0.0.0", "panel listen address")
	agentPort := fs.Int("agent-port", 8443, "default agent port on foreign servers")
	publicIP := fs.String("public-ip", "", "public IP of the Iran server")
	adminUser := fs.String("admin-user", "admin", "admin username")
	password := fs.String("password", "", "admin password (at least 10 characters)")
	randomPass := fs.Bool("random-password", false, "generate a strong random password")
	dryRun := fs.Bool("dry-run", false, "dry-run mode without applying real tunnels")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*role) != model.RoleHub {
		return errors.New("init only supports the hub role; for a foreign server run the agent command with --token and --node-id")
	}
	if err := validate.Port(*panelPort); err != nil {
		return errors.New("panel port must be between 1 and 65535")
	}
	if err := validate.Port(*agentPort); err != nil {
		return errors.New("agent port must be between 1 and 65535")
	}
	if *panelPort == *agentPort {
		return errors.New("panel port and agent port must be different")
	}
	if err := validate.PanelPath(strings.Trim(*panelPath, "/")); err != nil {
		return errors.New("panel path must be 4-64 characters using letters, digits, - or _")
	}
	*panelPath = strings.Trim(*panelPath, "/")
	if err := validate.IPv4(*listen); err != nil && *listen != "0.0.0.0" && *listen != "127.0.0.1" {
		return errors.New("panel listen address must be a valid IPv4 address")
	}
	ip := strings.TrimSpace(*publicIP)
	if ip != "" {
		if err := validate.IPv4(ip); err != nil {
			return errors.New("the public IP of the Iran server must be a valid IPv4 address")
		}
	}
	user := strings.TrimSpace(*adminUser)
	if !userRe.MatchString(user) {
		return errors.New("username must be 3-32 characters using letters, digits, dot, dash or underscore")
	}

	st, err := store.Open(*dataDir)
	if err != nil {
		return err
	}
	cur := st.Settings()
	if cur.AdminHash != "" {
		return errors.New("the panel is already initialized; use reset-password to change the password")
	}

	pass := *password
	generated := false
	if pass == "" || *randomPass {
		pass = auth.RandomPassword()
		generated = true
	}
	if len(pass) < 10 {
		return errors.New("the admin password must be at least 10 characters long")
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
	creds := fmt.Sprintf(`%s %s - initial credentials
Panel URL: %s
Username: %s
Password: %s
Data directory: %s
Created at: %s

Note: change the password from the Account page after the first login, and delete or protect this file.
`, version.ProductName, version.Version, url, user, pass, absDir, now.Format(time.RFC3339))
	credPath := filepath.Join(absDir, credentialsFile)
	if err := os.WriteFile(credPath, []byte(creds), 0o600); err != nil {
		return fmt.Errorf("saving the credentials file failed: %w", err)
	}
	if generated {
		fmt.Printf("A random password was generated and saved to %s.\n\n", credPath)
	}
	fmt.Print(creds)
	fmt.Printf("\nNext step: start the panel service:\n  sudo %s serve --data-dir %s\n", version.BinaryName, *dataDir)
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
	dataDir := fs.String("data-dir", config.DefaultDataDir(), "panel data directory")
	listen := fs.String("listen", "", "override the panel listen address (for example 127.0.0.1:8080)")
	dryRun := fs.Bool("dry-run", false, "dry-run mode without applying real tunnels")
	tlsCert := fs.String("tls-cert", "", "TLS certificate file for serving HTTPS (optional)")
	tlsKey := fs.String("tls-key", "", "TLS key file (optional)")
	noAutoStart := fs.Bool("no-autostart", false, "do not auto-start tunnels on startup")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if (*tlsCert == "") != (*tlsKey == "") {
		return errors.New("HTTPS requires both --tls-cert and --tls-key")
	}

	st, err := store.Open(*dataDir)
	if err != nil {
		return err
	}
	cur := st.Settings()
	if cur.Role == model.RoleNode {
		return errors.New("this data directory belongs to a foreign node; use the serve command on the Iran server")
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
		return fmt.Errorf("listening on %s failed: %w", addr, err)
	}
	if *tlsCert != "" {
		cert, err := tls.LoadX509KeyPair(*tlsCert, *tlsKey)
		if err != nil {
			_ = ln.Close()
			return fmt.Errorf("loading the TLS certificate failed: %w", err)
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
	baseURL := fmt.Sprintf("%s://%s:%d%s/", scheme, host, settings.PanelPort, srv.Base())
	log.Printf("%s %s is running", version.ProductName, version.Version)
	log.Printf("Panel URL: %s (listening on %s)", baseURL, ln.Addr().String())
	if !srvInitialized(st) {
		log.Printf("The panel is not initialized yet. Initial setup code: %s", srv.SetupCode())
		log.Printf("Create the admin account with the init command or open %ssetup (the code is also in %s).",
			baseURL, filepath.Join(st.Dir(), "setup-code.txt"))
	} else {
		log.Printf("Admin username: %s (panel port: %d, path: %s)", settings.AdminUser, settings.PanelPort, srv.Base())
	}
	if srv.IsDry() {
		log.Printf("Dry-run mode is enabled: GRE/FRP/Backhaul/Xray commands are not executed for real.")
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
		log.Printf("Stopping the panel...")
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
	dataDir := fs.String("data-dir", config.DefaultDataDir(), "agent data directory")
	listen := fs.String("listen", "", "agent listen address (default :8443)")
	token := fs.String("token", "", "agent token (provided by the central panel)")
	nodeID := fs.String("node-id", "", "node id (provided by the central panel)")
	nodeName := fs.String("node-name", "", "display name of the node")
	publicIP := fs.String("public-ip", "", "public IP of the foreign server")
	hubURL := fs.String("hub-url", "", "central panel URL used for reachability checks")
	dryRun := fs.Bool("dry-run", false, "dry-run mode without applying real tunnels")
	saveOnly := fs.Bool("save-only", false, "only save the agent settings and exit (used by the installer)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ip := strings.TrimSpace(*publicIP)
	if ip != "" {
		if err := validate.IPv4(ip); err != nil {
			return errors.New("the public IP of the foreign server must be a valid IPv4 address")
		}
	}
	if *hubURL != "" {
		if err := validate.URL(*hubURL); err != nil {
			return errors.New("the central panel URL (--hub-url) must start with http:// or https://")
		}
	}

	st, err := store.Open(*dataDir)
	if err != nil {
		return err
	}
	cur := st.Settings()
	if cur.Role == model.RoleHub {
		return errors.New("this data directory belongs to the central panel (hub); use a separate data directory for the foreign server (default /etc/speedvpntunell)")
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
		return errors.New("an agent token is required (--token); copy it from the Foreign Servers section of the panel")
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
		return fmt.Errorf("invalid agent listen address (%s): %w", effectiveListen, err)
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
		// Keep this line free of user-provided (possibly non-Latin) names so the
		// installer output remains plain left-to-right English.
		fmt.Printf("Agent settings saved: node %s on %s (public IP %s, data dir %s)\n",
			settings.NodeID, settings.AgentListen, firstNonEmpty(settings.PublicIP, "-"), ensureAbs(*dataDir))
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
		return fmt.Errorf("creating the agent TLS certificate failed: %w", err)
	}
	ln, err := net.Listen("tcp", effectiveListen)
	if err != nil {
		return fmt.Errorf("agent listener on %s failed: %w", effectiveListen, err)
	}
	tlsLn := tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Printf("%s agent %s is running (node %s / %s)", version.ProductName, version.Version, settings.NodeName, settings.NodeID)
	log.Printf("Listening with TLS on https://%s (agent token authentication enabled)", tlsLn.Addr().String())
	if settings.PublicIP == "" {
		log.Printf("Warning: --public-ip is not set; set it to build GRE tunnels.")
	}
	if dry {
		log.Printf("Dry-run mode is enabled for the agent.")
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
		log.Printf("Stopping the agent...")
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
		return errors.New("usage: backup export|import [options]")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "export":
		fs := newFlagSet("backup export")
		dataDir := fs.String("data-dir", config.DefaultDataDir(), "data directory")
		out := fs.String("out", "", "output backup file path")
		password := fs.String("password", "", "backup password (at least 10 characters)")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if strings.TrimSpace(*out) == "" {
			return errors.New("specify the output file path (--out)")
		}
		pass := *password
		if pass == "" {
			pass = readPassword("Backup password: ")
		}
		if len(pass) < 10 {
			return errors.New("the backup password must be at least 10 characters long")
		}
		st, err := store.Open(*dataDir)
		if err != nil {
			return err
		}
		state := st.View()
		if state.Settings.AdminHash == "" {
			return errors.New("the panel is not initialized yet")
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
		fmt.Printf("Encrypted backup created: %s (%d bytes, %d nodes, %d tunnels)\n", *out, len(data), len(state.Nodes), len(state.Tunnels))
		return nil
	case "import":
		fs := newFlagSet("backup import")
		dataDir := fs.String("data-dir", config.DefaultDataDir(), "data directory")
		in := fs.String("in", "", "backup file path")
		password := fs.String("password", "", "backup password")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if strings.TrimSpace(*in) == "" {
			return errors.New("specify the input file path (--in)")
		}
		pass := *password
		if pass == "" {
			pass = readPassword("Backup password: ")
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
			return errors.New("this backup belongs to a foreign node and cannot be restored on the panel")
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
				return fmt.Errorf("saving the safety backup before restore failed: %w", err)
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
		fmt.Printf("Backup restored: %d nodes, %d tunnels\n", len(after.Nodes), len(after.Tunnels))
		fmt.Printf("Safety backup of the previous state: %s\n", pre)
		fmt.Println("If the panel service is running, restart it to load the restored state.")
		return nil
	default:
		return fmt.Errorf("unknown backup subcommand: %s", sub)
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
	dataDir := fs.String("data-dir", config.DefaultDataDir(), "data directory")
	asJSON := fs.Bool("json", false, "JSON output")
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
	fmt.Printf("Role: %s | Initialized: %s | Dry-run: %s\n", s.Role, yesNo(s.AdminHash != ""), yesNo(s.DryRun))
	fmt.Printf("Data directory: %s\n", st.Dir())
	if s.Role == model.RoleHub {
		fmt.Printf("Panel URL: %s\n", panelURL(s))
		fmt.Printf("Admin: %s | Public IP: %s\n", firstNonEmpty(s.AdminUser, "-"), firstNonEmpty(s.PublicIP, "-"))
		fmt.Printf("Foreign servers: %d (%d online)\n", len(state.Nodes), online)
		fmt.Printf("Tunnels: %d (running: %d, stopped: %d, warning/error: %d)\n", len(state.Tunnels), running, stopped, other)
		for _, t := range state.Tunnels {
			fmt.Printf("  - %s [%s] on %s:%d -> %s (%s)\n", t.Name, t.Engine, firstNonEmpty(s.PublicIP, t.HubPublicIP, "?"), t.PublicPort, firstNonEmpty(t.TargetHost, "127.0.0.1")+":"+strconv.Itoa(t.TargetPort), t.Status)
		}
	} else {
		fmt.Printf("Node: %s (%s) | Public IP: %s\n", firstNonEmpty(s.NodeName, "-"), firstNonEmpty(s.NodeID, "-"), firstNonEmpty(s.PublicIP, "-"))
		fmt.Printf("Agent listener: %s\n", firstNonEmpty(s.AgentListen, ":8443"))
		fmt.Printf("Applied tunnels: %d (active: %d)\n", len(state.AppliedTunnels), runningApplied(state.AppliedTunnels))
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
		return "yes"
	}
	return "no"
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
	dataDir := fs.String("data-dir", config.DefaultDataDir(), "data directory")
	password := fs.String("password", "", "new password (at least 10 characters)")
	randomPass := fs.Bool("random-password", false, "generate a random password")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := store.Open(*dataDir)
	if err != nil {
		return err
	}
	cur := st.Settings()
	if cur.Role != model.RoleHub || cur.AdminHash == "" {
		return errors.New("this data directory is not an initialized panel")
	}
	pass := *password
	if pass == "" && !*randomPass {
		pass = readPassword("New password (at least 10 characters): ")
	}
	if pass == "" || *randomPass {
		pass = auth.RandomPassword()
	}
	if len(pass) < 10 {
		return errors.New("the new password must be at least 10 characters long")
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
	st.Audit(model.AuditEntry{User: "cli", Action: "account.password.reset", Target: cur.AdminUser, Detail: "password reset from the command line"})
	fmt.Printf("The admin password for %q was changed.\nUsername: %s\nNew password: %s\n", cur.AdminUser, cur.AdminUser, pass)
	absDir := ensureAbs(*dataDir)
	credPath := filepath.Join(absDir, credentialsFile)
	_ = os.WriteFile(credPath, []byte(fmt.Sprintf("Username: %s\nPassword: %s\nChanged at: %s\n", cur.AdminUser, pass, time.Now().UTC().Format(time.RFC3339))), 0o600)
	return nil
}

// ---------- show-panel-url ----------

func cmdShowURL(args []string) error {
	fs := newFlagSet("show-panel-url")
	dataDir := fs.String("data-dir", config.DefaultDataDir(), "data directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := store.Open(*dataDir)
	if err != nil {
		return err
	}
	s := st.Settings()
	if s.Role != model.RoleHub {
		return errors.New("this data directory does not belong to the central panel")
	}
	base := panelURL(s)
	fmt.Println(base)
	if s.AdminHash == "" {
		fmt.Printf("The panel is not initialized yet. Initial setup URL: %ssetup\n", base)
		if code := strings.TrimSpace(readTrim(filepath.Join(st.Dir(), "setup-code.txt"))); code != "" {
			fmt.Printf("Initial setup code: %s\n", code)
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
