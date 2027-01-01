package tunnel

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/system"
)

func dryEnv(t *testing.T, role string) Env {
	t.Helper()
	return Env{
		DataDir: t.TempDir(),
		Role:    role,
		DryRun:  true,
		Runner:  &system.ExecRunner{Dry: true},
		Procs:   NewProcessManager(true),
		Relays:  NewRelayManager(true),
		Now:     time.Now,
	}
}

func baseTunnel(engine string) model.Tunnel {
	t := model.Tunnel{
		ID:           "tun_abc123",
		Name:         "Test",
		Engine:       engine,
		Protocol:     "tcp",
		Enabled:      true,
		PublicPort:   2022,
		TargetPort:   22,
		GreLocalIP:   "10.210.0.1",
		GreRemoteIP:  "10.210.0.2",
		Secret:       "0123456789abcdef0123456789abcdef",
		HubPublicIP:  "203.0.113.10",
		ControlPort:  7100,
		Status:       model.StatusStopped,
		EngineConfig: nil,
	}
	if engine == model.EngineXray {
		t.PublicPort = 9443
		t.TargetPort = 10443
		t.ControlPort = 0
	}
	if engine == model.EngineGRELink {
		t.TargetPort = 80
		t.ControlPort = 0
	}
	return t
}

func sampleInput(t model.Tunnel) ApplyInput {
	return ApplyInput{
		Tunnel:       t,
		HubPublicIP:  "203.0.113.10",
		NodePublicIP: "198.51.100.20",
		HubGreIP:     "10.210.0.1",
		NodeGreIP:    "10.210.0.2",
	}
}

func TestEngineValidation(t *testing.T) {
	frp := &GREFRPEngine{}
	bh := &BackhaulEngine{}
	xr := &XrayEngine{}
	link := &GRELinkEngine{}

	validFRP := baseTunnel(model.EngineGREFRP)
	if err := frp.Validate(validFRP); err != nil {
		t.Fatalf("valid gre-frp rejected: %v", err)
	}
	validUDP := baseTunnel(model.EngineGREFRP)
	validUDP.Protocol = "udp"
	if err := frp.Validate(validUDP); err != nil {
		t.Fatalf("valid udp gre-frp rejected: %v", err)
	}

	bad := []struct {
		name   string
		engine string
		mut    func(*model.Tunnel)
	}{
		{"frp same public/control", model.EngineGREFRP, func(x *model.Tunnel) { x.ControlPort = x.PublicPort }},
		{"frp bad public port", model.EngineGREFRP, func(x *model.Tunnel) { x.PublicPort = 0 }},
		{"frp bad target port", model.EngineGREFRP, func(x *model.Tunnel) { x.TargetPort = 70000 }},
		{"frp short secret", model.EngineGREFRP, func(x *model.Tunnel) { x.Secret = "short" }},
		{"frp bad gre local", model.EngineGREFRP, func(x *model.Tunnel) { x.GreLocalIP = "not-an-ip" }},
		{"frp same gre", model.EngineGREFRP, func(x *model.Tunnel) { x.GreRemoteIP = x.GreLocalIP }},
		{"backhaul bad transport", model.EngineBackhaul, func(x *model.Tunnel) { x.EngineConfig = map[string]any{"transport": "carrier-pigeon"} }},
		{"backhaul udp transport on tcp", model.EngineBackhaul, func(x *model.Tunnel) { x.EngineConfig = map[string]any{"transport": "udp"} }},
		{"backhaul bad target host", model.EngineBackhaul, func(x *model.Tunnel) { x.TargetHost = "bad host!" }},
		{"backhaul same ports", model.EngineBackhaul, func(x *model.Tunnel) { x.ControlPort = x.PublicPort }},
		{"xray udp", model.EngineXray, func(x *model.Tunnel) { x.Protocol = "udp" }},
		{"xray bad target port", model.EngineXray, func(x *model.Tunnel) { x.TargetPort = 0 }},
		{"xray bad public port", model.EngineXray, func(x *model.Tunnel) { x.PublicPort = 65536 }},
		{"link udp", model.EngineGRELink, func(x *model.Tunnel) { x.Protocol = "udp" }},
		{"link bad target host", model.EngineGRELink, func(x *model.Tunnel) { x.TargetHost = "no spaces allowed" }},
		{"link bad target port", model.EngineGRELink, func(x *model.Tunnel) { x.TargetPort = -1 }},
	}
	engines := map[string]Engine{
		model.EngineGREFRP: frp, model.EngineBackhaul: bh, model.EngineXray: xr, model.EngineGRELink: link,
	}
	for _, tc := range bad {
		tun := baseTunnel(tc.engine)
		if tc.engine == model.EngineBackhaul {
			tun.EngineConfig = map[string]any{"transport": "tcp"}
		}
		if tc.engine == model.EngineXray {
			EnsureEngineDefaults(&tun)
		}
		tc.mut(&tun)
		if err := engines[tc.engine].Validate(tun); err == nil {
			t.Errorf("%s: expected validation error", tc.name)
		}
	}

	// Valid backhaul transports.
	for _, tr := range []string{"tcp", "tcpmux", "ws", "wss", "wsmux", "wssmux"} {
		tun := baseTunnel(model.EngineBackhaul)
		tun.EngineConfig = map[string]any{"transport": tr}
		if err := bh.Validate(tun); err != nil {
			t.Errorf("backhaul transport %q rejected: %v", tr, err)
		}
	}
	// UDP transport requires UDP protocol.
	tun := baseTunnel(model.EngineBackhaul)
	tun.Protocol = "udp"
	tun.EngineConfig = map[string]any{"transport": "udp"}
	if err := bh.Validate(tun); err != nil {
		t.Errorf("backhaul udp over udp rejected: %v", err)
	}
}

