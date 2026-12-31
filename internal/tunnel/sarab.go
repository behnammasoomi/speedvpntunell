package tunnel

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/validate"
)

// SarabEngine is an independent, userspace multipath TCP relay. Each accepted
// user connection is carried over exactly one of the configured paths to the
// foreign node; new connections are rotated across all healthy paths and a
// failing path is skipped automatically. The node only accepts peers that prove
// knowledge of the tunnel secret (HMAC handshake), so the listener cannot be
// abused as an open relay.
type SarabEngine struct{}

const (
	sarabMagic        = "SVPSARAB"
	sarabVersion      = "speedvpn-sarab-v1"
	sarabNonceLen     = 16
	sarabMACLen       = sha256.Size
	sarabHandshakeSz  = len(sarabMagic) + sarabNonceLen + sarabMACLen
	sarabPathCooldown = 15 * time.Second
)

func (e *SarabEngine) Name() string { return string(model.EngineSarab) }

func (e *SarabEngine) Info(env Env) EngineInfo {
	return EngineInfo{
		Name:        string(model.EngineSarab),
		Label:       "Sarab (Multipath Relay)",
		Description: "تونل چندمسیره: هر اتصال کاربر از یکی از مسیرها به سرور خارج می‌رود و با خراب شدن یک مسیر، اتصال‌های جدید به مسیر سالم منتقل می‌شوند. بدون نیاز به GRE یا باینری جانبی؛ روی هر دو سرور توسط خود پنل اجرا می‌شود.",
		RequiresGRE: false,
		Binary:      "builtin",
		Protocols:   []string{"tcp"},
		Ready:       true,
		ReadyNote:   "در-process؛ مسیرها از تنظیمات تونل خوانده می‌شوند",
	}
}

// ParseSarabPaths parses a comma/whitespace separated list of host:port paths.
func ParseSarabPaths(raw string) ([]string, error) {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r' || r == '\t' || r == ' '
	})
	out := make([]string, 0, len(fields))
	seen := map[string]bool{}
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		host, portStr, err := net.SplitHostPort(f)
		if err != nil {
			return nil, fmt.Errorf("مسیر «%s» نامعتبر است؛ قالب درست host:port است", f)
		}
		if err := validate.Host(host); err != nil {
			return nil, fmt.Errorf("آدرس مسیر «%s» نامعتبر است", f)
		}
		port, err := strconv.Atoi(portStr)
		if err != nil || validate.Port(port) != nil {
			return nil, fmt.Errorf("پورت مسیر «%s» نامعتبر است", f)
		}
		norm := net.JoinHostPort(host, strconv.Itoa(port))
		if seen[norm] {
			continue
		}
		seen[norm] = true
		out = append(out, norm)
	}
	if len(out) > 16 {
		return nil, errors.New("حداکثر ۱۶ مسیر برای سراب مجاز است")
	}
	return out, nil
}

// SarabServicePort extracts the upstream service port on the foreign node.
func SarabServicePort(t model.Tunnel) int {
	return intFromAny(t.EngineConfig["service_port"])
}

// SarabServiceHost extracts the upstream service host on the foreign node.
func SarabServiceHost(t model.Tunnel) string {
	host := strings.TrimSpace(str(t.EngineConfig["service_host"]))
	if host == "" {
		host = strings.TrimSpace(t.TargetHost)
	}
	if host == "" {
		host = "127.0.0.1"
	}
	return host
}

// SarabPaths returns the configured paths, or the node's public address when
// no explicit path list was supplied.
func SarabPaths(t model.Tunnel) ([]string, error) {
	return ParseSarabPaths(str(t.EngineConfig["sarab_paths"]))
}

func intFromAny(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case string:
		i, _ := strconv.Atoi(strings.TrimSpace(n))
		return i
	}
	return 0
}

func (e *SarabEngine) Validate(t model.Tunnel) error {
	if normalizeProtocol(t.Protocol) != "tcp" {
		return errors.New("موتور سراب فقط از TCP پشتیبانی می‌کند")
	}
	if err := validate.Port(t.PublicPort); err != nil {
		return fmt.Errorf("پورت عمومی: %w", err)
	}
	if err := validate.Port(t.TargetPort); err != nil {
		return fmt.Errorf("پورت ورودی سراب روی سرور خارج: %w", err)
	}
	svc := SarabServicePort(t)
	if svc == 0 {
		return errors.New("پورت سرویس مقصد روی سرور خارج (service_port) را در تنظیمات سراب وارد کنید")
	}
	if err := validate.Port(svc); err != nil {
		return fmt.Errorf("پورت سرویس مقصد: %w", err)
	}
	if svc == t.TargetPort {
		return errors.New("پورت سرویس مقصد نباید با پورت ورودی سراب یکی باشد")
	}
	if err := validate.Host(SarabServiceHost(t)); err != nil {
		return errors.New("آدرس سرویس مقصد روی سرور خارج نامعتبر است")
	}
	if _, err := SarabPaths(t); err != nil {
		return err
	}
	return nil
}

