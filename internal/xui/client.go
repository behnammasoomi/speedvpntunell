package xui

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/validate"
)

// Client is a 3x-ui panel API client
type Client struct {
	baseURL      string
	username     string
	password     string
	webBasePath  string
	httpClient   *http.Client
	cookieJar    *cookiejar.Jar
	lastLogin    time.Time
	token        string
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

	// Extract cookie from response
	c.token = result.Obj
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
	if c.token != "" {
		req.Header.Set("Cookie", "session="+c.token)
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
		"port":            inbound.Port,
		"protocol":        inbound.Protocol,
		"tag":             inbound.Tag,
		"listen":          inbound.Listen,
		"remark":          inbound.Remark,
		"enable":          inbound.Enable,
		"settings":        inbound.Settings,
		"streamSettings":  inbound.StreamSettings,
		"sniffing":        inbound.Sniffing,
		"allocate":        inbound.Allocate,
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

	// Response obj contains the new inbound ID
	var id int64
	switch v := result.Obj.(type) {
	case float64:
		id = int64(v)
	case int64:
		id = v
	case string:
		fmt.Sscanf(v, "%d", &id)
	}
	return id, nil
}

// UpdateInbound updates an existing inbound
func (c *Client) UpdateInbound(ctx context.Context, id int64, inbound *model.XUIInbound) error {
	payload := map[string]interface{}{
		"id":              id,
		"port":            inbound.Port,
		"protocol":        inbound.Protocol,
		"tag":             inbound.Tag,
		"listen":          inbound.Listen,
		"remark":          inbound.Remark,
		"enable":          inbound.Enable,
		"settings":        inbound.Settings,
		"streamSettings":  inbound.StreamSettings,
		"sniffing":        inbound.Sniffing,
		"allocate":        inbound.Allocate,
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

// AddClient adds a client to an inbound
func (c *Client) AddClient(ctx context.Context, inboundID int64, client *model.XUIClient) error {
	settings := map[string]interface{}{
		"clients": []map[string]interface{}{
			{
				"id":          client.ID,
				"email":       client.Email,
				"enable":      client.Enable,
				"expiryTime":  client.ExpiryTime,
				"totalGB":     client.TotalGB,
				"reset":       client.Reset,
				"subId":       client.SubID,
				"flow":        client.Flow,
			},
		},
	}

	resp, err := c.doRequest(ctx, "POST", fmt.Sprintf("/panel/api/inbounds/addClient/%d", inboundID), settings)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var result model.XUIAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return err
	}

	if !result.Success {
		return fmt.Errorf("add client failed: %s", result.Msg)
	}
	return nil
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

// UpdateClient updates a client in an inbound
func (c *Client) UpdateClient(ctx context.Context, inboundID int64, client *model.XUIClient) error {
	payload := map[string]interface{}{
		"id":          client.ID,
		"email":       client.Email,
		"enable":      client.Enable,
		"expiryTime":  client.ExpiryTime,
		"totalGB":     client.TotalGB,
		"reset":       client.Reset,
		"subId":       client.SubID,
		"flow":        client.Flow,
	}

	resp, err := c.doRequest(ctx, "POST", fmt.Sprintf("/panel/api/inbounds/updateClient/%d/%s", inboundID, client.ID), payload)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var result model.XUIAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return err
	}

	if !result.Success {
		return fmt.Errorf("update client failed: %s", result.Msg)
	}
	return nil
}

// DeleteClient removes a client from an inbound
func (c *Client) DeleteClient(ctx context.Context, inboundID int64, clientID string) error {
	resp, err := c.doRequest(ctx, "POST", fmt.Sprintf("/panel/api/inbounds/delClient/%d/%s", inboundID, clientID), nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	var result model.XUIAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return err
	}

	if !result.Success {
		return fmt.Errorf("delete client failed: %s", result.Msg)
	}
	return nil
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

// BuildVLESSXHTTPInbound creates a VLESS XHTTP inbound config for direct download
func BuildVLESSXHTTPInbound(port int, remark, domain, path string, downloadConfig *model.DownloadConfig, realityConfig *RealityConfig) (*model.XUIInbound, error) {
	// Generate UUID for the inbound
	inboundUUID := generateUUID()

	// VLESS settings
	vlessSettings := map[string]interface{}{
		"clients": []map[string]interface{}{
			{
				"id":          inboundUUID,
				"flow":        "xtls-rprx-vision",
				"email":       "speedvpn-" + remark,
				"enable":      true,
				"totalGB":     0,
				"expiryTime":  0,
				"reset":       0,
			},
		},
		"decryption": "none",
		"fallbacks":  []interface{}{},
	}
	settingsJSON, _ := json.Marshal(vlessSettings)

	// XHTTP stream settings
	xhttpSettings := map[string]interface{}{
		"network": "xhttp",
		"xhttpSettings": map[string]interface{}{
			"host":         domain,
			"path":         path,
			"mode":         "auto",
			"headerType":   "none",
			"maxUploadSize": 1000000,
			"minUploadInterval": 30,
		},
		"security": "reality",
		"realitySettings": map[string]interface{}{
			"show":            true,
			"dest":            fmt.Sprintf("%s:443", realityConfig.Dest),
			"serverNames":     []string{realityConfig.ServerName},
			"privateKey":      realityConfig.PrivateKey,
			"publicKey":       realityConfig.PublicKey,
			"shortIds":        []string{realityConfig.ShortID},
			"spiderX":         realityConfig.SpiderX,
		},
	}

	// Add downloadSettings if configured
	if downloadConfig != nil && downloadConfig.Enabled {
		downloadSettings := map[string]interface{}{
			"address":  downloadConfig.Address,
			"network":  downloadConfig.Network,
			"security": downloadConfig.Security,
		}
		if downloadConfig.SNI != "" {
			downloadSettings["sni"] = downloadConfig.SNI
		}
		if downloadConfig.FP != "" {
			downloadSettings["fp"] = downloadConfig.FP
		}
		if downloadConfig.PublicKey != "" {
			downloadSettings["publicKey"] = downloadConfig.PublicKey
		}
		if downloadConfig.ShortID != "" {
			downloadSettings["shortId"] = downloadConfig.ShortID
		}
		if downloadConfig.SpiderX != "" {
			downloadSettings["spiderX"] = downloadConfig.SpiderX
		}
		if downloadConfig.Path != "" {
			downloadSettings["path"] = downloadConfig.Path
		}
		if downloadConfig.Host != "" {
			downloadSettings["host"] = downloadConfig.Host
		}
		if downloadConfig.Mode != "" {
			downloadSettings["mode"] = downloadConfig.Mode
		}

		xhttpSettings["xhttpSettings"].(map[string]interface{})["downloadSettings"] = downloadSettings
	}

	streamSettingsJSON, _ := json.Marshal(xhttpSettings)

	// Sniffing
	sniffingSettings := map[string]interface{}{
		"enabled":      true,
		"destOverride": []string{"http", "tls", "quic"},
	}
	sniffingJSON, _ := json.Marshal(sniffingSettings)

	// Allocate
	allocateSettings := map[string]interface{}{
		"strategy":    "always",
		"refresh":     5,
		"concurrency": 3,
	}
	allocateJSON, _ := json.Marshal(allocateSettings)

	return &model.XUIInbound{
		Port:           port,
		Protocol:       "vless",
		Tag:            "speedvpn-" + remark,
		Listen:         "0.0.0.0",
		Remark:         remark,
		Enable:         true,
		Settings:       string(settingsJSON),
		StreamSettings: string(streamSettingsJSON),
		Sniffing:       string(sniffingJSON),
		Allocate:       string(allocateJSON),
	}, nil
}

// RealityConfig holds REALITY configuration
type RealityConfig struct {
	Dest        string // destination server:port
	ServerName  string // SNI
	PrivateKey  string
	PublicKey   string
	ShortID     string
	SpiderX     string
}

// generateUUID generates a simple UUID
func generateUUID() string {
	// Simple UUID v4 generation
	b := make([]byte, 16)
	// In production, use crypto/rand
	for i := range b {
		b[i] = byte(time.Now().UnixNano() + int64(i))
	}
	b[6] = (b[6] & 0x0f) | 0x40 // version 4
	b[8] = (b[8] & 0x3f) | 0x80 // variant
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}