func TestEnsureEngineDefaults(t *testing.T) {
	tun := baseTunnel(model.EngineXray)
	EnsureEngineDefaults(&tun)
	cfg := tun.EngineConfig
	for _, k := range []string{"uuid", "private_key", "public_key", "short_id", "server_name", "flow", "dest"} {
		if str(cfg[k]) == "" {
			t.Errorf("default for %q was not filled", k)
		}
	}
	if cfg["server_name"] != "www.cloudflare.com" || cfg["flow"] != "xtls-rprx-vision" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg["dest"] != "www.cloudflare.com:443" {
		t.Fatalf("unexpected dest: %v", cfg["dest"])
	}
	if len(tun.Secret) < 8 {
		t.Fatal("secret default missing")
	}
	// Idempotent: a second call must keep generated keys.
	before := cfg["private_key"]
	EnsureEngineDefaults(&tun)
	if tun.EngineConfig["private_key"] != before {
		t.Fatal("EnsureEngineDefaults regenerated existing keys")
	}
	// Explicit empty flow must be preserved (flow disabled by operator).
	off := baseTunnel(model.EngineXray)
	off.EngineConfig = map[string]any{"flow": ""}
	EnsureEngineDefaults(&off)
	if v, ok := off.EngineConfig["flow"]; !ok || str(v) != "" {
		t.Fatalf("explicit empty flow overwritten: %+v", off.EngineConfig)
	}
}

func TestFRPConfigGeneration(t *testing.T) {
	tun := baseTunnel(model.EngineGREFRP)
	tun.Secret = `se"cret\with'quotes`
	frps := buildFRPSConfig(tun, "10.210.0.1")
	for _, want := range []string{
		`bindAddr = "10.210.0.1"`,
		`bindPort = 7100`,
		`auth.token = "se\"cret\\with'quotes"`,
		`allowPorts = [{ start = 2022, end = 2022 }]`,
		`auth.method = "token"`,
	} {
		if !strings.Contains(frps, want) {
			t.Errorf("frps config missing %q:\n%s", want, frps)
		}
	}
	frpc := buildFRPCConfig(tun, "10.210.0.1", "udp")
	for _, want := range []string{
		`serverAddr = "10.210.0.1"`,
		`serverPort = 7100`,
		`type = "udp"`,
		`localIP = "127.0.0.1"`,
		`localPort = 22`,
		`remotePort = 2022`,
	} {
		if !strings.Contains(frpc, want) {
			t.Errorf("frpc config missing %q:\n%s", want, frpc)
		}
	}
	tun.TargetHost = "10.210.0.2"
	if got := buildFRPCConfig(tun, "10.210.0.1", "tcp"); !strings.Contains(got, `localIP = "10.210.0.2"`) {
		t.Errorf("target host not used:\n%s", got)
	}
}

func TestBackhaulConfigGeneration(t *testing.T) {
	tun := baseTunnel(model.EngineBackhaul)
	tun.EngineConfig = map[string]any{"transport": "tcpmux"}
	tun.TargetHost = "10.210.0.2"
	server := buildBackhaulServer(tun, "10.210.0.1", "tcpmux", "/tmp/c.crt", "/tmp/c.key")
	for _, want := range []string{
		"[server]",
		`bind_addr = "10.210.0.1:7100"`,
		`transport = "tcpmux"`,
		`token = "` + tun.Secret + `"`,
		`tls_cert = "/tmp/c.crt"`,
		`ports = ["2022=10.210.0.2:22"]`,
	} {
		if !strings.Contains(server, want) {
			t.Errorf("backhaul server config missing %q:\n%s", want, server)
		}
	}
	client := buildBackhaulClient(tun, "10.210.0.1", "tcpmux")
	for _, want := range []string{
		"[client]",
		`remote_addr = "10.210.0.1:7100"`,
		`transport = "tcpmux"`,
		`token = "` + tun.Secret + `"`,
	} {
		if !strings.Contains(client, want) {
			t.Errorf("backhaul client config missing %q:\n%s", want, client)
		}
	}
	// Without an explicit target host the server dials 127.0.0.1 by default.
	tun.TargetHost = ""
	if got := buildBackhaulServer(tun, "10.210.0.1", "tcp", "", ""); !strings.Contains(got, `ports = ["2022=127.0.0.1:22"]`) {
		t.Errorf("unexpected default target:\n%s", got)
	}
	if strings.Contains(server, "tls_cert") && strings.Contains(buildBackhaulServer(tun, "10.210.0.1", "tcp", "", ""), "tls_cert") {
		t.Error("tls cert must not be set when cert paths are empty")
	}
}