func (e *SarabEngine) Apply(ctx context.Context, env Env, in ApplyInput) (string, error) {
	t := in.Tunnel
	if err := e.Validate(t); err != nil {
		return "", err
	}
	if strings.TrimSpace(t.Secret) == "" {
		return "", errors.New("کلید مشترک سراب خالی است؛ تونل را دوباره بسازید")
	}
	if _, err := safeFileID(t.ID); err != nil {
		return "", err
	}

	if env.Role == model.RoleNode {
		upstream := net.JoinHostPort(SarabServiceHost(t), strconv.Itoa(SarabServicePort(t)))
		listen := "0.0.0.0:" + strconv.Itoa(t.TargetPort)
		key := procKey(env, t.ID, "sarab-node")
		if err := env.Relays.EnsureFunc(key, listen, sarabNodeHandler(t.Secret, upstream)); err != nil {
			return "", err
		}
		return fmt.Sprintf("Sarab node listening on %s -> %s", listen, upstream), nil
	}

	paths, err := SarabPaths(t)
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		if err := validate.Host(in.NodePublicIP); err != nil {
			return "", errors.New("آی‌پی عمومی سرور خارج برای ساخت مسیر پیش‌فرض سراب نامعتبر است")
		}
		paths = []string{net.JoinHostPort(in.NodePublicIP, strconv.Itoa(t.TargetPort))}
	}
	picker := newSarabPathPicker(paths, sarabPathCooldown)
	key := procKey(env, t.ID, "sarab-hub")
	rememberSarabPicker(key, picker)
	listen := "0.0.0.0:" + strconv.Itoa(t.PublicPort)
	if err := env.Relays.EnsureFunc(key, listen, sarabHubHandler(t.Secret, picker)); err != nil {
		forgetSarabPicker(key)
		return "", err
	}
	return fmt.Sprintf("Sarab multipath relay listening on %s over %d path(s): %s", listen, len(paths), strings.Join(paths, ", ")), nil
}

func (e *SarabEngine) Stop(ctx context.Context, env Env, in ApplyInput) error {
	if env.Role == model.RoleNode {
		env.Relays.Stop(procKey(env, in.Tunnel.ID, "sarab-node"))
		return nil
	}
	key := procKey(env, in.Tunnel.ID, "sarab-hub")
	forgetSarabPicker(key)
	env.Relays.Stop(key)
	return nil
}

func (e *SarabEngine) Status(ctx context.Context, env Env, in ApplyInput) (Status, error) {
	t := in.Tunnel
	st := Status{CheckedAt: env.now().UTC()}
	if env.Role == model.RoleNode {
		key := procKey(env, t.ID, "sarab-node")
		if !env.Relays.Active(key) {
			st.State = model.StatusStopped
			st.Message = "Sarab node listener is not running"
			return st, nil
		}
		upstream := net.JoinHostPort(SarabServiceHost(t), strconv.Itoa(SarabServicePort(t)))
		st.Active, st.State = true, model.StatusRunning
		st.Message = "Sarab node listener up (" + strconv.Itoa(t.TargetPort) + " -> " + upstream + ")"
		if env.DryRun {
			return st, nil
		}
		if lat, err := dialLatency(upstream, 1500*time.Millisecond); err == nil {
			st.LatencyMS = lat
		} else {
			st.State = model.StatusDegraded
			st.Message = "Sarab node listener up; upstream service " + upstream + " is unreachable: " + err.Error()
		}
		return st, nil
	}

	key := procKey(env, t.ID, "sarab-hub")
	if !env.Relays.Active(key) {
		st.State = model.StatusStopped
		st.Message = "Sarab hub relay is not running"
		return st, nil
	}
	picker := lookupSarabPicker(key)
	paths := []string{}
	if picker != nil {
		paths = picker.all()
	}
	st.Active, st.State = true, model.StatusRunning
	st.Message = fmt.Sprintf("Sarab relay up over %d path(s)", len(paths))
	if env.DryRun || len(paths) == 0 {
		if env.DryRun {
			st.Message = "dry-run: " + st.Message
		}
		return st, nil
	}
	var lastErr error
	for _, addr := range picker.order() {
		lat, err := dialLatency(addr, 1800*time.Millisecond)
		if err == nil {
			st.LatencyMS = lat
			st.Message = fmt.Sprintf("Sarab relay up over %d path(s); probed %s", len(paths), addr)
			return st, nil
		}
		picker.markFailure(addr)
		lastErr = err
	}
	st.Active = false
	st.State = model.StatusDegraded
	st.Message = "هیچ مسیری از سراب در دسترس نیست: " + lastErr.Error()
	return st, nil
}

// ──────────────────────────────────────────────────────────────
// Path selection
// ──────────────────────────────────────────────────────────────

type sarabPathPicker struct {
	mu       sync.Mutex
	paths    []string
	failures map[string]time.Time
	next     int
	cooldown time.Duration
	now      func() time.Time
}

func newSarabPathPicker(paths []string, cooldown time.Duration) *sarabPathPicker {
	return &sarabPathPicker{
		paths:    append([]string(nil), paths...),
		failures: map[string]time.Time{},
		cooldown: cooldown,
		now:      time.Now,
	}
}

