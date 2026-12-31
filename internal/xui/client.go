package xui

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/randutil"
	"speedvpntunell/internal/validate"
)

// Client is a 3x-ui panel API client
type Client struct {
	baseURL     string
	username    string
	password    string
	webBasePath string
	httpClient  *http.Client
	cookieJar   *cookiejar.Jar
	lastLogin   time.Time
	token       string
}

// NewClient creates a new 3x-ui API client
func NewClient(baseURL, username, password, webBasePath string) (*Client, error) {
	if err := validate.URL(baseURL); err != nil {
		return nil, fmt.Errorf("invalid base URL: %w", err)
	}
	baseURL = strings.TrimRight(baseURL, "/")
	webBasePath = strings.Trim(webBasePath, "/")
	if webBasePath != "" {
		webBasePath = "/" + webBasePath
	}

	jar, _ := cookiejar.New(nil)
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // 3x-ui often uses self-signed
		Proxy:           http.ProxyFromEnvironment,
	}
	client := &http.Client{
		Transport: transport,
		Jar:       jar,
		Timeout:   30 * time.Second,
	}

	return &Client{
		baseURL:     baseURL,
		username:    username,
		password:    password,
		webBasePath: webBasePath,
		httpClient:  client,
		cookieJar:   jar,
	}, nil
}

// Login authenticates with the 3x-ui panel
func (c *Client) Login(ctx context.Context) error {
	if time.Since(c.lastLogin) < 5*time.Minute && c.token != "" {
		return nil // cached session
	}

	loginURL := c.baseURL + c.webBasePath + "/login"
	payload := map[string]string{
		"username": c.username,
		"password": c.password,
	}
	body, _ := json.Marshal(payload)

	req, err := http.NewRequestWithContext(ctx, "POST", loginURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("login request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("login failed with status %d", resp.StatusCode)
	}

	var result model.XUILoginResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("decode login response: %w", err)
	}

	if !result.Success {
		return fmt.Errorf("login failed: %s", result.Msg)
	}

	// 3x-ui sets the session as an HTTP cookie (the JSON "obj" is usually
	// null). Keep the cookie name/value so a fresh client can replay it even
	// when the cookie jar does not match the request URL (for example when
	// WebBasePath was configured separately from the base URL).
	c.token = ""
	for _, ck := range resp.Cookies() {
		if ck.Value == "" {
			continue
		}
		c.token = ck.Name + "=" + ck.Value
		break
	}
	if c.token == "" && result.Obj != "" {
		c.token = "session=" + result.Obj
	}
	c.lastLogin = time.Now()
	return nil
}

// ensureLoggedIn ensures we have a valid session
func (c *Client) ensureLoggedIn(ctx context.Context) error {
	if c.token == "" || time.Since(c.lastLogin) > 30*time.Minute {
		return c.Login(ctx)
	}
	return nil
}

// doRequest performs an authenticated request
func (c *Client) doRequest(ctx context.Context, method, path string, body interface{}) (*http.Response, error) {
	if err := c.ensureLoggedIn(ctx); err != nil {
		return nil, err
	}

	var buf io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		buf = bytes.NewReader(b)
	}

	url := c.baseURL + c.webBasePath + path
	req, err := http.NewRequestWithContext(ctx, method, url, buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if c.token != "" && !c.hasJarSession(url) {
		req.Header.Set("Cookie", c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}

	// Handle session expiry
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		c.token = ""
		c.lastLogin = time.Time{}
		return nil, errors.New("session expired")
	}

	return resp, nil
}