func TestXrayServerConfigAndClientLink(t *testing.T) {
	tun := baseTunnel(model.EngineXray)
	EnsureEngineDefaults(&tun)
	raw, err := buildXrayServerConfig(tun, "10.210.0.2")
	if err != nil {
		t.Fatalf("buildXrayServerConfig: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("generated Xray config is not valid JSON: %v\n%s", err, raw)
	}
	inbounds := doc["inbounds"].([]any)
	in := inbounds[0].(map[string]any)
	if in["listen"] != "10.210.0.2" || in["port"].(float64) != 10443 || in["protocol"] != "vless" {
		t.Fatalf("unexpected inbound: %+v", in)
	}
	stream := in["streamSettings"].(map[string]any)
	rs := stream["realitySettings"].(map[string]any)
	if rs["privateKey"] != tun.EngineConfig["private_key"] {
		t.Fatalf("private key mismatch: %+v", rs)
	}
	if rs["dest"] != "www.cloudflare.com:443" {
		t.Fatalf("unexpected dest: %+v", rs)
	}
	client := in["settings"].(map[string]any)["clients"].([]any)[0].(map[string]any)
	if client["id"] != tun.EngineConfig["uuid"] || client["flow"] != "xtls-rprx-vision" {
		t.Fatalf("unexpected client: %+v", client)
	}

	// Flow disabled.
	off := tun
	cfgCopy := map[string]any{}
	for k, v := range tun.EngineConfig {
		cfgCopy[k] = v
	}
	cfgCopy["flow"] = ""
	off.EngineConfig = cfgCopy
	rawOff, err := buildXrayServerConfig(off, "10.210.0.2")
	if err != nil {
		t.Fatalf("config without flow: %v", err)
	}
	if strings.Contains(string(rawOff), `"flow"`) {
		t.Fatalf("flow must be omitted when disabled:\n%s", rawOff)
	}
	if strings.Contains(XrayClientLink(off, "203.0.113.10"), "flow=") {
		t.Fatal("client link must not contain flow when disabled")
	}

	// Missing keys must fail clearly.
	empty := baseTunnel(model.EngineXray)
	empty.EngineConfig = map[string]any{"uuid": "u"}
	if _, err := buildXrayServerConfig(empty, "10.210.0.2"); err == nil {
		t.Fatal("incomplete Xray config accepted")
	}

	link := XrayClientLink(tun, "203.0.113.10")
	for _, want := range []string{
		"vless://" + str(tun.EngineConfig["uuid"]) + "@203.0.113.10:9443?",
		"encryption=none", "security=reality",
		"sni=www.cloudflare.com",
		"pbk=" + str(tun.EngineConfig["public_key"]),
		"sid=" + str(tun.EngineConfig["short_id"]),
		"flow=xtls-rprx-vision",
		"#Test",
	} {
		if !strings.Contains(link, want) {
			t.Errorf("client link missing %q: %s", want, link)
		}
	}
	// Falls back to the stored hub IP when settings are empty.
	if got := XrayClientLink(tun, ""); !strings.Contains(got, "@203.0.113.10:9443") {
		t.Errorf("expected fallback to tunnel hub IP: %s", got)
	}
	// Without a uuid no link can be built.
	if got := XrayClientLink(baseTunnel(model.EngineXray), "203.0.113.10"); got != "" {
		t.Errorf("expected empty link without uuid, got %s", got)
	}
}

func TestXrayDirectDownloadConfigAndLinks(t *testing.T) {
	tun := baseTunnel(model.EngineXray)
	tun.Name = "Direct Xray"
	tun.EngineConfig = map[string]any{"direct_download": true}
	EnsureEngineDefaults(&tun)
	if !DirectDownload(tun) {
		t.Fatal("DirectDownload should be enabled")
	}
	path := str(tun.EngineConfig["path"])
	if path != "/" {
		t.Fatalf("expected default XHTTP path /, got %q", path)
	}

	// Server config: XHTTP + REALITY on 0.0.0.0, no flow, no downloadSettings.
	raw, err := buildXrayServerConfig(tun, "10.210.0.2")
	if err != nil {
		t.Fatalf("buildXrayServerConfig: %v", err)
	}
	text := string(raw)
	if strings.Contains(text, "downloadSettings") {
		t.Fatalf("server config must not contain downloadSettings:\n%s", text)
	}
	if strings.Contains(text, `"flow"`) {
		t.Fatalf("direct download server config must not contain flow:\n%s", text)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("generated Xray config is not valid JSON: %v\n%s", err, raw)
	}
	in := doc["inbounds"].([]any)[0].(map[string]any)
	if in["listen"] != "0.0.0.0" || in["port"].(float64) != 10443 || in["protocol"] != "vless" {
		t.Fatalf("unexpected direct inbound: %+v", in)
	}
	stream := in["streamSettings"].(map[string]any)
	if stream["network"] != "xhttp" || stream["security"] != "reality" {
		t.Fatalf("unexpected direct stream settings: %+v", stream)
	}
	if _, ok := stream["realitySettings"]; !ok {
		t.Fatalf("realitySettings missing: %+v", stream)
	}
	xhttp := stream["xhttpSettings"].(map[string]any)
	if xhttp["path"] != path || xhttp["mode"] != "auto" {
		t.Fatalf("unexpected xhttpSettings: %+v", xhttp)
	}
	if _, ok := stream["xhttpSettings"].(map[string]any)["downloadSettings"]; ok {
		t.Fatal("downloadSettings belongs in the client link only")
	}

	// Direct link: through Iran for upload, foreign public endpoint in extra.
	direct := XrayDirectClientLink(tun, "203.0.113.10", "198.51.100.20")
	if direct == "" {
		t.Fatal("direct link is empty")
	}
	if strings.Contains(direct, "flow=") {
		t.Fatalf("direct link must not contain flow: %s", direct)
	}
	u, err := url.Parse(direct)
	if err != nil {
		t.Fatalf("parse direct link: %v", err)
	}
	if u.Scheme != "vless" || u.User.Username() != str(tun.EngineConfig["uuid"]) || u.Host != "203.0.113.10:9443" {
		t.Fatalf("unexpected direct link target: %s", direct)
	}
	q := u.Query()
	if q.Get("type") != "xhttp" || q.Get("path") != path || q.Get("mode") != "auto" || q.Get("flow") != "" {
		t.Fatalf("unexpected direct link query: %v", q)
	}
	var extra map[string]any
	if err := json.Unmarshal([]byte(q.Get("extra")), &extra); err != nil {
		t.Fatalf("direct link extra is not JSON: %v (%q)", err, q.Get("extra"))
	}
	if extra["mode"] != "auto" {
		t.Fatalf("unexpected extra mode: %+v", extra)
	}
	ds, ok := extra["downloadSettings"].(map[string]any)
	if !ok {
		t.Fatalf("downloadSettings missing from extra: %+v", extra)
	}
	if ds["address"] != "198.51.100.20" || ds["port"].(float64) != 10443 || ds["network"] != "xhttp" || ds["security"] != "reality" {
		t.Fatalf("unexpected downloadSettings: %+v", ds)
	}
	rs := ds["realitySettings"].(map[string]any)
	if rs["serverName"] != "www.cloudflare.com" || rs["password"] != str(tun.EngineConfig["public_key"]) ||
		rs["shortId"] != str(tun.EngineConfig["short_id"]) || rs["fingerprint"] != "chrome" {
		t.Fatalf("unexpected download realitySettings: %+v", rs)
	}
	dhs := ds["xhttpSettings"].(map[string]any)
	if dhs["path"] != path || dhs["mode"] != "auto" {
		t.Fatalf("unexpected download xhttpSettings: %+v", dhs)
	}
	// The XHTTP host must match the inbound's xhttpSettings.host so the panel
	// does not answer 404 on a mismatched Host header.
	if q.Get("host") != "www.cloudflare.com" || dhs["host"] != "www.cloudflare.com" {
		t.Fatalf("direct link must carry XHTTP host on both legs: top=%q download=%+v", q.Get("host"), dhs)
	}
	// A persisted panel domain (xui_domain) wins over the REALITY SNI/SNI.
	withDomain := tun
	domainCfg := map[string]any{}
	for k, v := range tun.EngineConfig {
		domainCfg[k] = v
	}
	domainCfg["xui_domain"] = "cdn.example.com"
	withDomain.EngineConfig = domainCfg
	dl := XrayDirectClientLink(withDomain, "203.0.113.10", "198.51.100.20")
	du, _ := url.Parse(dl)
	dq := du.Query()
	hostDownload := map[string]any{}
	_ = json.Unmarshal([]byte(dq.Get("extra")), &hostDownload)
	if dq.Get("host") != "cdn.example.com" || hostDownload["downloadSettings"].(map[string]any)["xhttpSettings"].(map[string]any)["host"] != "cdn.example.com" {
		t.Fatalf("link must use xui_domain as host: %s", dl)
	}
	if q.Get("pbk") != str(tun.EngineConfig["public_key"]) || q.Get("sid") != str(tun.EngineConfig["short_id"]) ||
		q.Get("security") != "reality" || q.Get("sni") != "www.cloudflare.com" {
		t.Fatalf("unexpected direct link security params: %v", q)
	}

	// Spare link: same XHTTP transport but fully through Iran, no downloadSettings.
	spare := XrayClientLink(tun, "203.0.113.10")
	su, err := url.Parse(spare)
	if err != nil {
		t.Fatalf("parse spare link: %v", err)
	}
	sq := su.Query()
	if su.Host != "203.0.113.10:9443" || sq.Get("type") != "xhttp" || sq.Get("path") != path || sq.Get("mode") != "auto" || sq.Get("flow") != "" {
		t.Fatalf("unexpected spare link: %s", spare)
	}
	var spareExtra map[string]any
	if err := json.Unmarshal([]byte(sq.Get("extra")), &spareExtra); err != nil {
		t.Fatalf("spare link extra is not JSON: %v", err)
	}
	if _, ok := spareExtra["downloadSettings"]; ok {
		t.Fatalf("spare link must not carry downloadSettings: %+v", spareExtra)
	}

	// Missing foreign public IP or non-direct tunnels produce no direct link.
	if got := XrayDirectClientLink(tun, "203.0.113.10", ""); got != "" {
		t.Fatalf("expected empty direct link without foreign IP, got %s", got)
	}
	plain := baseTunnel(model.EngineXray)
	EnsureEngineDefaults(&plain)
	if got := XrayDirectClientLink(plain, "203.0.113.10", "198.51.100.20"); got != "" {
		t.Fatalf("non-direct tunnel must not produce a direct link: %s", got)
	}
	if got := XrayClientLink(plain, "203.0.113.10"); !strings.Contains(got, "type=tcp") || !strings.Contains(got, "flow=xtls-rprx-vision") {
		t.Fatalf("non-direct link changed: %s", got)
	}

	// A tunnel bound to an existing XHTTP inbound (direct download disabled)
	// still produces XHTTP links, without downloadSettings.
	xhttpOnly := baseTunnel(model.EngineXray)
	xhttpOnly.EngineConfig = map[string]any{"xhttp": true, "xui_domain": "edge.example.com", "path": "/edge"}
	EnsureEngineDefaults(&xhttpOnly)
	only := XrayClientLink(xhttpOnly, "203.0.113.10")
	ou, err := url.Parse(only)
	if err != nil {
		t.Fatalf("parse xhttp-only link: %v", err)
	}
	oq := ou.Query()
	if oq.Get("type") != "xhttp" || oq.Get("host") != "edge.example.com" || oq.Get("path") != "/edge" || oq.Get("flow") != "" {
		t.Fatalf("unexpected xhttp-only link: %s", only)
	}
	var onlyExtra map[string]any
	if err := json.Unmarshal([]byte(oq.Get("extra")), &onlyExtra); err != nil || onlyExtra["mode"] != "auto" {
		t.Fatalf("unexpected xhttp-only extra: %q", oq.Get("extra"))
	}
	if _, ok := onlyExtra["downloadSettings"]; ok {
		t.Fatalf("xhttp-only link must not carry downloadSettings: %+v", onlyExtra)
	}
	if got := XrayDirectClientLink(xhttpOnly, "203.0.113.10", "198.51.100.20"); got != "" {
		t.Fatalf("xhttp-only tunnel must not produce a direct link: %s", got)
	}

	// An explicit XHTTP path is kept, normalized with a leading slash.
	custom := tun
	customCfg := map[string]any{}
	for k, v := range tun.EngineConfig {
		customCfg[k] = v
	}
	customCfg["path"] = "my/custom-path"
	custom.EngineConfig = customCfg
	EnsureEngineDefaults(&custom)
	if got := str(custom.EngineConfig["path"]); got != "/my/custom-path" {
		t.Fatalf("explicit path not normalized: %q", got)
	}
	if raw, err := buildXrayServerConfig(custom, "10.210.0.2"); err != nil || !strings.Contains(string(raw), `"/my/custom-path"`) {
		t.Fatalf("custom path missing from server config: %v\n%s", err, raw)
	}
}

type recordingRunner struct {
	cmds      [][]string
	ufwActive bool
	firewalld bool
	failAllow bool
}

func (r *recordingRunner) Run(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	r.cmds = append(r.cmds, append([]string{name}, args...))
	switch name {
	case "ufw":
		if len(args) > 0 && args[0] == "status" {
			if r.ufwActive {
				return "Status: active", nil
			}
			return "Status: inactive", nil
		}
		if r.failAllow {
			return "", errors.New("permission denied")
		}
		return "", nil
	case "firewall-cmd":
		if !r.firewalld {
			return "", errors.New("FirewallD is not running")
		}
		return "running", nil
	}
	return "", errors.New("unexpected command")
}

func (r *recordingRunner) LookPath(string) (string, error) { return "", errors.New("not found") }
func (r *recordingRunner) DryRun() bool                    { return false }

func TestOpenNodeDirectPort(t *testing.T) {
	hasCmd := func(r *recordingRunner, want ...string) bool {
		for _, got := range r.cmds {
			if strings.Join(got, " ") == strings.Join(want, " ") {
				return true
			}
		}
		return false
	}

	rr := &recordingRunner{ufwActive: true}
	if note := openNodeDirectPort(context.Background(), Env{Runner: rr}, 10443); note != "ufw allowed 10443/tcp" {
		t.Fatalf("unexpected ufw note: %q", note)
	}
	if !hasCmd(rr, "ufw", "status") || !hasCmd(rr, "ufw", "allow", "10443/tcp") {
		t.Fatalf("ufw commands not issued: %v", rr.cmds)
	}

	rr = &recordingRunner{firewalld: true}
	if note := openNodeDirectPort(context.Background(), Env{Runner: rr}, 10444); note != "firewalld allowed 10444/tcp" {
		t.Fatalf("unexpected firewalld note: %q", note)
	}
	if !hasCmd(rr, "firewall-cmd", "--permanent", "--add-port=10444/tcp") || !hasCmd(rr, "firewall-cmd", "--reload") {
		t.Fatalf("firewalld commands not issued: %v", rr.cmds)
	}

	rr = &recordingRunner{}
	if note := openNodeDirectPort(context.Background(), Env{Runner: rr}, 10445); !strings.Contains(note, "open TCP 10445") {
		t.Fatalf("expected manual-open note, got %q", note)
	}

	rr = &recordingRunner{firewalld: true}
	if note := openNodeDirectPort(context.Background(), Env{Runner: rr, DryRun: true}, 10443); note != "" {
		t.Fatalf("dry-run must not touch the firewall, got %q", note)
	}
	if len(rr.cmds) != 0 {
		t.Fatalf("dry-run ran commands: %v", rr.cmds)
	}
}

func TestGenerateX25519KeyPair(t *testing.T) {
	priv, pub, err := GenerateX25519KeyPair()
	if err != nil {
		t.Fatalf("GenerateX25519KeyPair: %v", err)
	}
	// Raw X25519 keys are 32 bytes => 43 base64url characters without padding.
	if len(priv) != 43 || len(pub) != 43 || priv == pub {
		t.Fatalf("unexpected key lengths: %d %d", len(priv), len(pub))
	}
	priv2, _, _ := GenerateX25519KeyPair()
	if priv == priv2 {
		t.Fatal("key pair not random")
	}
}

func TestIfaceName(t *testing.T) {
	cases := map[string]string{
		"tun_abc123":     "svpabc123",
		"tun_ABCDEF":     "svpabcdef",
		"tun_1234567890": "svp12345678",
		"tun_":           "svp00000000",
		"tun___":         "svp00000000",
	}
	for in, want := range cases {
		got := IfaceName(in)
		if got != want {
			t.Errorf("IfaceName(%q) = %q, want %q", in, got, want)
		}
		if len(got) > 15 || !strings.HasPrefix(got, "svp") {
			t.Errorf("IfaceName(%q) = %q is not a valid Linux iface name", in, got)
		}
	}
	// Real tunnel IDs from model.NewID stay within Linux's 15-char limit.
	if got := IfaceName(model.NewID("tun")); len(got) > 15 {
		t.Errorf("generated iface name too long: %q", got)
	}
}

// scriptedRunner fakes `ip` invocations for EnsureGRE tests.
type scriptedRunner struct {
	failTunnelAdd error
	tunnelOut     string
	calls         [][]string
}

func (r *scriptedRunner) Run(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	r.calls = append(r.calls, append([]string{name}, args...))
	if name == "ip" && len(args) > 0 && args[0] == "tunnel" && r.failTunnelAdd != nil {
		return r.tunnelOut, r.failTunnelAdd
	}
	return "", nil
}

func (r *scriptedRunner) LookPath(file string) (string, error) { return file, nil }
func (r *scriptedRunner) DryRun() bool                         { return false }

func TestEnsureGREExistingTunnelHint(t *testing.T) {
	ctx := context.Background()
	// The kernel (and iproute2's ioctl path) reports EEXIST as "File exists"
	// naming the fallback device "gre0"; the error must explain the real cause.
	r := &scriptedRunner{tunnelOut: `add tunnel "gre0" failed: File exists`, failTunnelAdd: errors.New("exit status 1")}
	env := Env{DataDir: t.TempDir(), Runner: r, Role: model.RoleHub}
	err := EnsureGRE(ctx, env, "svpabc123", "203.0.113.10", "198.51.100.20", "10.210.0.1", "10.210.0.2", 0)
	if err == nil {
		t.Fatal("expected EnsureGRE to fail on File exists")
	}
	for _, want := range []string{"GRE key 0", "own GRE key", "already exists"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing hint %q", err, want)
		}
	}

	// A unique key is forwarded to `ip tunnel add ... key N`.
	r2 := &scriptedRunner{}
	env.Runner = r2
	if err := EnsureGRE(ctx, env, "svpabc123", "203.0.113.10", "198.51.100.20", "10.210.0.1", "10.210.0.2", 7); err != nil {
		t.Fatalf("EnsureGRE with key failed: %v", err)
	}
	foundKey := false
	for _, call := range r2.calls {
		if len(call) > 0 && call[0] == "ip" && len(call) > 1 && call[1] == "tunnel" {
			for i := 0; i+1 < len(call); i++ {
				if call[i] == "key" && call[i+1] == "7" {
					foundKey = true
				}
			}
		}
	}
	if !foundKey {
		t.Errorf("ip tunnel add did not receive key 7: %v", r2.calls)
	}

	// Without a key the argument is omitted.
	r3 := &scriptedRunner{}
	env.Runner = r3
	if err := EnsureGRE(ctx, env, "svpabc123", "203.0.113.10", "198.51.100.20", "10.210.0.1", "10.210.0.2", 0); err != nil {
		t.Fatalf("EnsureGRE without key failed: %v", err)
	}
	for _, call := range r3.calls {
		for _, a := range call {
			if a == "key" {
				t.Errorf("unexpected key argument for key=0: %v", call)
			}
		}
	}
}