func (p *sarabPathPicker) all() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.paths...)
}

// order returns the paths rotated to start at the next path in line, with
// healthy paths first and cooling-down paths last. Every call advances the
// rotation so consecutive connections are spread across all paths.
func (p *sarabPathPicker) order() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := len(p.paths)
	if n == 0 {
		return nil
	}
	start := p.next % n
	p.next = (p.next + 1) % n
	now := p.now()
	healthy := make([]string, 0, n)
	cooling := make([]string, 0, n)
	for i := 0; i < n; i++ {
		addr := p.paths[(start+i)%n]
		if t, bad := p.failures[addr]; bad && now.Sub(t) < p.cooldown {
			cooling = append(cooling, addr)
			continue
		}
		healthy = append(healthy, addr)
	}
	return append(healthy, cooling...)
}

func (p *sarabPathPicker) markFailure(addr string) {
	p.mu.Lock()
	p.failures[addr] = p.now()
	p.mu.Unlock()
}

func (p *sarabPathPicker) markSuccess(addr string) {
	p.mu.Lock()
	delete(p.failures, addr)
	p.mu.Unlock()
}

var (
	sarabPickersMu sync.Mutex
	sarabPickers   = map[string]*sarabPathPicker{}
)

func rememberSarabPicker(key string, p *sarabPathPicker) {
	sarabPickersMu.Lock()
	sarabPickers[key] = p
	sarabPickersMu.Unlock()
}

func lookupSarabPicker(key string) *sarabPathPicker {
	sarabPickersMu.Lock()
	defer sarabPickersMu.Unlock()
	return sarabPickers[key]
}

func forgetSarabPicker(key string) {
	sarabPickersMu.Lock()
	delete(sarabPickers, key)
	sarabPickersMu.Unlock()
}

// ──────────────────────────────────────────────────────────────
// Wire protocol
// ──────────────────────────────────────────────────────────────

func sarabMAC(secret string, nonce []byte) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(sarabMagic))
	mac.Write([]byte(sarabVersion))
	mac.Write(nonce)
	return mac.Sum(nil)
}

func sarabDialNode(ctx context.Context, addr, secret string) (net.Conn, error) {
	d := net.Dialer{Timeout: 8 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, sarabNonceLen)
	if _, err := rand.Read(nonce); err != nil {
		_ = conn.Close()
		return nil, err
	}
	frame := make([]byte, 0, sarabHandshakeSz)
	frame = append(frame, []byte(sarabMagic)...)
	frame = append(frame, nonce...)
	frame = append(frame, sarabMAC(secret, nonce)...)
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write(frame); err != nil {
		_ = conn.Close()
		return nil, err
	}
	ack := make([]byte, 1)
	if _, err := io.ReadFull(conn, ack); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("sarab handshake failed: %w", err)
	}
	if ack[0] != 0 {
		_ = conn.Close()
		return nil, errors.New("sarab node rejected the connection")
	}
	_ = conn.SetDeadline(time.Time{})
	return conn, nil
}

func sarabHubHandler(secret string, picker *sarabPathPicker) func(context.Context, net.Conn) {
	return func(ctx context.Context, client net.Conn) {
		defer client.Close()
		if tc, ok := client.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
		}
		var lastErr error
		for _, addr := range picker.order() {
			up, err := sarabDialNode(ctx, addr, secret)
			if err != nil {
				picker.markFailure(addr)
				lastErr = err
				continue
			}
			picker.markSuccess(addr)
			sarabSplice(client, up)
			_ = up.Close()
			return
		}
		_ = lastErr
	}
}

func sarabNodeHandler(secret, upstream string) func(context.Context, net.Conn) {
	return func(ctx context.Context, conn net.Conn) {
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(12 * time.Second))
		frame := make([]byte, sarabHandshakeSz)
		if _, err := io.ReadFull(conn, frame); err != nil {
			return
		}
		if string(frame[:len(sarabMagic)]) != sarabMagic {
			return
		}
		nonce := frame[len(sarabMagic) : len(sarabMagic)+sarabNonceLen]
		gotMAC := frame[len(sarabMagic)+sarabNonceLen:]
		if !hmac.Equal(gotMAC, sarabMAC(secret, nonce)) {
			return
		}
		d := net.Dialer{Timeout: 8 * time.Second}
		up, err := d.DialContext(ctx, "tcp", upstream)
		if err != nil {
			_, _ = conn.Write([]byte{1})
			return
		}
		defer up.Close()
		if _, err := conn.Write([]byte{0}); err != nil {
			return
		}
		_ = conn.SetDeadline(time.Time{})
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
		}
		if tc, ok := up.(*net.TCPConn); ok {
			_ = tc.SetNoDelay(true)
		}
		sarabSplice(conn, up)
	}
}

func sarabSplice(a, b net.Conn) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(b, a)
		if tc, ok := b.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(a, b)
		if tc, ok := a.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
	}()
	wg.Wait()
}
