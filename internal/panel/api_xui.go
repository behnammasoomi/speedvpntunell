package panel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/randutil"
	"speedvpntunell/internal/tunnel"
	"speedvpntunell/internal/validate"
	"speedvpntunell/internal/xui"
)

var (
	xuiClientEmailRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.@-]{0,63}$`)
	xuiWebPathRe     = regexp.MustCompile(`^[A-Za-z0-9_/-]{1,80}$`)
	xuiRemarkRe      = regexp.MustCompile(`^[^<>]{1,120}$`)
	xuiXrayVersionRe = regexp.MustCompile(`^[vV]?[0-9][0-9A-Za-z._-]{0,31}$`)
)

type xuiSettingsInput struct {
	URL           string `json:"url"`
	Username      string `json:"username"`
	Password      string `json:"password"`
	WebBasePath   string `json:"web_base_path"`
	Enabled       *bool  `json:"enabled"`
	AutoCreate    *bool  `json:"auto_create"`
	InboundID     *int64 `json:"inbound_id"`
	Protocol      string `json:"protocol"`
	Domain        string `json:"domain"`
	ClearPassword bool   `json:"clear_password"`
}

func redactXUISettings(st model.XUISettings) map[string]any {
	hasPass := st.Password != ""
	return map[string]any{
		"url":           st.URL,
		"username":      st.Username,
		"web_base_path": st.WebBasePath,
		"enabled":       st.Enabled,
		"auto_create":   st.AutoCreate,
		"inbound_id":    st.InboundID,
		"protocol":      st.Protocol,
		"domain":        st.Domain,
		"has_password":  hasPass,
	}
}

func normalizeXUIWebPath(raw string) (string, error) {
	p := strings.Trim(strings.TrimSpace(raw), "/")
	if p == "" {
		return "", nil
	}
	if strings.Contains(p, "..") || !xuiWebPathRe.MatchString(p) {
		return "", errors.New("مسیر پنل x-ui / 3x-ui نامعتبر است؛ فقط حروف انگلیسی، عدد، - _ / مجاز است (مثلاً xui یا secret)")
	}
	return p, nil
}

func normalizeXUIBaseURL(raw string) (string, error) {
	u := strings.TrimRight(strings.TrimSpace(raw), "/")
	if err := validate.URL(u); err != nil {
		return "", errors.New("آدرس پنل x-ui / 3x-ui باید با http:// یا https:// شروع شود")
	}
	return u, nil
}

func (s *Server) applyXUISettingsInput(cur model.XUISettings, in xuiSettingsInput) (model.XUISettings, error) {
	out := cur
	if strings.TrimSpace(in.URL) != "" || out.URL == "" {
		u, err := normalizeXUIBaseURL(in.URL)
		if err != nil {
			if out.URL == "" && in.URL == "" {
				return out, nil
			}
			return out, err
		}
		out.URL = u
	}
	if in.Username != "" || out.Username == "" {
		out.Username = strings.TrimSpace(in.Username)
		if len(out.Username) > 80 || !validShortText(out.Username, 80) {
			return out, errors.New("نام کاربری x-ui / 3x-ui نامعتبر است")
		}
	}
	if in.Password != "" {
		out.Password = in.Password
	}
	if in.ClearPassword {
		out.Password = ""
	}
	if strings.TrimSpace(in.WebBasePath) != "" {
		p, err := normalizeXUIWebPath(in.WebBasePath)
		if err != nil {
			return out, err
		}
		out.WebBasePath = p
	}
	if out.WebBasePath == "" {
		// normalize stored value as well (older settings may have slashes)
		if p, err := normalizeXUIWebPath(cur.WebBasePath); err == nil {
			out.WebBasePath = p
		}
	}
	if in.Enabled != nil {
		out.Enabled = *in.Enabled
	}
	if in.AutoCreate != nil {
		out.AutoCreate = *in.AutoCreate
	} else if out.Enabled && !cur.Enabled && out.URL != "" && out.Username != "" && out.Password != "" {
		// Enabling a working panel defaults auto-create to on; an operator can
		// still switch it off explicitly with auto_create=false.
		out.AutoCreate = true
	}
	if in.InboundID != nil {
		if *in.InboundID < 0 {
			return out, errors.New("شناسه اینباند x-ui / 3x-ui نامعتبر است")
		}
		out.InboundID = *in.InboundID
	}
	if in.Protocol != "" || out.Protocol == "" {
		p := strings.ToLower(strings.TrimSpace(in.Protocol))
		if p == "" {
			p = "vless"
		}
		if p != "vless" {
			return out, errors.New("فقط پروتکل vless برای اینباند خودکار پشتیبانی می‌شود")
		}
		out.Protocol = p
	}
	if in.Domain != "" {
		d := strings.ToLower(strings.TrimSpace(in.Domain))
		if d != "" {
			if err := validate.Host(d); err != nil {
				return out, errors.New("دامنه/هاست XHTTP نامعتبر است")
			}
		}
		out.Domain = d
	}
	if len(out.Password) > 400 {
		return out, errors.New("رمز عبور x-ui / 3x-ui بیش از حد طولانی است")
	}
	if out.Enabled {
		if out.URL == "" || out.Username == "" || out.Password == "" {
			return out, errors.New("برای فعال‌سازی اتصال، آدرس پنل، نام کاربری و رمز عبور x-ui / 3x-ui لازم است")
		}
	}
	return out, nil
}

func (s *Server) handleXUISettingsGet(w http.ResponseWriter, r *http.Request) {
	st := s.store.Settings().XUI
	writeOK(w, map[string]any{"settings": redactXUISettings(st)})
}

func (s *Server) handleXUISettingsUpdate(w http.ResponseWriter, r *http.Request) {
	var in xuiSettingsInput
	if err := decodeJSON(r, &in, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	cur := s.store.Settings().XUI
	next, err := s.applyXUISettingsInput(cur, in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.UpdateSettings(func(sp *model.Settings) error {
		sp.XUI = next
		return nil
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "ذخیره تنظیمات x-ui / 3x-ui ناموفق بود")
		return
	}
	s.audit(r, sessionFrom(r).User, "xui.settings.update", "", "تنظیمات x-ui / 3x-ui ذخیره شد")
	writeOK(w, map[string]any{"ok": true, "settings": redactXUISettings(next)})
}

func xuiClientFor(st model.XUISettings) (*xui.Client, error) {
	if strings.TrimSpace(st.URL) == "" || strings.TrimSpace(st.Username) == "" || st.Password == "" {
		return nil, errors.New("تنظیمات اتصال به پنل x-ui / 3x-ui کامل نیست (آدرس، نام کاربری و رمز عبور)")
	}
	base := strings.TrimRight(strings.TrimSpace(st.URL), "/")
	webPath := strings.Trim(strings.TrimSpace(st.WebBasePath), "/")
	// If the operator pasted the complete panel URL including its secret path
	// and left web_base_path empty, split the path off automatically.
	if webPath == "" {
		if i := strings.Index(base, "://"); i >= 0 {
			rest := base[i+3:]
			if slash := strings.Index(rest, "/"); slash >= 0 {
				rawPath := strings.Trim(rest[slash:], "/")
				if rawPath != "" {
					p, err := normalizeXUIWebPath(rawPath)
					if err != nil {
						return nil, err
					}
					webPath = p
					base = base[:i+3+slash]
				}
			}
		}
	}
	return xui.NewClient(base, st.Username, st.Password, webPath)
}

func (s *Server) handleXUITest(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeOptionalJSON[xuiSettingsInput](r, 8<<10)
	if !ok {
		writeErr(w, http.StatusBadRequest, "ساختار JSON درخواست نامعتبر است")
		return
	}
	st := s.store.Settings().XUI
	// Allow testing unsaved credentials; blank password keeps the stored one.
	candidate, err := s.applyXUISettingsInput(st, in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if candidate.URL == "" {
		writeErr(w, http.StatusBadRequest, "ابتدا آدرس پنل x-ui / 3x-ui را وارد کنید")
		return
	}
	client, err := xuiClientFor(candidate)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := client.Login(ctx); err != nil {
		writeErr(w, http.StatusBadGateway, "اتصال به پنل x-ui / 3x-ui ناموفق بود: "+err.Error())
		return
	}
	inbounds, err := client.ListInbounds(ctx)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "ورود موفق بود اما دریافت اینباندها از پنل "+client.PanelName()+" ناموفق بود: "+err.Error())
		return
	}
	writeOK(w, map[string]any{
		"success":        true,
		"panel":          client.PanelName(),
		"message":        fmt.Sprintf("اتصال به پنل %s برقرار است (%d اینباند یافت شد)", client.PanelName(), len(inbounds)),
		"inbounds_count": len(inbounds),
	})
}

func (s *Server) xuiStoredClient() (*xui.Client, model.XUISettings, error) {
	st := s.store.Settings().XUI
	c, err := xuiClientFor(st)
	return c, st, err
}

func (s *Server) handleXUIInboundsList(w http.ResponseWriter, r *http.Request) {
	c, _, err := s.xuiStoredClient()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	inbounds, err := c.ListInbounds(ctx)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "دریافت اینباندهای x-ui / 3x-ui ناموفق بود: "+err.Error())
		return
	}
	if inbounds == nil {
		inbounds = []model.XUIInbound{}
	}
	writeOK(w, map[string]any{"inbounds": inbounds, "count": len(inbounds), "panel": c.PanelName()})
}

type xuiInboundBuildInput struct {
	Port       int    `json:"port"`
	Protocol   string `json:"protocol"`
	Remark     string `json:"remark"`
	Tag        string `json:"tag"`
	Email      string `json:"email"`
	UUID       string `json:"uuid"`
	Flow       string `json:"flow"`
	XHTTP      *bool  `json:"xhttp"`
	Path       string `json:"path"`
	Host       string `json:"host"`
	Mode       string `json:"mode"`
	SNI        string `json:"sni"`
	Dest       string `json:"dest"`
	PrivateKey string `json:"private_key"`
	PublicKey  string `json:"public_key"`
	ShortID    string `json:"short_id"`
	// TunnelID optionally seeds every field (keys, client, download leg and
	// Iran externalProxy) from an existing Xray tunnel.
	TunnelID            string `json:"tunnel_id"`
	DownloadAddr        string `json:"download_addr"`
	DownloadPort        int    `json:"download_port"`
	ExternalProxyDest   string `json:"external_proxy_dest"`
	ExternalProxyPort   int    `json:"external_proxy_port"`
	ExternalProxyRemark string `json:"external_proxy_remark"`
}

type xuiInboundInput struct {
	Port           int                   `json:"port"`
	Protocol       string                `json:"protocol"`
	Remark         string                `json:"remark"`
	Tag            string                `json:"tag"`
	Listen         string                `json:"listen"`
	Enable         *bool                 `json:"enable"`
	Settings       string                `json:"settings"`
	StreamSettings string                `json:"stream_settings"`
	Sniffing       string                `json:"sniffing"`
	Allocate       string                `json:"allocate"`
	Build          *xuiInboundBuildInput `json:"build"`
}

func validateXUIRemark(s string) error {
	s = strings.TrimSpace(s)
	if s == "" || !xuiRemarkRe.MatchString(s) {
		return errors.New("نام (Remark) اینباند نامعتبر است")
	}
	return nil
}

func (s *Server) handleXUIInboundCreate(w http.ResponseWriter, r *http.Request) {
	var in xuiInboundInput
	if err := decodeJSON(r, &in, 64<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	c, _, err := s.xuiStoredClient()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var inbound *model.XUIInbound
	built := in.Build
	if built == nil {
		built = &xuiInboundBuildInput{
			Port: in.Port, Protocol: in.Protocol, Remark: in.Remark, Tag: in.Tag,
		}
	}
	if built.Port == 0 {
		built.Port = in.Port
	}
	if built.Protocol == "" {
		built.Protocol = in.Protocol
	}
	if built.Remark == "" {
		built.Remark = in.Remark
	}
	if built.Tag == "" {
		built.Tag = in.Tag
	}
	hasRaw := strings.TrimSpace(in.Settings) != "" || strings.TrimSpace(in.StreamSettings) != ""
	if hasRaw {
		if err := validate.Port(built.Port); err != nil {
			writeErr(w, http.StatusBadRequest, "پورت اینباند باید بین ۱ تا ۶۵۵۳۵ باشد")
			return
		}
		if err := validateXUIRemark(built.Remark); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if strings.TrimSpace(in.Settings) == "" || strings.TrimSpace(in.StreamSettings) == "" {
			writeErr(w, http.StatusBadRequest, "برای ساخت دستی اینباند، هم settings و هم stream_settings لازم است")
			return
		}
		for label, raw := range map[string]string{"settings": in.Settings, "stream_settings": in.StreamSettings, "sniffing": in.Sniffing, "allocate": in.Allocate} {
			if strings.TrimSpace(raw) != "" && !json.Valid([]byte(raw)) {
				writeErr(w, http.StatusBadRequest, label+" باید JSON معتبر باشد")
				return
			}
		}
		proto := strings.ToLower(strings.TrimSpace(in.Protocol))
		if proto == "" {
			proto = "vless"
		}
		switch proto {
		case "vless", "vmess", "trojan":
		default:
			writeErr(w, http.StatusBadRequest, "پروتکل اینباند پشتیبانی نمی‌شود")
			return
		}
		listen := strings.TrimSpace(in.Listen)
		if listen == "" {
			listen = "0.0.0.0"
		}
		enabled := true
		if in.Enable != nil {
			enabled = *in.Enable
		}
		inbound = &model.XUIInbound{
			Port: built.Port, Protocol: proto, Tag: strings.TrimSpace(in.Tag), Listen: listen,
			Remark: strings.TrimSpace(in.Remark), Enable: enabled,
			Settings: in.Settings, StreamSettings: in.StreamSettings,
			Sniffing: firstNonEmptyStr(in.Sniffing, `{"enabled":true,"destOverride":["http","tls","quic"]}`),
			Allocate: firstNonEmptyStr(in.Allocate, `{"strategy":"always","refresh":5,"concurrency":3}`),
		}
	} else {
		ib, status, berr := s.buildXUIInbound(r.Context(), *built)
		if berr != nil {
			writeErr(w, status, berr.Error())
			return
		}
		inbound = ib
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	id, err := c.AddInbound(ctx, inbound)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "ساخت اینباند در پنل "+c.PanelName()+" ناموفق بود: "+err.Error())
		return
	}
	if id == 0 {
		if list, lerr := c.ListInbounds(ctx); lerr == nil {
			for i := range list {
				if (inbound.Remark != "" && list[i].Remark == inbound.Remark) || (inbound.Tag != "" && list[i].Tag == inbound.Tag) {
					id = list[i].ID
					break
				}
			}
		}
	}
	s.audit(r, sessionFrom(r).User, "xui.inbound.create", strconv.FormatInt(id, 10), inbound.Remark)
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "id": id})
}

// buildXUIInbound fills every missing VLESS+REALITY field automatically
// (SNI, dest, keys, short ID, UUID, client email, XHTTP path/mode, download
// leg and Iran externalProxy) and builds the inbound. When TunnelID is set,
// missing values are seeded from that Xray tunnel without ever returning or
// exposing its private key to the browser.
func (s *Server) buildXUIInbound(reqCtx context.Context, in xuiInboundBuildInput) (*model.XUIInbound, int, error) {
	settings := s.store.Settings().XUI
	var base xui.InboundSpec
	hasBase := false
	if tid := strings.TrimSpace(in.TunnelID); tid != "" {
		t, ok := s.store.Tunnel(tid)
		if !ok || t.Engine != model.EngineXray {
			return nil, http.StatusBadRequest, errors.New("تونل Xray انتخاب‌شده یافت نشد")
		}
		nodeIP, hubIP := s.xuiNetworkForTunnel(t)
		sp, err := xuiSpecForTunnel(t, settings, 0, false, "", nodeIP, hubIP)
		if err != nil {
			return nil, http.StatusBadRequest, err
		}
		base, hasBase = sp, true
	}
	pick := func(v, b string) string {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
		if hasBase {
			return strings.TrimSpace(b)
		}
		return ""
	}
	proto := strings.ToLower(strings.TrimSpace(in.Protocol))
	if proto == "" {
		proto = "vless"
	}
	if proto != "vless" {
		return nil, http.StatusBadRequest, errors.New("ساخت خودکار فقط برای VLESS + REALITY پشتیبانی می‌شود")
	}
	port := in.Port
	if port == 0 && hasBase {
		port = base.Port
	}
	if err := validate.Port(port); err != nil {
		return nil, http.StatusBadRequest, errors.New("پورت اینباند باید بین ۱ تا ۶۵۵۳۵ باشد")
	}
	remark := pick(in.Remark, base.Remark)
	if remark == "" {
		remark = xui.DefaultInboundRemark
		// Best effort: avoid colliding with existing panel remarks the same
		// way auto-created tunnel inbounds do (SpeedvpnNew, SpeedvpnNew2, ...).
		if client, cerr := xuiClientFor(settings); cerr == nil {
			ctx, cancel := context.WithTimeout(reqCtx, 4*time.Second)
			if list, lerr := client.ListInbounds(ctx); lerr == nil {
				remark = nextFreshXUIRemark(remark, list)
			}
			cancel()
		}
	}
	if err := validateXUIRemark(remark); err != nil {
		return nil, http.StatusBadRequest, err
	}
	tag := pick(in.Tag, base.Tag)
	email := pick(in.Email, base.Email)
	if email == "" {
		email = "svp-" + randutil.Hex(6)
	}
	if !xuiClientEmailRe.MatchString(email) {
		return nil, http.StatusBadRequest, errors.New("ایمیل/شناسه کاربر اینباند نامعتبر است")
	}
	xhttp := false
	if hasBase {
		xhttp = base.XHTTP
	}
	if in.XHTTP != nil {
		xhttp = *in.XHTTP
	}
	flow := pick(in.Flow, base.Flow)
	if xhttp {
		flow = ""
	} else if flow == "" {
		flow = "xtls-rprx-vision"
	}
	if flow != "" && flow != "xtls-rprx-vision" {
		return nil, http.StatusBadRequest, errors.New("مقدار flow پشتیبانی نمی‌شود")
	}
	uuid := pick(in.UUID, base.ClientUUID)
	if uuid == "" {
		uuid = randutil.UUIDv4()
	}
	sni := strings.ToLower(pick(in.SNI, base.SNI))
	if sni == "" {
		sni = "www.cloudflare.com"
	}
	if err := validate.Host(sni); err != nil {
		return nil, http.StatusBadRequest, errors.New("دامنه SNI نامعتبر است")
	}
	dest := pick(in.Dest, base.Dest)
	if dest == "" {
		dest = sni + ":443"
	}
	priv := strings.TrimSpace(in.PrivateKey)
	if priv == "" && hasBase {
		priv = strings.TrimSpace(base.PrivateKey)
	}
	pub := ""
	if priv == "" {
		np, npub, kerr := tunnel.GenerateX25519KeyPair()
		if kerr != nil {
			return nil, http.StatusInternalServerError, errors.New("تولید کلیدهای Reality ناموفق بود")
		}
		priv, pub = np, npub
	} else if derived, derr := xui.PublicKeyFromPrivate(priv); derr == nil {
		pub = derived
	} else {
		// Legacy API callers may send an opaque private key placeholder; keep
		// accepting it and use the supplied/tunnel public key if there is one.
		pub = strings.TrimSpace(in.PublicKey)
		if pub == "" && hasBase && priv == strings.TrimSpace(base.PrivateKey) {
			pub = base.PublicKey
		}
	}
	shortID := strings.ToLower(pick(in.ShortID, base.ShortID))
	if shortID == "" {
		shortID = randutil.Hex(4)
	}
	if err := validate.Hex(shortID); err != nil || len(shortID) > 16 {
		return nil, http.StatusBadRequest, errors.New("short_id باید هگز با طول زوج (حداکثر ۱۶ رقم) باشد")
	}
	path := pick(in.Path, base.Path)
	if path == "" {
		path = xui.DefaultXHTTPPath
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if xhttp && !validXrayPath(path) {
		return nil, http.StatusBadRequest, errors.New("مسیر XHTTP نامعتبر است")
	}
	mode := strings.ToLower(pick(in.Mode, base.Mode))
	if mode == "" {
		mode = xui.DefaultXHTTPMode
	}
	switch mode {
	case "auto", "packet-up", "stream-up", "stream-one":
	default:
		return nil, http.StatusBadRequest, errors.New("حالت XHTTP نامعتبر است (auto، packet-up، stream-up یا stream-one)")
	}
	host := pick(in.Host, base.Host)
	dlAddr := pick(in.DownloadAddr, base.DownloadAddr)
	if dlAddr == "" && !hasBase {
		// No tunnel selected: the x-ui panel's own host is the foreign server.
		dlAddr = xuiPanelURLHost(settings.URL)
	}
	dlPort := in.DownloadPort
	if dlPort == 0 && hasBase {
		dlPort = base.DownloadPort
	}
	if dlAddr != "" {
		if dlPort == 0 {
			dlPort = port
		}
		if dlPort < 1 || dlPort > 65535 {
			return nil, http.StatusBadRequest, errors.New("پورت دانلود مستقیم نامعتبر است")
		}
		if mode == "stream-one" {
			return nil, http.StatusBadRequest, errors.New("حالت stream-one با دانلود مستقیم سازگار نیست؛ auto یا stream-up انتخاب کنید")
		}
	}
	epDest := pick(in.ExternalProxyDest, base.ExternalProxyDest)
	if epDest == "" {
		// The panel itself runs on the Iran hub, so its public IP is the
		// natural externalProxy endpoint for manually built inbounds.
		epDest = strings.TrimSpace(s.store.Settings().PublicIP)
	}
	epPort := in.ExternalProxyPort
	if epPort == 0 && hasBase {
		epPort = base.ExternalProxyPort
	}
	epRemark := pick(in.ExternalProxyRemark, base.ExternalProxyRemark)
	if epRemark == "" {
		epRemark = "Iran"
	}
	if epDest != "" {
		if err := validate.Host(epDest); err != nil {
			return nil, http.StatusBadRequest, errors.New("آدرس External Proxy (آی‌پی ایران) نامعتبر است")
		}
		if epPort == 0 {
			epPort = port
		}
		if epPort < 1 || epPort > 65535 {
			return nil, http.StatusBadRequest, errors.New("پورت External Proxy نامعتبر است")
		}
	}
	spec := xui.InboundSpec{
		Port: port, Protocol: "vless", Tag: tag, Remark: remark, Email: email, ClientUUID: uuid,
		Flow: flow, XHTTP: xhttp, Path: path, Host: host, Mode: mode,
		SNI: sni, Dest: dest, PrivateKey: priv, PublicKey: pub, ShortID: shortID,
	}
	if xhttp {
		spec.DownloadAddr = dlAddr
		spec.DownloadPort = dlPort
		spec.ExternalProxyDest = epDest
		spec.ExternalProxyPort = epPort
		spec.ExternalProxyRemark = epRemark
	}
	ib, berr := xui.BuildInbound(spec)
	if berr != nil {
		return nil, http.StatusBadRequest, berr
	}
	return ib, 0, nil
}

// xuiBuildDefaults is the auto-filled payload for the manual "build inbound"
// form so the operator never has to run `xray x25519` or type keys/paths.
type xuiBuildDefaults struct {
	Port                int    `json:"port"`
	Remark              string `json:"remark"`
	Tag                 string `json:"tag,omitempty"`
	Email               string `json:"email"`
	SNI                 string `json:"sni"`
	Dest                string `json:"dest"`
	ShortID             string `json:"short_id"`
	PublicKey           string `json:"public_key,omitempty"`
	XHTTP               bool   `json:"xhttp"`
	Path                string `json:"path"`
	Mode                string `json:"mode"`
	DownloadAddr        string `json:"download_addr,omitempty"`
	DownloadPort        int    `json:"download_port,omitempty"`
	ExternalProxyDest   string `json:"external_proxy_dest,omitempty"`
	ExternalProxyPort   int    `json:"external_proxy_port,omitempty"`
	ExternalProxyRemark string `json:"external_proxy_remark,omitempty"`
	TunnelID            string `json:"tunnel_id,omitempty"`
}

func nextFreshXUIRemark(base string, inbounds []model.XUIInbound) string {
	used := make(map[string]bool, len(inbounds))
	for _, inb := range inbounds {
		used[strings.TrimSpace(inb.Remark)] = true
	}
	if !used[base] {
		return base
	}
	for i := 2; i < 100000; i++ {
		cand := fmt.Sprintf("%s%d", base, i)
		if !used[cand] {
			return cand
		}
	}
	return base + randutil.Hex(4)
}

// handleXUIBuildDefaults returns generated values for the manual inbound
// builder (or, with ?tunnel_id=, every value of an existing Xray tunnel).
func (s *Server) handleXUIBuildDefaults(w http.ResponseWriter, r *http.Request) {
	settings := s.store.Settings().XUI
	if tid := strings.TrimSpace(r.URL.Query().Get("tunnel_id")); tid != "" {
		t, ok := s.store.Tunnel(tid)
		if !ok || t.Engine != model.EngineXray {
			writeErr(w, http.StatusBadRequest, "تونل Xray انتخاب‌شده یافت نشد")
			return
		}
		nodeIP, hubIP := s.xuiNetworkForTunnel(t)
		spec, err := xuiSpecForTunnel(t, settings, 0, false, "", nodeIP, hubIP)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		writeOK(w, xuiBuildDefaults{
			Port: spec.Port, Remark: spec.Remark, Tag: spec.Tag, Email: spec.Email,
			SNI: spec.SNI, Dest: spec.Dest, ShortID: spec.ShortID, PublicKey: spec.PublicKey,
			XHTTP: spec.XHTTP, Path: spec.Path, Mode: spec.Mode,
			DownloadAddr: spec.DownloadAddr, DownloadPort: spec.DownloadPort,
			ExternalProxyDest: spec.ExternalProxyDest, ExternalProxyPort: spec.ExternalProxyPort,
			ExternalProxyRemark: spec.ExternalProxyRemark, TunnelID: t.ID,
		})
		return
	}
	// Best-effort: inspect the panel's current inbounds so the suggested name
	// and port do not collide with existing entries.
	var inbounds []model.XUIInbound
	if client, err := xuiClientFor(settings); err == nil {
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		if list, lerr := client.ListInbounds(ctx); lerr == nil {
			inbounds = list
		}
		cancel()
	}
	usedPorts := make(map[int]bool, len(inbounds))
	for _, inb := range inbounds {
		if inb.Port > 0 {
			usedPorts[inb.Port] = true
		}
	}
	port := 10443
	for p := 10443; p < 10443+500; p++ {
		if !usedPorts[p] {
			port = p
			break
		}
	}
	sni := "www.cloudflare.com"
	out := xuiBuildDefaults{
		Port: port, Remark: nextFreshXUIRemark(xui.DefaultInboundRemark, inbounds),
		Tag: "speedvpn-" + randutil.Hex(6), Email: "svp-" + randutil.Hex(6),
		SNI: sni, Dest: sni + ":443", ShortID: randutil.Hex(4),
		XHTTP: true, Path: xui.DefaultXHTTPPath, Mode: xui.DefaultXHTTPMode,
	}
	// The x-ui / 3x-ui panel lives on the foreign server, so its URL host is
	// the best available direct-download address when no tunnel is selected.
	if dlAddr := xuiPanelURLHost(settings.URL); dlAddr != "" {
		out.DownloadAddr = dlAddr
		out.DownloadPort = port
	}
	if epDest := strings.TrimSpace(s.store.Settings().PublicIP); epDest != "" {
		out.ExternalProxyDest = epDest
		out.ExternalProxyPort = port
		out.ExternalProxyRemark = "Iran"
	}
	writeOK(w, out)
}

// xuiPanelURLHost returns the host of the panel URL (the foreign x-ui server)
// when it is usable as a direct-download address; loopback is skipped.
func xuiPanelURLHost(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	h := strings.Trim(strings.TrimSpace(u.Hostname()), "[]")
	if h == "" || strings.EqualFold(h, "localhost") {
		return ""
	}
	if ip := net.ParseIP(h); ip != nil && (ip.IsLoopback() || ip.IsUnspecified()) {
		return ""
	}
	return h
}

func (s *Server) handleXUIInboundDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := xui.ParseInboundID(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "شناسه اینباند نامعتبر است")
		return
	}
	c, _, err := s.xuiStoredClient()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := c.DeleteInbound(ctx, id); err != nil {
		writeErr(w, http.StatusBadGateway, "حذف اینباند از پنل "+c.PanelName()+" ناموفق بود: "+err.Error())
		return
	}
	s.audit(r, sessionFrom(r).User, "xui.inbound.delete", strconv.FormatInt(id, 10), "")
	writeOK(w, map[string]any{"ok": true})
}

type xuiClientInput struct {
	ID         string `json:"id"`
	Email      string `json:"email"`
	Flow       string `json:"flow"`
	TotalGB    int64  `json:"total_gb"`
	ExpiryTime int64  `json:"expiry_time"`
	SubID      string `json:"sub_id"`
	Enable     *bool  `json:"enable"`
}

func (s *Server) handleXUIClientAdd(w http.ResponseWriter, r *http.Request) {
	inboundID, ok := xui.ParseInboundID(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "شناسه اینباند نامعتبر است")
		return
	}
	var in xuiClientInput
	if err := decodeJSON(r, &in, 16<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	email := strings.TrimSpace(in.Email)
	if !xuiClientEmailRe.MatchString(email) {
		writeErr(w, http.StatusBadRequest, "ایمیل/شناسه کاربر نامعتبر است (فقط حروف انگلیسی، عدد و . _ @ -)")
		return
	}
	flow := strings.TrimSpace(in.Flow)
	if flow != "" && flow != "xtls-rprx-vision" {
		writeErr(w, http.StatusBadRequest, "مقدار flow پشتیبانی نمی‌شود")
		return
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = randutil.UUIDv4()
	}
	if !xui.ParseClientID(id) {
		writeErr(w, http.StatusBadRequest, "شناسه کاربر (UUID) نامعتبر است")
		return
	}
	subID := strings.TrimSpace(in.SubID)
	if subID == "" {
		subID = "svp" + randutil.Hex(8)
	}
	if !xui.ParseClientID(subID) {
		writeErr(w, http.StatusBadRequest, "شناسه سابسکریپشن نامعتبر است")
		return
	}
	enabled := true
	if in.Enable != nil {
		enabled = *in.Enable
	}
	client := &model.XUIClient{
		ID: id, Email: email, Enable: enabled, Flow: flow, SubID: subID,
		TotalGB: in.TotalGB, ExpiryTime: in.ExpiryTime,
	}
	c, _, err := s.xuiStoredClient()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := c.AddClient(ctx, inboundID, client); err != nil {
		writeErr(w, http.StatusBadGateway, "افزودن کاربر به اینباند ناموفق بود: "+err.Error())
		return
	}
	s.audit(r, sessionFrom(r).User, "xui.client.add", strconv.FormatInt(inboundID, 10), email)
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "client": map[string]any{"id": id, "email": email, "flow": flow, "sub_id": subID}})
}

func (s *Server) handleXUIClientDelete(w http.ResponseWriter, r *http.Request) {
	inboundID, ok := xui.ParseInboundID(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusBadRequest, "شناسه اینباند نامعتبر است")
		return
	}
	clientID := r.PathValue("clientId")
	if !xui.ParseClientID(clientID) {
		writeErr(w, http.StatusBadRequest, "شناسه کاربر نامعتبر است")
		return
	}
	c, _, err := s.xuiStoredClient()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := c.DeleteClient(ctx, inboundID, clientID); err != nil {
		writeErr(w, http.StatusBadGateway, "حذف کاربر از اینباند ناموفق بود: "+err.Error())
		return
	}
	s.audit(r, sessionFrom(r).User, "xui.client.delete", strconv.FormatInt(inboundID, 10), clientID)
	writeOK(w, map[string]any{"ok": true})
}

// xuiTunnelResult reports the outcome of ensuring a tunnel's panel inbound.
type xuiTunnelResult struct {
	Managed     bool   `json:"managed"`
	Panel       string `json:"panel,omitempty"`
	InboundID   int64  `json:"inbound_id,omitempty"`
	InboundPort int    `json:"inbound_port,omitempty"`
	Remark      string `json:"remark,omitempty"`
	Tag         string `json:"tag,omitempty"`
	Domain      string `json:"domain,omitempty"`
	Created     bool   `json:"created"`
	Updated     bool   `json:"updated"`
	ClientAdded bool   `json:"client_added"`
	Message     string `json:"message"`
}

// xuiPanelHostname returns the panel URL hostname when it is a real domain
// name (not an IP address), so it can be used as the XHTTP host automatically.
func xuiPanelHostname(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return ""
	}
	h := strings.ToLower(strings.Trim(strings.TrimSpace(u.Hostname()), "[]"))
	if h == "" || h == "localhost" || net.ParseIP(h) != nil {
		return ""
	}
	return h
}

// xuiInboundHost extracts the XHTTP host (or REALITY serverName) currently
// configured on a panel inbound owned by a tunnel.
func xuiInboundHost(inb *model.XUIInbound) string {
	if inb == nil || strings.TrimSpace(inb.StreamSettings) == "" {
		return ""
	}
	var stream map[string]any
	if err := json.Unmarshal([]byte(inb.StreamSettings), &stream); err != nil {
		return ""
	}
	if xs, ok := stream["xhttpSettings"].(map[string]any); ok {
		if h := strings.ToLower(strings.TrimSpace(strVal(xs["host"]))); h != "" {
			return h
		}
	}
	if rs, ok := stream["realitySettings"].(map[string]any); ok {
		for _, key := range []string{"serverNames"} {
			if sns, ok := rs[key].([]any); ok {
				for _, s := range sns {
					if h := strings.ToLower(strings.TrimSpace(strVal(s))); h != "" {
						return h
					}
				}
			}
		}
		if st, ok := rs["settings"].(map[string]any); ok {
			if sns, ok := st["serverNames"].([]any); ok {
				for _, s := range sns {
					if h := strings.ToLower(strings.TrimSpace(strVal(s))); h != "" {
						return h
					}
				}
			}
		}
	}
	return ""
}

// xuiNetworkForTunnel resolves the foreign node public IP (direct download
// endpoint) and the Iran hub public IP (externalProxy endpoint) for a tunnel.
func (s *Server) xuiNetworkForTunnel(t model.Tunnel) (nodePublicIP, hubPublicIP string) {
	if node, ok := s.store.Node(t.NodeID); ok {
		nodePublicIP = strings.TrimSpace(node.PublicIP)
	}
	hubPublicIP = strings.TrimSpace(s.store.Settings().PublicIP)
	if hubPublicIP == "" {
		hubPublicIP = strings.TrimSpace(t.HubPublicIP)
	}
	return nodePublicIP, hubPublicIP
}

// xuiSpecForTunnel builds the InboundSpec for a tunnel. Missing Xray keys are
// filled from engine defaults first so legacy tunnels can still be created in
// the panel. The host (XHTTP host / auto domain) is resolved in this order:
// explicit settings.Domain, the owned inbound's current host, the panel URL
// hostname (when it is not an IP), and finally the tunnel SNI.
func xuiSpecForTunnel(t model.Tunnel, settings model.XUISettings, preferred int64, owned bool, ownedHost, nodePublicIP, hubPublicIP string) (xui.InboundSpec, error) {
	tunnel.EnsureEngineDefaults(&t)
	cfg := t.EngineConfig
	if cfg == nil {
		cfg = map[string]any{}
	}
	uuid := strings.TrimSpace(strVal(cfg["uuid"]))
	privateKey := strings.TrimSpace(strVal(cfg["private_key"]))
	shortID := strings.TrimSpace(strVal(cfg["short_id"]))
	sni := strings.TrimSpace(strVal(cfg["server_name"]))
	if uuid == "" || privateKey == "" || shortID == "" || sni == "" {
		return xui.InboundSpec{}, errors.New("کلیدهای Xray تونل کامل نیستند؛ تونل را دوباره ذخیره کنید")
	}
	direct := tunnel.DirectDownload(t)
	isXHTTP := tunnel.XrayXHTTPTransport(t)
	flow := strings.TrimSpace(strVal(cfg["flow"]))
	if isXHTTP {
		flow = ""
	}
	path := strings.TrimSpace(strVal(cfg["path"]))
	if path == "" {
		path = xui.DefaultXHTTPPath
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	dest := strings.TrimSpace(strVal(cfg["dest"]))
	if dest == "" {
		dest = sni + ":443"
	}
	host := strings.ToLower(strings.TrimSpace(settings.Domain))
	if host == "" {
		host = strings.ToLower(strings.TrimSpace(ownedHost))
	}
	if host == "" {
		host = xuiPanelHostname(settings.URL)
	}
	if host == "" {
		host = sni
	}
	if preferred == 0 {
		if id, ok := cfgInt64(cfg["xui_inbound_id"]); ok {
			preferred = id
		}
	}
	proto := "vless"
	if settings.Protocol != "" {
		proto = settings.Protocol
	}
	pubKey := strings.TrimSpace(strVal(cfg["public_key"]))
	if pubKey == "" {
		if derived, derr := xui.PublicKeyFromPrivate(privateKey); derr == nil {
			pubKey = derived
		}
	}
	spec := xui.InboundSpec{
		PreferredID:    preferred,
		PreferredOwned: owned && preferred > 0,
		Tag:            "speedvpn-" + t.ID,
		Remark:         xui.DefaultInboundRemark,
		Port:           t.TargetPort,
		Protocol:       proto,
		Email:          "svp-" + t.ID,
		ClientUUID:     uuid,
		Flow:           flow,
		XHTTP:          isXHTTP,
		Path:           path,
		Host:           host,
		Mode:           xui.DefaultXHTTPMode,
		SNI:            sni,
		Dest:           dest,
		PrivateKey:     privateKey,
		PublicKey:      pubKey,
		ShortID:        shortID,
		DirectDownload: direct,
	}
	if direct {
		// Download leg goes straight to the foreign node's public endpoint.
		if addr := strings.TrimSpace(nodePublicIP); addr != "" {
			spec.DownloadAddr = addr
			spec.DownloadPort = t.TargetPort
		}
		// Upload leg is advertised through the Iran relay hub endpoint.
		if hub := strings.TrimSpace(hubPublicIP); hub != "" {
			port := t.PublicPort
			if port == 0 {
				port = t.TargetPort
			}
			if port >= 1 && port <= 65535 {
				spec.ExternalProxyDest = hub
				spec.ExternalProxyPort = port
				spec.ExternalProxyRemark = "Iran"
			}
		}
	}
	return spec, nil
}

// xuiCreateNewPref reports whether the tunnel should create a brand-new x-ui
// inbound rather than applying on an existing inbound at the same port. Legacy
// tunnels without the setting keep the previous auto-create behavior.
func xuiCreateNewPref(t model.Tunnel) bool {
	if t.EngineConfig != nil {
		if v, ok := t.EngineConfig["create_new_inbound"]; ok {
			if b, ok2 := parseBoolValue(v); ok2 {
				return b
			}
		}
	}
	return true
}

// ensureXUIForTunnel finds or creates the x-ui / 3x-ui inbound matching an
// Xray tunnel and makes sure the tunnel's client is present. It persists the
// resolved inbound ID, remark, tag, domain and effective port into the tunnel.
//
// Modes:
//   - Explicit inbound selected (xui_inbound_selected=true): bind to that
//     inbound, adopt its REALITY/client settings and never create a new one.
//     Its port/stream settings are never rewritten; only the tunnel client and
//     (for Direct Download) downloadSettings/externalProxy are merged.
//   - create_new_inbound=true (or legacy default): create a dedicated inbound
//     (SpeedvpnNew, SpeedvpnNew2, ...), reusing the tunnel's own auto-created
//     inbound if it already exists.
//   - create_new_inbound=false: apply on the same port. Reuse an eligible
//     existing inbound on TargetPort (adopted without rewriting its stream), or
//     create the tunnel's own inbound on that exact port. The port is never
//     silently moved to another free port.
func (s *Server) ensureXUIForTunnel(ctx context.Context, t model.Tunnel, settings model.XUISettings) (model.Tunnel, *xuiTunnelResult, error) {
	res := &xuiTunnelResult{}
	client, err := xuiClientFor(settings)
	if err != nil {
		return t, res, err
	}
	selectedExisting := tunnel.XUIInboundSelected(t)
	createNewPref := xuiCreateNewPref(t)
	samePort := !selectedExisting && !createNewPref
	preferred := int64(0)
	if id, ok := cfgInt64(t.EngineConfig["xui_inbound_id"]); ok && id > 0 {
		preferred = id
	}
	if selectedExisting && preferred == 0 {
		return t, res, errors.New("شناسه اینباند انتخاب‌شده برای این تونل ثبت نشده است")
	}
	adoptedBound := false
	if v, ok := t.EngineConfig["xui_inbound_adopted"]; ok {
		adoptedBound, _ = parseBoolValue(v)
	}
	cctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	adoptBound := selectedExisting
	var detachedIDs []int64
	if samePort {
		inbounds, lerr := client.ListInbounds(cctx)
		if lerr != nil {
			return t, res, lerr
		}
		byID := make(map[int64]*model.XUIInbound, len(inbounds))
		for i := range inbounds {
			byID[inbounds[i].ID] = &inbounds[i]
		}
		usedByOther := map[int64]bool{}
		for _, other := range s.store.Tunnels() {
			if other.ID == t.ID || other.Engine != model.EngineXray {
				continue
			}
			if id, ok := cfgInt64(other.EngineConfig["xui_inbound_id"]); ok && id > 0 {
				usedByOther[id] = true
			}
		}
		findOnPort := func(port int) (owner, eligible *model.XUIInbound) {
			for i := range inbounds {
				inb := &inbounds[i]
				if inb.Port != port {
					continue
				}
				if owner == nil {
					owner = inb
				}
				if usedByOther[inb.ID] {
					continue
				}
				rt, rerr := xui.RuntimeFromInbound(inb)
				if rerr != nil || rt.Protocol != "vless" || rt.Security != "reality" || (rt.Network != "tcp" && rt.Network != "xhttp") {
					continue
				}
				if tunnel.DirectDownload(t) && !rt.XHTTP {
					continue
				}
				eligible = inb
				break
			}
			return owner, eligible
		}
		bound := byID[preferred]
		if bound != nil && bound.Port == t.TargetPort {
			// The currently bound inbound is already on the requested port.
			adoptBound = adoptedBound
		} else {
			owner, cand := findOnPort(t.TargetPort)
			switch {
			case cand != nil:
				// Apply on the existing inbound listening on this exact port.
				if preferred > 0 && preferred != cand.ID && bound != nil {
					detachedIDs = append(detachedIDs, preferred)
				}
				preferred = cand.ID
				adoptBound = true
			case owner != nil:
				return t, res, fmt.Errorf("پورت %d روی سرور خارج توسط اینباند «%s» (#%d) اشغال شده و برای این تونل قابل استفاده نیست؛ تیک «ساخت اینباند جدید» را بزنید یا پورت دیگری وارد کنید", t.TargetPort, firstNonEmptyStr(owner.Remark, owner.Tag), owner.ID)
			case bound != nil && !adoptedBound:
				// Our own auto-created inbound follows the newly requested
				// port; no new inbound is created.
				adoptBound = false
			default:
				// No inbound exists on the requested port: create a dedicated
				// one on this exact port (never a foreign adopted inbound).
				if preferred > 0 && bound != nil {
					detachedIDs = append(detachedIDs, preferred)
				}
				preferred = 0
				adoptBound = false
			}
		}
	}

	// Read the bound inbound first so its host/REALITY keys can seed the spec
	// and the tunnel share links.
	var ownedHost, selectedHost string
	if preferred > 0 {
		if inb, gerr := client.GetInbound(cctx, preferred); gerr == nil && inb != nil && inb.ID > 0 {
			ownedHost = xuiInboundHost(inb)
			if adoptBound {
				rt, rerr := xui.RuntimeFromInbound(inb)
				if rerr != nil {
					return t, res, rerr
				}
				cfg := make(map[string]any, len(t.EngineConfig)+2)
				for k, v := range t.EngineConfig {
					cfg[k] = v
				}
				cfg["private_key"] = rt.PrivateKey
				cfg["public_key"] = rt.PublicKey
				cfg["short_id"] = rt.ShortID
				cfg["server_name"] = rt.SNI
				cfg["dest"] = rt.Dest
				cfg["flow"] = rt.Flow
				// The bound inbound's transport is authoritative. A TCP inbound
				// cannot carry XHTTP downloadSettings, so Direct Download is
				// turned off for it; an XHTTP inbound keeps the operator's
				// direct-download choice.
				cfg["xhttp"] = rt.XHTTP
				if !rt.XHTTP {
					cfg["direct_download"] = false
				}
				if rt.XHTTP && rt.Path != "" {
					cfg["path"] = rt.Path
				}
				t.EngineConfig = cfg
				t.TargetPort = rt.Port
				if rt.Host != "" {
					selectedHost = rt.Host
					ownedHost = rt.Host
				}
			}
		} else if selectedExisting || (samePort && adoptBound) {
			if gerr == nil {
				gerr = errors.New("inbound not found")
			}
			return t, res, fmt.Errorf("اینباند انتخاب‌شده #%d در پنل %s پیدا نشد: %w", preferred, client.PanelName(), gerr)
		}
	}
	nodePublicIP, hubPublicIP := s.xuiNetworkForTunnel(t)
	spec, err := xuiSpecForTunnel(t, settings, preferred, preferred > 0 && !adoptBound, ownedHost, nodePublicIP, hubPublicIP)
	if err != nil {
		return t, res, err
	}
	if selectedExisting {
		spec.NoCreate = true
	}
	if adoptBound {
		spec.AdoptExisting = true
		spec.PreferredOwned = false
		if selectedHost != "" {
			spec.Host = selectedHost
		}
		if t.TargetPort > 0 {
			spec.Port = t.TargetPort
		}
	}
	if samePort {
		// Same-port mode never silently moves a newly created inbound to
		// another port.
		spec.ExactPort = true
	}
	excluded := cfgInt64Slice(t.EngineConfig["xui_prev_selected_ids"])
	excluded = append(excluded, detachedIDs...)
	if len(excluded) > 0 {
		spec.ExcludeIDs = excluded
	}
	er, err := client.EnsureInbound(cctx, spec)
	if err != nil {
		return t, res, err
	}
	adoptedFinal := adoptBound && !er.Created && er.InboundID == preferred

	panelLabel := client.PanelName()
	res.Panel = panelLabel
	res.Managed = true
	res.InboundID = er.InboundID
	res.Created = er.Created
	res.Updated = er.Updated
	res.ClientAdded = er.ClientAdded
	res.Remark = firstNonEmptyStr(er.Remark, spec.Remark)
	res.Tag = er.Tag
	res.Domain = spec.Host
	oldTargetPort := t.TargetPort
	newPort := t.TargetPort
	if er.Inbound != nil && er.Inbound.Port > 0 {
		res.InboundPort = er.Inbound.Port
		newPort = er.Inbound.Port
		if er.Inbound.Remark != "" {
			res.Remark = er.Inbound.Remark
		}
	}
	if er.Created {
		res.Message = fmt.Sprintf("اینباند «%s» (#%d) به‌صورت خودکار در پنل %s ساخته شد", res.Remark, er.InboundID, panelLabel)
	} else {
		res.Message = fmt.Sprintf("اینباند «%s» (#%d) در پنل %s پیدا شد", res.Remark, er.InboundID, panelLabel)
	}
	if newPort > 0 && oldTargetPort > 0 && newPort != oldTargetPort {
		res.Message += fmt.Sprintf("؛ پورت سرور خارج از %d به %d تغییر کرد چون پورت قبلی در پنل اشغال بود", oldTargetPort, newPort)
	}
	if res.ClientAdded {
		res.Message += " و کاربر تونل در آن ثبت شد"
	}
	now := time.Now().UTC().Format(time.RFC3339)
	updated, ok := s.store.UpdateTunnel(t.ID, func(tt *model.Tunnel) {
		if tt.EngineConfig == nil {
			tt.EngineConfig = map[string]any{}
		}
		// Persist any Xray defaults generated for legacy tunnels so the share
		// links and the inbound in the panel keep using the same keys.
		for _, k := range []string{"uuid", "server_name", "short_id", "flow", "private_key", "public_key", "dest", "path"} {
			if strings.TrimSpace(strVal(tt.EngineConfig[k])) == "" {
				if v := strings.TrimSpace(strVal(t.EngineConfig[k])); v != "" {
					tt.EngineConfig[k] = v
				}
			}
		}
		if adoptedFinal {
			// The bound inbound's REALITY keys/SNI and transport replace
			// whatever the tunnel had before. It is marked adopted so future
			// applies only ensure the client (and merge Direct Download fields
			// for XHTTP) instead of rewriting the operator's inbound.
			for _, k := range []string{"server_name", "short_id", "flow", "private_key", "public_key", "dest", "path"} {
				if v, ok := t.EngineConfig[k]; ok {
					tt.EngineConfig[k] = v
				}
			}
			tt.EngineConfig["xhttp"] = tunnel.XrayXHTTPTransport(t)
			tt.EngineConfig["direct_download"] = tunnel.DirectDownload(t)
			if selectedExisting {
				tt.EngineConfig["xui_inbound_selected"] = true
			} else {
				delete(tt.EngineConfig, "xui_inbound_selected")
			}
			tt.EngineConfig["xui_inbound_adopted"] = true
		} else {
			delete(tt.EngineConfig, "xui_inbound_adopted")
			delete(tt.EngineConfig, "xui_inbound_selected")
		}
		tt.EngineConfig["xui_managed"] = true
		tt.EngineConfig["xui_inbound_id"] = er.InboundID
		tt.EngineConfig["xui_inbound_remark"] = res.Remark
		tt.EngineConfig["xui_tag"] = er.Tag
		tt.EngineConfig["xui_client_email"] = spec.Email
		tt.EngineConfig["xui_domain"] = spec.Host
		tt.EngineConfig["xui_updated_at"] = now
		delete(tt.EngineConfig, "xui_last_error")
		if len(detachedIDs) > 0 {
			prevIDs := cfgInt64Slice(tt.EngineConfig["xui_prev_selected_ids"])
			prevIDs = append(prevIDs, detachedIDs...)
			if len(prevIDs) > 0 {
				tt.EngineConfig["xui_prev_selected_ids"] = prevIDs
			}
		}
		if newPort > 0 && newPort != tt.TargetPort {
			tt.TargetPort = newPort
		}
	})
	if !ok {
		return t, res, errors.New("تونل برای ذخیره تنظیمات پنل یافت نشد")
	}
	return updated, res, nil
}

func (s *Server) handleXUIEnsure(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TunnelID string `json:"tunnel_id"`
	}
	if err := decodeJSON(r, &in, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	t, ok := s.store.Tunnel(strings.TrimSpace(in.TunnelID))
	if !ok {
		writeErr(w, http.StatusNotFound, "تونل یافت نشد")
		return
	}
	if t.Engine != model.EngineXray {
		writeErr(w, http.StatusBadRequest, "ساخت خودکار اینباند x-ui / 3x-ui فقط برای تونل‌های Xray ممکن است")
		return
	}
	settings := s.store.Settings().XUI
	if settings.URL == "" || settings.Username == "" || settings.Password == "" {
		writeErr(w, http.StatusBadRequest, "ابتدا تنظیمات اتصال x-ui / 3x-ui را در تنظیمات پنل ذخیره کنید")
		return
	}
	s.opMu.Lock()
	updated, res, err := s.ensureXUIForTunnel(r.Context(), t, settings)
	s.opMu.Unlock()
	if err != nil {
		writeErr(w, http.StatusBadGateway, "ایجاد/یافتن اینباند در x-ui / 3x-ui ناموفق بود: "+err.Error())
		return
	}
	s.audit(r, sessionFrom(r).User, "xui.ensure", updated.ID, res.Message)
	v, _ := s.viewByID(updated.ID)
	writeOK(w, map[string]any{"ok": true, "xui": res, "tunnel": v})
}

// handleXUIXrayStatus reports the Xray version installed on the panel and the
// latest release the panel knows about.
func (s *Server) handleXUIXrayStatus(w http.ResponseWriter, r *http.Request) {
	c, _, err := s.xuiStoredClient()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 55*time.Second)
	defer cancel()
	st, err := c.GetXrayStatus(ctx)
	if err != nil && (st == nil || (st.Current == "" && st.Latest == "" && len(st.Versions) == 0)) {
		writeErr(w, http.StatusBadGateway, "دریافت وضعیت Xray از پنل "+c.PanelName()+" ناموفق بود: "+err.Error())
		return
	}
	out := map[string]any{"panel": c.PanelName(), "xray": st}
	if err != nil {
		out["warning"] = err.Error()
	}
	writeOK(w, out)
}

// handleXUIXrayInstall asks the panel to download and install an Xray release
// (the newest one known to the panel when no version is supplied).
func (s *Server) handleXUIXrayInstall(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeOptionalJSON[struct {
		Version string `json:"version"`
	}](r, 4<<10)
	if !ok {
		writeErr(w, http.StatusBadRequest, "ساختار JSON درخواست نامعتبر است")
		return
	}
	c, _, err := s.xuiStoredClient()
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	version := strings.TrimSpace(in.Version)
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Minute)
	defer cancel()
	if version == "" {
		st, lerr := c.GetXrayStatus(ctx)
		if lerr != nil && (st == nil || st.Latest == "") {
			writeErr(w, http.StatusBadGateway, "دریافت آخرین نسخه Xray از پنل "+c.PanelName()+" ناموفق بود: "+lerr.Error())
			return
		}
		if st != nil {
			version = st.Latest
		}
		if version == "" {
			writeErr(w, http.StatusBadRequest, "نسخه Xray مشخص نشد؛ نسخه را دستی وارد کنید")
			return
		}
	}
	if !xuiXrayVersionRe.MatchString(version) {
		writeErr(w, http.StatusBadRequest, "نسخه Xray نامعتبر است (نمونه: v26.12.31)")
		return
	}
	if err := c.InstallXray(ctx, version); err != nil {
		writeErr(w, http.StatusBadGateway, "نصب Xray در پنل "+c.PanelName()+" ناموفق بود: "+err.Error())
		return
	}
	msg := fmt.Sprintf("Xray %s در پنل %s نصب/به‌روزرسانی شد", version, c.PanelName())
	s.audit(r, sessionFrom(r).User, "xui.xray.install", version, msg)
	writeOK(w, map[string]any{"ok": true, "panel": c.PanelName(), "version": version, "message": msg})
}

// decodeOptionalJSON decodes a JSON body if present. On malformed input it
// writes a 400 response and returns ok=false.
func decodeOptionalJSON[T any](r *http.Request, maxBytes int64) (T, bool) {
	var out T
	if r.Body == nil {
		return out, true
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if err != nil {
		return out, true
	}
	if int64(len(raw)) > maxBytes || len(strings.TrimSpace(string(raw))) == 0 {
		return out, true
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, false
	}
	return out, true
}