func TestDryRunApplyStatusStopAllEngines(t *testing.T) {
	ctx := context.Background()
	engines := []string{model.EngineGREFRP, model.EngineBackhaul, model.EngineXray, model.EngineGRELink}

	for _, name := range engines {
		for _, role := range []string{model.RoleHub, model.RoleNode} {
			env := dryEnv(t, role)
			mgr := NewManager(env)
			e, ok := mgr.Engine(name)
			if !ok {
				t.Fatalf("engine %s not registered", name)
			}
			tun := baseTunnel(name)
			if name == model.EngineBackhaul {
				tun.EngineConfig = map[string]any{"transport": "wss"}
			}
			if name == model.EngineXray {
				EnsureEngineDefaults(&tun)
			}
			in := sampleInput(tun)

			msg, err := e.Apply(ctx, env, in)
			if err != nil {
				t.Fatalf("%s/%s Apply failed: %v", name, role, err)
			}
			if msg == "" {
				t.Errorf("%s/%s Apply returned empty message", name, role)
			}

			// Config artifacts must be written with the expected contents.
			cfgDir := filepath.Join(env.DataDir, "configs", tun.ID)
			switch {
			case name == model.EngineGREFRP && role == model.RoleHub:
				expectFileContains(t, filepath.Join(cfgDir, "frps.toml"), "bindPort = 7100")
			case name == model.EngineGREFRP && role == model.RoleNode:
				expectFileContains(t, filepath.Join(cfgDir, "frpc.toml"), "serverAddr = \"10.210.0.1\"")
			case name == model.EngineBackhaul && role == model.RoleHub:
				expectFileContains(t, filepath.Join(cfgDir, "backhaul-hub.toml"), "transport = \"wss\"")
				// Without an explicit target host the hub dials the foreign node's GRE IP.
				expectFileContains(t, filepath.Join(cfgDir, "backhaul-hub.toml"), `ports = ["2022=10.210.0.2:22"]`)
				for _, f := range []string{"backhaul.crt", "backhaul.key"} {
					if _, err := os.Stat(filepath.Join(cfgDir, f)); err != nil {
						t.Errorf("%s/%s: expected generated %s: %v", name, role, f, err)
					}
				}
			case name == model.EngineBackhaul && role == model.RoleNode:
				expectFileContains(t, filepath.Join(cfgDir, "backhaul-node.toml"), "remote_addr = \"10.210.0.1:7100\"")
			case name == model.EngineXray && role == model.RoleNode:
				expectFileContains(t, filepath.Join(cfgDir, "xray.json"), `"port": 10443`)
				expectFileContains(t, filepath.Join(cfgDir, "xray.json"), `"listen": "10.210.0.2"`)
			}

			st, err := e.Status(ctx, env, in)
			if err != nil {
				t.Fatalf("%s/%s Status error: %v", name, role, err)
			}
			if !st.Active || st.State != model.StatusRunning {
				t.Errorf("%s/%s expected running after apply, got %+v", name, role, st)
			}
			if st.CheckedAt.IsZero() {
				t.Errorf("%s/%s status missing timestamp", name, role)
			}

			// Hub in-process relays must target the foreign GRE address.
			if role == model.RoleHub && (name == model.EngineXray || name == model.EngineGRELink) {
				component := "xray-relay"
				if name == model.EngineGRELink {
					component = "link-relay"
				}
				key := procKey(env, tun.ID, component)
				if !env.Relays.Active(key) {
					t.Errorf("%s/%s relay %s not active", name, role, key)
				}
				wantTarget := "10.210.0.2:" + strconv.Itoa(tun.TargetPort)
				if got := env.Relays.Target(key); got != wantTarget {
					t.Errorf("%s/%s relay target = %q, want %q", name, role, got, wantTarget)
				}
			}

			// A dry-run helper process must be recorded for process-based engines.
			if name != model.EngineGRELink && name != model.EngineXray || (name == model.EngineXray && role == model.RoleNode) {
				component := "backhaul"
				switch name {
				case model.EngineGREFRP:
					component = "frps"
					if role == model.RoleNode {
						component = "frpc"
					}
				case model.EngineXray:
					component = "xray"
				}
				key := procKey(env, tun.ID, component)
				if !env.Procs.Running(key) {
					t.Errorf("%s/%s process %s not running after apply", name, role, key)
				}
				if _, err := os.Stat(env.Procs.LogPath(key)); err != nil {
					t.Errorf("%s/%s log file missing: %v", name, role, err)
				}
			}

			// Node-side Xray must not start the hub relay and vice versa.
			if name == model.EngineXray && role == model.RoleNode && env.Relays.Active(procKey(env, tun.ID, "xray-relay")) {
				t.Error("node should not create hub relay")
			}
			if name == model.EngineXray && role == model.RoleHub && env.Procs.Running(procKey(env, tun.ID, "xray")) {
				t.Error("hub should not start xray process")
			}

			if err := e.Stop(ctx, env, in); err != nil {
				t.Fatalf("%s/%s Stop failed: %v", name, role, err)
			}
			after, err := e.Status(ctx, env, in)
			if err != nil {
				t.Fatalf("%s/%s Status after stop: %v", name, role, err)
			}
			if after.Active || after.State != model.StatusStopped {
				t.Errorf("%s/%s expected stopped after stop, got %+v", name, role, after)
			}
		}
	}
}