func (c *Client) hasJarSession(rawURL string) bool {
	if c.cookieJar == nil {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	for _, ck := range c.cookieJar.Cookies(u) {
		if ck.Name == "session" || ck.Name == "3x-ui" || ck.Value != "" {
			return true
		}
	}
	return false
}

// ──────────────────────────────────────────────────────────────
// Inbound Management
// ──────────────────────────────────────────────────────────────

// ListInbounds returns all inbounds
func (c *Client) ListInbounds(ctx context.Context) ([]model.XUIInbound, error) {
	resp, err := c.doRequest(ctx, "GET", "/panel/api/inbounds/list", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result model.XUIAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	if !result.Success {
		return nil, fmt.Errorf("list inbounds failed: %s", result.Msg)
	}

	// The obj is an array of inbounds
	inboundBytes, _ := json.Marshal(result.Obj)
	var inbounds []model.XUIInbound
	if err := json.Unmarshal(inboundBytes, &inbounds); err != nil {
		return nil, fmt.Errorf("decode inbounds: %w", err)
	}
	return inbounds, nil
}

// GetInbound returns a specific inbound by ID
func (c *Client) GetInbound(ctx context.Context, id int64) (*model.XUIInbound, error) {
	resp, err := c.doRequest(ctx, "GET", fmt.Sprintf("/panel/api/inbounds/get/%d", id), nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result model.XUIAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	if !result.Success {
		return nil, fmt.Errorf("get inbound failed: %s", result.Msg)
	}

	inboundBytes, _ := json.Marshal(result.Obj)
	var inbound model.XUIInbound
	if err := json.Unmarshal(inboundBytes, &inbound); err != nil {
		return nil, fmt.Errorf("decode inbound: %w", err)
	}
	return &inbound, nil
}

// AddInbound creates a new inbound
func (c *Client) AddInbound(ctx context.Context, inbound *model.XUIInbound) (int64, error) {
	payload := map[string]interface{}{
		"port":           inbound.Port,
		"protocol":       inbound.Protocol,
		"tag":            inbound.Tag,
		"listen":         inbound.Listen,
		"remark":         inbound.Remark,
		"enable":         inbound.Enable,
		"settings":       inbound.Settings,
		"streamSettings": inbound.StreamSettings,
		"sniffing":       inbound.Sniffing,
		"allocate":       inbound.Allocate,
	}

	resp, err := c.doRequest(ctx, "POST", "/panel/api/inbounds/add", payload)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	var result model.XUIAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return 0, err
	}

	if !result.Success {
		return 0, fmt.Errorf("add inbound failed: %s", result.Msg)
	}

	// 3x-ui returns the created inbound object (legacy) or its numeric ID.
	var id int64
	switch v := result.Obj.(type) {
	case float64:
		id = int64(v)
	case int64:
		id = v
	case string:
		fmt.Sscanf(v, "%d", &id)
	case map[string]interface{}:
		if n, ok := v["id"].(float64); ok {
			id = int64(n)
		}
	}
	return id, nil
}

// UpdateInbound updates an existing inbound
func (c *Client) UpdateInbound(ctx context.Context, id int64, inbound *model.XUIInbound) error {
	payload := map[string]interface{}{
		"id":             id,
		"port":           inbound.Port,
		"protocol":       inbound.Protocol,
		"tag":            inbound.Tag,
		"listen":         inbound.Listen,
		"remark":         inbound.Remark,
		"enable":         inbound.Enable,
		"settings":       inbound.Settings,
		"streamSettings": inbound.StreamSettings,
		"sniffing":       inbound.Sniffing,
		"allocate":       inbound.Allocate,
	}

	resp, err := c.doRequest(ctx, "POST", fmt.Sprintf("/panel/api/inbounds/update/%d", id), payload)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var result model.XUIAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return err
	}

	if !result.Success {
		return fmt.Errorf("update inbound failed: %s", result.Msg)
	}
	return nil
}

// DeleteInbound deletes an inbound
func (c *Client) DeleteInbound(ctx context.Context, id int64) error {
	resp, err := c.doRequest(ctx, "POST", fmt.Sprintf("/panel/api/inbounds/del/%d", id), nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var result model.XUIAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return err
	}

	if !result.Success {
		return fmt.Errorf("delete inbound failed: %s", result.Msg)
	}
	return nil
}

// ──────────────────────────────────────────────────────────────
// Client Management (within an inbound)
// ──────────────────────────────────────────────────────────────

func clientPayload(client *model.XUIClient) map[string]interface{} {
	return map[string]interface{}{
		"id":         client.ID,
		"email":      client.Email,
		"enable":     client.Enable,
		"expiryTime": client.ExpiryTime,
		"totalGB":    client.TotalGB,
		"reset":      client.Reset,
		"subId":      client.SubID,
		"flow":       client.Flow,
		"limitIp":    0,
		"tgId":       "",
		"comment":    "",
	}
}

// AddClient adds a client to an inbound. It uses the 3x-ui v2 endpoint
// (POST /panel/api/inbounds/addClient with id + JSON-encoded settings) and
// falls back to the v3 /panel/api/clients/add endpoint when that route is gone.
func (c *Client) AddClient(ctx context.Context, inboundID int64, client *model.XUIClient) error {
	settingsBytes, _ := json.Marshal(map[string]interface{}{"clients": []map[string]interface{}{clientPayload(client)}})
	payload := map[string]interface{}{
		"id":       inboundID,
		"settings": string(settingsBytes),
	}
	resp, err := c.doRequest(ctx, "POST", "/panel/api/inbounds/addClient", payload)
	if err != nil {
		return err
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var result model.XUIAPIResponse
	_ = json.Unmarshal(body, &result)
	if resp.StatusCode == http.StatusOK && result.Success {
		return nil
	}
	legacyErr := fmt.Errorf("add client failed: %s", firstNonEmpty(result.Msg, resp.Status))
	// 3x-ui v3 removed addClient from the inbounds controller.
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		v3Body := map[string]interface{}{
			"email":      client.Email,
			"id":         client.ID,
			"flow":       client.Flow,
			"enable":     client.Enable,
			"expiryTime": client.ExpiryTime,
			"totalGB":    client.TotalGB,
			"subId":      client.SubID,
			"inboundIds": []int64{inboundID},
		}
		v3Resp, v3Err := c.doRequest(ctx, "POST", "/panel/api/clients/add", v3Body)
		if v3Err == nil {
			defer v3Resp.Body.Close()
			var v3Result model.XUIAPIResponse
			_ = json.NewDecoder(v3Resp.Body).Decode(&v3Result)
			if v3Resp.StatusCode == http.StatusOK && v3Result.Success {
				return nil
			}
			if v3Result.Msg != "" {
				return fmt.Errorf("add client failed: %s", v3Result.Msg)
			}
		}
	}
	return legacyErr
}

// GetClient gets a client from an inbound by email
func (c *Client) GetClient(ctx context.Context, inboundID int64, email string) (*model.XUIClient, error) {
	inbound, err := c.GetInbound(ctx, inboundID)
	if err != nil {
		return nil, err
	}

	// Parse settings to find client
	var settings struct {
		Clients []model.XUIClient `json:"clients"`
	}
	if err := json.Unmarshal([]byte(inbound.Settings), &settings); err != nil {
		return nil, err
	}

	for _, client := range settings.Clients {
		if client.Email == email {
			return &client, nil
		}
	}
	return nil, fmt.Errorf("client not found: %s", email)
}

// UpdateClient updates a client in an inbound (3x-ui v2 endpoint, with a v3
// fallback).
func (c *Client) UpdateClient(ctx context.Context, inboundID int64, client *model.XUIClient) error {
	return c.UpdateClientByID(ctx, inboundID, client.ID, client)
}

// UpdateClientByID replaces the client whose current UUID is oldClientID with
// the supplied payload. 3x-ui v2 identifies the client by its previous UUID in
// the URL, so rotating a tunnel's UUID requires passing the old one here.
func (c *Client) UpdateClientByID(ctx context.Context, inboundID int64, oldClientID string, client *model.XUIClient) error {
	if strings.TrimSpace(oldClientID) == "" {
		oldClientID = client.ID
	}
	settingsBytes, _ := json.Marshal(map[string]interface{}{"clients": []map[string]interface{}{clientPayload(client)}})
	payload := map[string]interface{}{
		"id":       inboundID,
		"settings": string(settingsBytes),
	}
	// v2 looks the client up by its UUID in the URL path.
	resp, err := c.doRequest(ctx, "POST", "/panel/api/inbounds/updateClient/"+url.PathEscape(oldClientID), payload)
	if err != nil {
		return err
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var result model.XUIAPIResponse
	_ = json.Unmarshal(body, &result)
	if resp.StatusCode == http.StatusOK && result.Success {
		return nil
	}
	legacyErr := fmt.Errorf("update client failed: %s", firstNonEmpty(result.Msg, resp.Status))
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		v3Body := map[string]interface{}{
			"email":      client.Email,
			"id":         client.ID,
			"flow":       client.Flow,
			"enable":     client.Enable,
			"expiryTime": client.ExpiryTime,
			"totalGB":    client.TotalGB,
			"subId":      client.SubID,
			"inboundIds": []int64{inboundID},
		}
		v3Resp, v3Err := c.doRequest(ctx, "POST", "/panel/api/clients/update", v3Body)
		if v3Err == nil {
			defer v3Resp.Body.Close()
			var v3Result model.XUIAPIResponse
			_ = json.NewDecoder(v3Resp.Body).Decode(&v3Result)
			if v3Resp.StatusCode == http.StatusOK && v3Result.Success {
				return nil
			}
			if v3Result.Msg != "" {
				return fmt.Errorf("update client failed: %s", v3Result.Msg)
			}
		}
	}
	return legacyErr
}

// DeleteClient removes a client from an inbound.
func (c *Client) DeleteClient(ctx context.Context, inboundID int64, clientID string) error {
	resp, err := c.doRequest(ctx, "POST", fmt.Sprintf("/panel/api/inbounds/%d/delClient/%s", inboundID, url.PathEscape(clientID)), nil)
	if err != nil {
		return err
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var result model.XUIAPIResponse
	_ = json.Unmarshal(body, &result)
	if resp.StatusCode == http.StatusOK && result.Success {
		return nil
	}
	legacyErr := fmt.Errorf("delete client failed: %s", firstNonEmpty(result.Msg, resp.Status))
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed {
		// v3 deletes by client UUID: DELETE /panel/api/clients/del with {"id": ...}
		v3Body := map[string]interface{}{"id": clientID}
		v3Resp, v3Err := c.doRequest(ctx, "DELETE", "/panel/api/clients/del", v3Body)
		if v3Err == nil {
			defer v3Resp.Body.Close()
			var v3Result model.XUIAPIResponse
			_ = json.NewDecoder(v3Resp.Body).Decode(&v3Result)
			if v3Resp.StatusCode == http.StatusOK && v3Result.Success {
				return nil
			}
		}
	}
	return legacyErr
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// ──────────────────────────────────────────────────────────────
// Traffic & Stats
// ──────────────────────────────────────────────────────────────

// GetInboundStats gets traffic stats for an inbound
func (c *Client) GetInboundStats(ctx context.Context, inboundID int64) (*model.XUIInboundStats, error) {
	resp, err := c.doRequest(ctx, "GET", fmt.Sprintf("/panel/api/inbounds/get/%d", inboundID), nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result model.XUIAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	if !result.Success {
		return nil, fmt.Errorf("get inbound stats failed: %s", result.Msg)
	}

	inboundBytes, _ := json.Marshal(result.Obj)
	var inbound model.XUIInbound
	if err := json.Unmarshal(inboundBytes, &inbound); err != nil {
		return nil, err
	}
	return &inbound.Stats, nil
}

// GetSystemStats gets system-wide stats
func (c *Client) GetSystemStats(ctx context.Context) (map[string]interface{}, error) {
	resp, err := c.doRequest(ctx, "GET", "/panel/api/server/status", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result model.XUIAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	if !result.Success {
		return nil, fmt.Errorf("get system stats failed: %s", result.Msg)
	}

	var stats map[string]interface{}
	statsBytes, _ := json.Marshal(result.Obj)
	json.Unmarshal(statsBytes, &stats)
	return stats, nil
}

// ──────────────────────────────────────────────────────────────
// Helper: Build VLESS XHTTP Inbound for Direct Download
// ──────────────────────────────────────────────────────────────

// BuildVLESSXHTTPInbound creates a VLESS XHTTP inbound config for direct download.
// Deprecated: kept for callers that only need a standalone XHTTP inbound.
func BuildVLESSXHTTPInbound(port int, remark, domain, path string, downloadConfig *model.DownloadConfig, realityConfig *RealityConfig) (*model.XUIInbound, error) {
	spec := InboundSpec{
		Port:       port,
		Protocol:   "vless",
		Tag:        "speedvpn-" + remark,
		Remark:     remark,
		Email:      "speedvpn-" + remark,
		ClientUUID: generateUUID(),
		SubID:      "svp" + randutil.Hex(8),
		XHTTP:      true,
		Path:       path,
		Host:       domain,
		Mode:       "auto",
		SNI:        realityConfig.ServerName,
		Dest:       realityConfig.Dest,
		PrivateKey: realityConfig.PrivateKey,
		PublicKey:  realityConfig.PublicKey,
		ShortID:    realityConfig.ShortID,
		SpiderX:    realityConfig.SpiderX,
	}
	client := clientFromSpec(spec)
	return buildVLESSInbound(spec, []map[string]interface{}{client})
}

// RealityConfig holds REALITY configuration
type RealityConfig struct {
	Dest       string // destination server:port
	ServerName string // SNI
	PrivateKey string
	PublicKey  string
	ShortID    string
	SpiderX    string
}

// InboundSpec describes the VLESS+REALITY inbound to locate or create in 3x-ui.
type InboundSpec struct {
	PreferredID int64  // explicit inbound ID from settings (0 = auto)
	Tag         string // our tag (may be rewritten by 3x-ui v2)
	Remark      string // remark used to find our own inbound on v2
	Port        int
	Protocol    string
	Email       string
	ClientUUID  string
	Flow        string
	SubID       string
	XHTTP       bool
	Path        string
	Host        string
	Mode        string
	SNI         string
	Dest        string
	PrivateKey  string
	PublicKey   string
	ShortID     string
	SpiderX     string
}

// EnsureResult reports what EnsureInbound found or created.
type EnsureResult struct {
	InboundID   int64             `json:"inbound_id"`
	Inbound     *model.XUIInbound `json:"inbound,omitempty"`
	Created     bool              `json:"created"`
	Updated     bool              `json:"updated"`
	ClientEmail string            `json:"client_email"`
	ClientID    string            `json:"client_id"`
	ClientAdded bool              `json:"client_added"`
}

func clientFromSpec(spec InboundSpec) map[string]interface{} {
	flow := spec.Flow
	if spec.XHTTP {
		flow = ""
	}
	subID := spec.SubID
	if subID == "" {
		subID = "svp" + randutil.Hex(8)
	}
	return map[string]interface{}{
		"id":         spec.ClientUUID,
		"flow":       flow,
		"email":      spec.Email,
		"limitIp":    0,
		"totalGB":    0,
		"expiryTime": 0,
		"enable":     true,
		"tgId":       "",
		"subId":      subID,
		"comment":    "speedvpntunell",
		"reset":      0,
	}
}

func buildVLESSInbound(spec InboundSpec, clients []map[string]interface{}) (*model.XUIInbound, error) {
	if spec.Port < 1 || spec.Port > 65535 {
		return nil, errors.New("invalid inbound port")
	}
	if spec.SNI == "" || spec.PrivateKey == "" || spec.ShortID == "" {
		return nil, errors.New("reality settings are incomplete")
	}
	proto := strings.ToLower(strings.TrimSpace(spec.Protocol))
	if proto == "" {
		proto = "vless"
	}
	if proto != "vless" {
		return nil, fmt.Errorf("unsupported inbound protocol %q (only vless is supported)", proto)
	}
	if len(clients) == 0 {
		clients = []map[string]interface{}{clientFromSpec(spec)}
	}
	settingsJSON, _ := json.Marshal(map[string]interface{}{
		"clients":    clients,
		"decryption": "none",
		"fallbacks":  []interface{}{},
	})
	dest := strings.TrimSpace(spec.Dest)
	if dest == "" {
		dest = spec.SNI + ":443"
	} else if !strings.Contains(dest, ":") {
		dest += ":443"
	}
	reality := map[string]interface{}{
		"show":        false,
		"xver":        0,
		"dest":        dest,
		"serverNames": []string{spec.SNI},
		"privateKey":  spec.PrivateKey,
		"shortIds":    []string{spec.ShortID},
	}
	stream := map[string]interface{}{
		"security":        "reality",
		"realitySettings": reality,
	}
	if spec.XHTTP {
		path := strings.TrimSpace(spec.Path)
		if path == "" {
			path = "/xhttp"
		}
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		mode := strings.TrimSpace(spec.Mode)
		if mode == "" {
			mode = "auto"
		}
		host := strings.TrimSpace(spec.Host)
		if host == "" {
			host = spec.SNI
		}
		stream["network"] = "xhttp"
		stream["xhttpSettings"] = map[string]interface{}{
			"host":              host,
			"path":              path,
			"mode":              mode,
			"headerType":        "none",
			"maxUploadSize":     1000000,
			"minUploadInterval": 30,
		}
	} else {
		stream["network"] = "tcp"
		stream["tcpSettings"] = map[string]interface{}{
			"header":              map[string]interface{}{"type": "none"},
			"acceptProxyProtocol": false,
		}
	}
	streamJSON, _ := json.Marshal(stream)
	sniffingJSON, _ := json.Marshal(map[string]interface{}{
		"enabled":      true,
		"destOverride": []string{"http", "tls", "quic"},
		"routeOnly":    false,
	})
	allocateJSON, _ := json.Marshal(map[string]interface{}{
		"strategy":    "always",
		"refresh":     5,
		"concurrency": 3,
	})
	tag := strings.TrimSpace(spec.Tag)
	if tag == "" {
		tag = "speedvpn-" + strings.TrimPrefix(strings.TrimSpace(spec.Remark), "speedvpn-")
	}
	return &model.XUIInbound{
		Port:           spec.Port,
		Protocol:       proto,
		Tag:            tag,
		Listen:         "0.0.0.0",
		Remark:         spec.Remark,
		Enable:         true,
		Settings:       string(settingsJSON),
		StreamSettings: string(streamJSON),
		Sniffing:       string(sniffingJSON),
		Allocate:       string(allocateJSON),
	}, nil
}

// BuildInbound builds a VLESS+REALITY inbound from spec (TCP or XHTTP).
func BuildInbound(spec InboundSpec) (*model.XUIInbound, error) {
	if spec.ClientUUID == "" {
		spec.ClientUUID = generateUUID()
	}
	if spec.SubID == "" {
		spec.SubID = "svp" + randutil.Hex(8)
	}
	return buildVLESSInbound(spec, nil)
}

func parseInboundClients(settings string) []map[string]interface{} {
	var doc struct {
		Clients []map[string]interface{} `json:"clients"`
	}
	if err := json.Unmarshal([]byte(settings), &doc); err != nil {
		return nil
	}
	return doc.Clients
}

func sameJSON(a, b string) bool {
	var av, bv interface{}
	if json.Unmarshal([]byte(a), &av) != nil || json.Unmarshal([]byte(b), &bv) != nil {
		return a == b
	}
	ab, _ := json.Marshal(av)
	bb, _ := json.Marshal(bv)
	return bytes.Equal(ab, bb)
}

// EnsureInbound locates the inbound belonging to a tunnel (by explicit ID, tag
// or remark) or creates it automatically in 3x-ui, then makes sure the tunnel's
// client exists inside it with the matching UUID/flow. This is the fallback that
// keeps tunnel creation working when the configured inbound is missing.
func (c *Client) EnsureInbound(ctx context.Context, spec InboundSpec) (*EnsureResult, error) {
	if spec.Port < 1 || spec.Port > 65535 {
		return nil, errors.New("invalid inbound port")
	}
	if spec.ClientUUID == "" {
		spec.ClientUUID = generateUUID()
	}
	if spec.SubID == "" {
		spec.SubID = "svp" + randutil.Hex(8)
	}
	res := &EnsureResult{ClientEmail: spec.Email, ClientID: spec.ClientUUID}

	inbounds, err := c.ListInbounds(ctx)
	if err != nil {
		return nil, err
	}
	var found *model.XUIInbound
	if spec.PreferredID > 0 {
		for i := range inbounds {
			if inbounds[i].ID == spec.PreferredID {
				found = &inbounds[i]
				break
			}
		}
		if found == nil {
			if inb, gerr := c.GetInbound(ctx, spec.PreferredID); gerr == nil && inb != nil && inb.ID > 0 {
				found = inb
			}
		}
	}
	owned := false
	if found == nil {
		for i := range inbounds {
			match := (spec.Tag != "" && inbounds[i].Tag == spec.Tag) ||
				(spec.Remark != "" && inbounds[i].Remark == spec.Remark)
			if match {
				found = &inbounds[i]
				owned = true
				break
			}
		}
	} else if found.Remark == spec.Remark || found.Tag == spec.Tag {
		owned = true
	}

	desired, err := buildVLESSInbound(spec, nil)
	if err != nil {
		return nil, err
	}
	desiredClient := clientFromSpec(spec)

	if found == nil {
		// Fallback: create the missing inbound automatically.
		desired.Tag = spec.Tag
		id, aerr := c.AddInbound(ctx, desired)
		if aerr != nil {
			// Last resort: maybe another process created it concurrently.
			list2, lerr := c.ListInbounds(ctx)
			if lerr == nil {
				for i := range list2 {
					if (spec.Tag != "" && list2[i].Tag == spec.Tag) || (spec.Remark != "" && list2[i].Remark == spec.Remark) {
						found = &list2[i]
						break
					}
				}
			}
			if found == nil {
				return nil, aerr
			}
		} else {
			if id == 0 {
				list2, _ := c.ListInbounds(ctx)
				for i := range list2 {
					if (spec.Tag != "" && list2[i].Tag == spec.Tag) || (spec.Remark != "" && list2[i].Remark == spec.Remark) {
						id = list2[i].ID
						found = &list2[i]
						break
					}
				}
			}
			if found == nil {
				if inb, gerr := c.GetInbound(ctx, id); gerr == nil && inb != nil && inb.ID > 0 {
					found = inb
				}
			}
			if found == nil && id > 0 {
				found = &model.XUIInbound{ID: id, Port: spec.Port, Protocol: desired.Protocol, Tag: desired.Tag, Remark: spec.Remark, Settings: desired.Settings, StreamSettings: desired.StreamSettings}
			}
			res.Created = true
		}
	}

	if found == nil {
		return nil, errors.New("3x-ui did not return the created inbound")
	}
	res.Inbound = found
	res.InboundID = found.ID

	// Tunnel-owned inbounds follow the tunnel's current port/stream settings.
	if owned {
		existingClients := parseInboundClients(found.Settings)
		merged := make([]map[string]interface{}, 0, len(existingClients)+1)
		replaced := false
		for _, cl := range existingClients {
			if strField(cl, "email") == spec.Email {
				merged = append(merged, desiredClient)
				replaced = true
				continue
			}
			merged = append(merged, cl)
		}
		if !replaced {
			merged = append(merged, desiredClient)
		}
		desiredMerged, berr := buildVLESSInbound(spec, merged)
		if berr != nil {
			return nil, berr
		}
		desiredMerged.ID = found.ID
		desiredMerged.Tag = found.Tag
		if desiredMerged.Tag == "" {
			desiredMerged.Tag = spec.Tag
		}
		changed := found.Port != desiredMerged.Port ||
			!sameJSON(found.StreamSettings, desiredMerged.StreamSettings) ||
			found.Protocol != desiredMerged.Protocol
		if changed {
			if uerr := c.UpdateInbound(ctx, found.ID, desiredMerged); uerr != nil {
				return nil, uerr
			}
			res.Updated = true
			found = desiredMerged
			res.Inbound = found
		}
	}

	// Ensure the client exists with the tunnel's UUID and flow.
	clients := parseInboundClients(found.Settings)
	var current *model.XUIClient
	for i := range clients {
		raw, _ := json.Marshal(clients[i])
		var cl model.XUIClient
		if json.Unmarshal(raw, &cl) == nil && cl.Email == spec.Email {
			current = &cl
			break
		}
	}
	wantFlow := spec.Flow
	if spec.XHTTP {
		wantFlow = ""
	}
	if current == nil {
		client := &model.XUIClient{
			ID:     spec.ClientUUID,
			Email:  spec.Email,
			Enable: true,
			SubID:  firstNonEmpty(spec.SubID, "svp"+randutil.Hex(8)),
			Flow:   wantFlow,
		}
		if err := c.AddClient(ctx, found.ID, client); err != nil {
			return nil, err
		}
		res.ClientAdded = true
		res.ClientID = client.ID
		return res, nil
	}
	if current.ID != spec.ClientUUID || current.Flow != wantFlow || !current.Enable {
		updated := *current
		updated.ID = spec.ClientUUID
		updated.Flow = wantFlow
		updated.Enable = true
		if updated.SubID == "" {
			updated.SubID = firstNonEmpty(spec.SubID, "svp"+randutil.Hex(8))
		}
		if err := c.UpdateClientByID(ctx, found.ID, current.ID, &updated); err != nil {
			return nil, err
		}
		res.ClientAdded = true
		res.ClientID = updated.ID
	}
	return res, nil
}

func strField(m map[string]interface{}, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

// generateUUID returns a random RFC 4122 version 4 UUID.
func generateUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return randutil.UUIDv4()
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ParseClientID extracts the 3x-ui client identifier from a path/query value and
// validates its shape (UUID or printable token without path separators).
func ParseClientID(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return true
}

// ParseInboundID parses a numeric inbound ID from a string.
func ParseInboundID(s string) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}