func TestManagerApplyAndShutdown(t *testing.T) {
	ctx := context.Background()
	env := dryEnv(t, model.RoleHub)
	env.Settings.PublicIP = "203.0.113.10"
	mgr := NewManager(env)
	infos := mgr.EngineInfos()
	if len(infos) != 5 {
		t.Fatalf("expected 5 engines, got %d", len(infos))
	}
	seen := map[string]bool{}
	for _, info := range infos {
		if info.Name == "" || info.Label == "" || len(info.Protocols) == 0 {
			t.Errorf("incomplete engine info: %+v", info)
		}
		if !info.Ready {
			t.Errorf("engine %s should be ready in dry-run: %s", info.Name, info.ReadyNote)
		}
		seen[info.Name] = true
	}
	for _, name := range []string{"gre-frp", "backhaul", "xray", "gre-link", "sarab"} {
		if !seen[name] {
			t.Errorf("engine %s missing from EngineInfos", name)
		}
	}

	tun := baseTunnel(model.EngineGRELink)
	in := sampleInput(tun)
	st, err := mgr.Apply(ctx, in)
	if err != nil || !st.Active || st.State != model.StatusRunning {
		t.Fatalf("manager apply: %+v %v", st, err)
	}
	if _, ok := mgr.LastStatus(tun.ID); !ok {
		t.Fatal("LastStatus missing after apply")
	}
	// Unknown engine must fail cleanly.
	bad := in
	bad.Tunnel.Engine = "unknown"
	if _, err := mgr.Apply(ctx, bad); err == nil {
		t.Fatal("unknown engine accepted")
	}
	if st := mgr.Status(ctx, bad); st.State != model.StatusError {
		t.Fatalf("expected error status for unknown engine, got %+v", st)
	}
	mgr.Shutdown()
	if env.Relays.Active(procKey(env, tun.ID, "link-relay")) {
		t.Fatal("Shutdown did not stop relays")
	}
}

func TestRelayManagerActiveFalseAfterListenerCloses(t *testing.T) {
	m := NewRelayManager(false)
	if err := m.Ensure("relay-test", "127.0.0.1:0", "127.0.0.1:9"); err != nil {
		t.Fatalf("Ensure relay: %v", err)
	}
	defer m.Stop("relay-test")
	if !m.Active("relay-test") {
		t.Fatal("fresh relay should be active")
	}
	m.mu.Lock()
	h := m.relays["relay-test"]
	m.mu.Unlock()
	if h == nil || h.ln == nil {
		t.Fatal("relay listener missing")
	}
	if err := h.ln.Close(); err != nil {
		t.Fatalf("close listener: %v", err)
	}
	deadline := time.Now().Add(time.Second)
	for m.Active("relay-test") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if m.Active("relay-test") {
		t.Fatal("relay still reported active after listener closed")
	}
}

func TestXrayManagedNodeApplyStopsLeftoverLocalProcess(t *testing.T) {
	ctx := context.Background()
	env := dryEnv(t, model.RoleNode)
	tun := baseTunnel(model.EngineXray)
	tun.EngineConfig = map[string]any{"xui_managed": true}
	key := procKey(env, tun.ID, "xray")
	if err := env.Procs.Start(ctx, key, filepath.Join(env.DataDir, "xray.log"), "xray"); err != nil {
		t.Fatalf("start fake leftover xray: %v", err)
	}
	if !env.Procs.Running(key) {
		t.Fatal("fake leftover xray should be running")
	}
	e := &XrayEngine{}
	msg, err := e.Apply(ctx, env, sampleInput(tun))
	if err != nil {
		t.Fatalf("managed apply: %v", err)
	}
	if env.Procs.Running(key) {
		t.Fatal("managed apply must stop the leftover local xray process to free the old port")
	}
	if !strings.Contains(msg, "10443") {
		t.Fatalf("unexpected managed apply message: %q", msg)
	}
}

func expectFileContains(t *testing.T, path, want string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Errorf("expected file %s: %v", path, err)
		return
	}
	if !strings.Contains(string(raw), want) {
		t.Errorf("file %s does not contain %q:\n%s", path, want, raw)
	}
}
