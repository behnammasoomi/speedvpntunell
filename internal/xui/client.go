package xui

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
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

// PanelKind identifies the x-ui family a panel belongs to.
type PanelKind string

const (
	// PanelAuto means the family has not been detected yet.
	PanelAuto PanelKind = ""
	// Panel3XUI is MHSanaei/3x-ui (or a 3x-ui v2/v3 compatible fork) served
	// under <webBasePath>/panel/api.
	Panel3XUI PanelKind = "3x-ui"
	// PanelXUI is alireza0/x-ui served under <webBasePath>/xui/API.
	PanelXUI PanelKind = "x-ui"
)

// DefaultInboundRemark is the base name used for automatically created inbounds.
const DefaultInboundRemark = "SpeedvpnNew"

const (
	// DefaultXHTTPMode is the XHTTP mode used for generated inbounds. "auto"
	// works with downloadSettings (stream-one is rejected by 3x-ui).
	DefaultXHTTPMode = "auto"
	// DefaultXHTTPPath is the XHTTP path used when no path is supplied.
	DefaultXHTTPPath = "/"
)

// PublicKeyFromPrivate derives the Xray REALITY public key (raw base64url,
// unpadded) from a private key produced by `xray x25519`.
func PublicKeyFromPrivate(privateKey string) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(privateKey))
	if err != nil {
		// Accept padded / standard base64 input as some tools emit it.
		raw, err = base64.URLEncoding.DecodeString(strings.TrimSpace(privateKey))
	}
	if err != nil || len(raw) != 32 {
		return "", errors.New("invalid x25519 private key")
	}
	key, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), nil
}

// Client is an x-ui / 3x-ui panel API client. It auto-detects which panel
// family it is talking to and speaks either the /panel/api (3x-ui, including
// the v3 CSRF token flow) or the /xui/API (alireza0 x-ui) dialect.
type Client struct {
	baseURL     string
	username    string
	password    string
	webBasePath string
	httpClient  *http.Client
	cookieJar   *cookiejar.Jar
	lastLogin   time.Time
	token       string
	panel       PanelKind
	csrf        string
	hasCSRF     bool
}

// NewClient creates a new x-ui / 3x-ui API client. Panel detection happens on
// login, so callers do not need to know which panel family is on the other side.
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
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // panels often use self-signed certificates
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

// PanelKind reports the detected panel family (PanelAuto before detection).
func (c *Client) PanelKind() PanelKind { return c.panel }

// PanelName returns a human readable panel family name.
func (c *Client) PanelName() string {
	if c.panel == PanelXUI {
		return string(PanelXUI)
	}
	return string(Panel3XUI)
}

func (c *Client) resetSession() {
	c.token = ""
	c.csrf = ""
	c.lastLogin = time.Time{}
	jar, _ := cookiejar.New(nil)
	c.cookieJar = jar
	c.httpClient.Jar = jar
}

// fetchCSRFToken asks the panel for a session-bound CSRF token. 3x-ui v3
// exposes GET <webBasePath>/csrf-token returning {success:true,obj:"<token>"}.
// Older 3x-ui v2 and alireza0 x-ui do not have this route (they may answer
// with their SPA HTML), which is reported as an error.
func (c *Client) fetchCSRFToken(ctx context.Context) (string, error) {
	reqURL := c.baseURL + c.webBasePath + "/csrf-token"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<10))
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("csrf token status %d", resp.StatusCode)
	}
	var out struct {
		Success bool   `json:"success"`
		Obj     string `json:"obj"`
		Msg     string `json:"msg"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", errors.New("panel has no csrf-token endpoint")
	}
	if !out.Success || strings.TrimSpace(out.Obj) == "" {
		return "", errors.New("panel did not return a csrf token")
	}
	return strings.TrimSpace(out.Obj), nil
}

type loginStatusError struct {
	code int
	msg  string
}

func (e *loginStatusError) Error() string {
	if e.msg != "" {
		return fmt.Sprintf("login failed with status %d: %s", e.code, e.msg)
	}
	return fmt.Sprintf("login failed with status %d", e.code)
}

func (c *Client) loginOnce(ctx context.Context, csrf string) error {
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
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("login request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return &loginStatusError{code: resp.StatusCode, msg: strings.TrimSpace(string(raw))}
	}

	var result model.XUILoginResponse
	if err := json.Unmarshal(raw, &result); err != nil {
		return fmt.Errorf("decode login response: %w", err)
	}

	if !result.Success {
		return fmt.Errorf("login failed: %s", result.Msg)
	}

	// Both panels set the session as an HTTP cookie ("x-ui" on alireza0 x-ui,
	// "3x-ui" on 3x-ui). Keep the cookie name/value so a fresh client can
	// replay it even when the cookie jar does not match the request URL (for
	// example when WebBasePath was configured separately from the base URL).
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
	if c.token == "" {
		if u, err := url.Parse(loginURL); err == nil {
			for _, ck := range c.cookieJar.Cookies(u) {
				if ck.Value != "" {
					c.token = ck.Name + "=" + ck.Value
					break
				}
			}
		}
	}
	c.lastLogin = time.Now()
	return nil
}

// Login authenticates with the panel and detects its family (x-ui or 3x-ui).
func (c *Client) Login(ctx context.Context) error {
	if time.Since(c.lastLogin) < 5*time.Minute && c.token != "" {
		return nil // cached session
	}

	// 3x-ui v3 protects even /login with a CSRF token obtained from
	// /csrf-token. Panels without that endpoint ignore the request.
	tok, tokErr := c.fetchCSRFToken(ctx)
	c.hasCSRF = tokErr == nil && tok != ""
	c.csrf = tok

	err := c.loginOnce(ctx, tok)
	if err != nil {
		var se *loginStatusError
		if errors.As(err, &se) && (se.code == http.StatusForbidden || se.code == http.StatusUnauthorized) {
			// Token may be missing or stale; refresh and retry once.
			if tok2, e2 := c.fetchCSRFToken(ctx); e2 == nil && tok2 != "" {
				c.hasCSRF = true
				c.csrf = tok2
			} else {
				c.hasCSRF = false
				c.csrf = ""
			}
			err = c.loginOnce(ctx, c.csrf)
		}
	}
	if err != nil {
		return err
	}

	// 3x-ui v3 clears the session on login, invalidating the pre-login CSRF
	// token; fetch a fresh one bound to the authenticated session.
	if c.hasCSRF {
		if tok2, e2 := c.fetchCSRFToken(ctx); e2 == nil {
			c.csrf = tok2
		} else {
			c.csrf = ""
		}
	}

	if c.panel == PanelAuto {
		c.panel = c.detectPanel(ctx)
	}
	return nil
}

// detectPanel probes the known API roots after login. 3x-ui answers
// /panel/api/inbounds/list with a JSON API envelope; alireza0 x-ui (which
// derives from 3x-ui v2) does not expose /panel/api and answers
// /xui/API/inbounds/ instead.
func (c *Client) detectPanel(ctx context.Context) PanelKind {
	if c.hasCSRF {
		return Panel3XUI
	}
	if c.probeAPIPath(ctx, http.MethodGet, "/panel/api/inbounds/list") {
		return Panel3XUI
	}
	if c.probeAPIPath(ctx, http.MethodGet, "/xui/API/inbounds/") {
		return PanelXUI
	}
	return Panel3XUI
}

func (c *Client) probeAPIPath(ctx context.Context, method, path string) bool {
	full := c.baseURL + c.webBasePath + path
	pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(pctx, method, full, nil)
	if err != nil {
		return false
	}
	req.Header.Set("Accept", "application/json")
	if c.token != "" && !c.hasJarSession(full) {
		req.Header.Set("Cookie", c.token)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return false
	}
	var probe struct {
		Success *bool `json:"success"`
	}
	if json.Unmarshal(body, &probe) != nil || probe.Success == nil {
		return false
	}
	return true
}

// ensureLoggedIn ensures we have a valid session
func (c *Client) ensureLoggedIn(ctx context.Context) error {
	if c.token == "" || time.Since(c.lastLogin) > 30*time.Minute {
		return c.Login(ctx)
	}
	return nil
}

func (c *Client) apiPath(method, path string) string {
	if c.panel == PanelXUI {
		// alireza0 x-ui lists inbounds on /xui/API/inbounds/ (trailing slash);
		// all other inbounds/server routes match the 3x-ui shape.
		if method == http.MethodGet && path == "/inbounds/list" {
			path = "/inbounds/"
		}
		return "/xui/API" + path
	}
	return "/panel/api" + path
}

// doRequest performs an authenticated request.
func (c *Client) doRequest(ctx context.Context, method, path string, body interface{}) (*http.Response, error) {
	return c.doRequestTimeout(ctx, method, path, body, 0)
}

// doRequestTimeout performs an authenticated request with a per-request
// timeout override (0 keeps the client default).
func (c *Client) doRequestTimeout(ctx context.Context, method, path string, body interface{}, timeout time.Duration) (*http.Response, error) {
	return c.doRequestRetry(ctx, method, path, body, timeout, true)
}

func (c *Client) doRequestRetry(ctx context.Context, method, path string, body interface{}, timeout time.Duration, retry bool) (*http.Response, error) {
	if err := c.ensureLoggedIn(ctx); err != nil {
		return nil, err
	}

	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(b)
	}

	fullURL := c.baseURL + c.webBasePath + c.apiPath(method, path)
	req, err := http.NewRequestWithContext(ctx, method, fullURL, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if c.csrf != "" && method != http.MethodGet && method != http.MethodHead {
		req.Header.Set("X-CSRF-Token", c.csrf)
	}
	if c.token != "" && !c.hasJarSession(fullURL) {
		req.Header.Set("Cookie", c.token)
	}

	hc := c.httpClient
	if timeout > 0 {
		cp := *c.httpClient
		cp.Timeout = timeout
		hc = &cp
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}

	// Handle session expiry: re-login once and replay the request.
	if resp.StatusCode == http.StatusUnauthorized {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		if retry {
			c.resetSession()
			if r2, e2 := c.doRequestRetry(ctx, method, path, body, timeout, false); e2 == nil {
				return r2, nil
			} else if e2 != nil {
				return nil, e2
			}
		}
		return nil, fmt.Errorf("session expired: %s", firstNonEmpty(strings.TrimSpace(string(msg)), "unauthorized"))
	}

	// 403 on 3x-ui v3 usually means the CSRF token is missing or rotated.
	// Refresh it (and re-login if needed) and replay the request once.
	if resp.StatusCode == http.StatusForbidden {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		var lastErr error
		if retry {
			if tok, terr := c.fetchCSRFToken(ctx); terr == nil && tok != "" {
				c.csrf = tok
				c.hasCSRF = true
				r2, e2 := c.doRequestRetry(ctx, method, path, body, timeout, false)
				if e2 == nil {
					return r2, nil
				}
				lastErr = e2
			}
			if c.hasCSRF {
				c.resetSession()
				r2, e2 := c.doRequestRetry(ctx, method, path, body, timeout, false)
				if e2 == nil {
					return r2, nil
				}
				lastErr = e2
			}
		}
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, fmt.Errorf("request forbidden: %s", firstNonEmpty(strings.TrimSpace(string(msg)), "forbidden"))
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
		if ck.Name == "session" || ck.Name == "3x-ui" || ck.Name == "x-ui" || ck.Value != "" {
			return true
		}
	}
	return false
}

func decodeAPIResponse(resp *http.Response) (*model.XUIAPIResponse, []byte, error) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, nil, err
	}
	var result model.XUIAPIResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, body, err
	}
	return &result, body, nil
}

// ──────────────────────────────────────────────────────────────
// Inbound Management
// ──────────────────────────────────────────────────────────────

// ListInbounds returns all inbounds
func (c *Client) ListInbounds(ctx context.Context) ([]model.XUIInbound, error) {
	resp, err := c.doRequest(ctx, "GET", "/inbounds/list", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	result, _, err := decodeAPIResponse(resp)
	if err != nil {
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
	resp, err := c.doRequest(ctx, "GET", fmt.Sprintf("/inbounds/get/%d", id), nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	result, _, err := decodeAPIResponse(resp)
	if err != nil {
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

	resp, err := c.doRequest(ctx, "POST", "/inbounds/add", payload)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	result, _, err := decodeAPIResponse(resp)
	if err != nil {
		return 0, err
	}
	if !result.Success {
		return 0, fmt.Errorf("add inbound failed: %s", result.Msg)
	}

	// Panels return the created inbound object or its numeric ID.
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
		} else if n, ok := v["id"].(string); ok {
			fmt.Sscanf(n, "%d", &id)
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

	resp, err := c.doRequest(ctx, "POST", fmt.Sprintf("/inbounds/update/%d", id), payload)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	result, _, err := decodeAPIResponse(resp)
	if err != nil {
		return err
	}
	if !result.Success {
		return fmt.Errorf("update inbound failed: %s", result.Msg)
	}
	return nil
}

// DeleteInbound deletes an inbound
func (c *Client) DeleteInbound(ctx context.Context, id int64) error {
	resp, err := c.doRequest(ctx, "POST", fmt.Sprintf("/inbounds/del/%d", id), nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	result, _, err := decodeAPIResponse(resp)
	if err != nil {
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

func v3ClientPayload(client *model.XUIClient, inboundID int64) map[string]interface{} {
	return map[string]interface{}{
		"client": map[string]interface{}{
			"id":         client.ID,
			"email":      client.Email,
			"enable":     client.Enable,
			"expiryTime": client.ExpiryTime,
			"totalGB":    client.TotalGB,
			"reset":      client.Reset,
			"subId":      client.SubID,
			"flow":       client.Flow,
			"limitIp":    0,
			"tgId":       0,
			"comment":    "speedvpntunell",
		},
		"inboundIds": []int64{inboundID},
	}
}

// AddClient adds a client to an inbound. Every panel supports the legacy
// POST /inbounds/addClient endpoint with id + JSON-encoded settings. 3x-ui v3
// removed that route and uses POST /clients/add with a nested client object,
// which is tried as a fallback when the legacy route is missing.
func (c *Client) AddClient(ctx context.Context, inboundID int64, client *model.XUIClient) error {
	settingsBytes, _ := json.Marshal(map[string]interface{}{"clients": []map[string]interface{}{clientPayload(client)}})
	payload := map[string]interface{}{
		"id":       inboundID,
		"settings": string(settingsBytes),
	}
	resp, err := c.doRequest(ctx, "POST", "/inbounds/addClient", payload)
	if err != nil {
		return err
	}
	legacyStatus := resp.StatusCode
	result, body, derr := decodeAPIResponse(resp)
	resp.Body.Close()
	if legacyStatus == http.StatusOK && derr == nil && result.Success {
		return nil
	}
	legacyMsg := ""
	if derr == nil && result != nil {
		legacyMsg = result.Msg
	}
	if legacyMsg == "" && derr != nil {
		legacyMsg = strings.TrimSpace(string(body))
	}
	legacyErr := fmt.Errorf("add client failed: %s", firstNonEmpty(legacyMsg, legacyStatusText(legacyStatus)))
	// 3x-ui v3 removed addClient from the inbounds controller.
	if legacyStatus == http.StatusNotFound || legacyStatus == http.StatusMethodNotAllowed {
		v3Resp, v3Err := c.doRequest(ctx, "POST", "/clients/add", v3ClientPayload(client, inboundID))
		if v3Err == nil {
			defer v3Resp.Body.Close()
			v3Result, _, v3Derr := decodeAPIResponse(v3Resp)
			if v3Resp.StatusCode == http.StatusOK && v3Derr == nil && v3Result.Success {
				return nil
			}
			if v3Derr == nil && v3Result.Msg != "" {
				return fmt.Errorf("add client failed: %s", v3Result.Msg)
			}
		}
	}
	return legacyErr
}

func legacyStatusText(code int) string {
	if code == 0 {
		return "unknown error"
	}
	return "HTTP " + strconv.Itoa(code)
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

// UpdateClient updates a client in an inbound.
func (c *Client) UpdateClient(ctx context.Context, inboundID int64, client *model.XUIClient) error {
	return c.UpdateClientByID(ctx, inboundID, client.ID, client)
}

// UpdateClientByID replaces the client whose current UUID is oldClientID with
// the supplied payload. The legacy endpoint (v2 x-ui/3x-ui and alireza0 x-ui)
// identifies the client by its previous UUID in the URL, so rotating a
// tunnel's UUID requires passing the old one here. 3x-ui v3 identifies clients
// by email and updates them through /clients/update/{email}.
func (c *Client) UpdateClientByID(ctx context.Context, inboundID int64, oldClientID string, client *model.XUIClient) error {
	if strings.TrimSpace(oldClientID) == "" {
		oldClientID = client.ID
	}
	settingsBytes, _ := json.Marshal(map[string]interface{}{"clients": []map[string]interface{}{clientPayload(client)}})
	payload := map[string]interface{}{
		"id":       inboundID,
		"settings": string(settingsBytes),
	}
	resp, err := c.doRequest(ctx, "POST", "/inbounds/updateClient/"+url.PathEscape(oldClientID), payload)
	if err != nil {
		return err
	}
	legacyStatus := resp.StatusCode
	result, body, derr := decodeAPIResponse(resp)
	resp.Body.Close()
	if legacyStatus == http.StatusOK && derr == nil && result.Success {
		return nil
	}
	legacyMsg := ""
	if derr == nil && result != nil {
		legacyMsg = result.Msg
	}
	if legacyMsg == "" && derr != nil {
		legacyMsg = strings.TrimSpace(string(body))
	}
	legacyErr := fmt.Errorf("update client failed: %s", firstNonEmpty(legacyMsg, legacyStatusText(legacyStatus)))
	if legacyStatus == http.StatusNotFound || legacyStatus == http.StatusMethodNotAllowed {
		email := strings.TrimSpace(client.Email)
		if email == "" {
			return legacyErr
		}
		body := map[string]interface{}{
			"id":         client.ID,
			"email":      client.Email,
			"flow":       client.Flow,
			"enable":     client.Enable,
			"expiryTime": client.ExpiryTime,
			"totalGB":    client.TotalGB,
			"subId":      client.SubID,
			"reset":      client.Reset,
			"limitIp":    0,
			"tgId":       0,
			"comment":    "speedvpntunell",
		}
		path := "/clients/update/" + url.PathEscape(email) + "?inboundIds=" + strconv.FormatInt(inboundID, 10)
		v3Resp, v3Err := c.doRequest(ctx, "POST", path, body)
		if v3Err == nil {
			defer v3Resp.Body.Close()
			v3Result, _, v3Derr := decodeAPIResponse(v3Resp)
			if v3Resp.StatusCode == http.StatusOK && v3Derr == nil && v3Result.Success {
				return nil
			}
			if v3Derr == nil && v3Result.Msg != "" {
				return fmt.Errorf("update client failed: %s", v3Result.Msg)
			}
		}
	}
	return legacyErr
}

// DeleteClient removes a client from an inbound. clientID is the client UUID
// (v2 and alireza0 x-ui). 3x-ui v3 deletes by email, which is looked up from
// the inbound when the legacy route is unavailable.
func (c *Client) DeleteClient(ctx context.Context, inboundID int64, clientID string) error {
	resp, err := c.doRequest(ctx, "POST", fmt.Sprintf("/inbounds/%d/delClient/%s", inboundID, url.PathEscape(clientID)), nil)
	if err != nil {
		return err
	}
	legacyStatus := resp.StatusCode
	result, body, derr := decodeAPIResponse(resp)
	resp.Body.Close()
	if legacyStatus == http.StatusOK && derr == nil && result.Success {
		return nil
	}
	legacyMsg := ""
	if derr == nil && result != nil {
		legacyMsg = result.Msg
	}
	if legacyMsg == "" && derr != nil {
		legacyMsg = strings.TrimSpace(string(body))
	}
	legacyErr := fmt.Errorf("delete client failed: %s", firstNonEmpty(legacyMsg, legacyStatusText(legacyStatus)))
	if legacyStatus == http.StatusNotFound || legacyStatus == http.StatusMethodNotAllowed {
		email := ""
		if inb, gerr := c.GetInbound(ctx, inboundID); gerr == nil {
			for _, cl := range parseInboundClients(inb.Settings) {
				if strField(cl, "id") == clientID {
					email = strField(cl, "email")
					break
				}
			}
		}
		if email != "" {
			v3Resp, v3Err := c.doRequest(ctx, "POST", "/clients/del/"+url.PathEscape(email), nil)
			if v3Err == nil {
				defer v3Resp.Body.Close()
				v3Result, _, v3Derr := decodeAPIResponse(v3Resp)
				if v3Resp.StatusCode == http.StatusOK && v3Derr == nil && v3Result.Success {
					return nil
				}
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
	resp, err := c.doRequest(ctx, "GET", fmt.Sprintf("/inbounds/get/%d", inboundID), nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	result, _, err := decodeAPIResponse(resp)
	if err != nil {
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
	resp, err := c.doRequest(ctx, "GET", "/server/status", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	result, _, err := decodeAPIResponse(resp)
	if err != nil {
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
// Xray Version Management
// ──────────────────────────────────────────────────────────────

// XrayStatus reports the panel's Xray version state.
type XrayStatus struct {
	Current  string   `json:"current,omitempty"`
	Latest   string   `json:"latest,omitempty"`
	Outdated bool     `json:"outdated"`
	Versions []string `json:"versions"`
}

// GetXrayVersions lists Xray-core release tags known to the panel (newest
// first as returned by the panel's GitHub lookup).
func (c *Client) GetXrayVersions(ctx context.Context) ([]string, error) {
	resp, err := c.doRequestTimeout(ctx, "GET", "/server/getXrayVersion", nil, 45*time.Second)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	result, _, err := decodeAPIResponse(resp)
	if err != nil {
		return nil, err
	}
	if !result.Success {
		return nil, fmt.Errorf("get xray versions failed: %s", result.Msg)
	}
	var versions []string
	raw, _ := json.Marshal(result.Obj)
	if err := json.Unmarshal(raw, &versions); err != nil {
		return nil, fmt.Errorf("decode xray versions: %w", err)
	}
	// Normalise tags to v-prefixed form and drop blanks.
	out := make([]string, 0, len(versions))
	for _, v := range versions {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if !strings.HasPrefix(v, "v") && !strings.HasPrefix(v, "V") {
			v = "v" + v
		}
		out = append(out, v)
	}
	return out, nil
}

// GetXrayStatus combines the installed Xray version (from server/status) with
// the release list exposed by the panel.
func (c *Client) GetXrayStatus(ctx context.Context) (*XrayStatus, error) {
	st := &XrayStatus{Versions: []string{}}
	if stats, err := c.GetSystemStats(ctx); err == nil {
		if x, ok := stats["xray"].(map[string]any); ok {
			if v, ok := x["version"].(string); ok {
				st.Current = strings.TrimSpace(v)
			}
		}
	}
	versions, err := c.GetXrayVersions(ctx)
	if err != nil {
		return st, err
	}
	st.Versions = versions
	for _, v := range versions {
		if st.Latest == "" || CompareVersions(v, st.Latest) > 0 {
			st.Latest = v
		}
	}
	if st.Current == "" {
		// Legacy panels report only a bare version without "v".
		st.Current = ""
	}
	st.Outdated = st.Current != "" && st.Latest != "" && CompareVersions(st.Current, st.Latest) < 0
	return st, nil
}

// InstallXray asks the panel to download and install the given Xray release
// tag (for example v26.12.31) and restart Xray.
func (c *Client) InstallXray(ctx context.Context, version string) error {
	version = strings.TrimSpace(version)
	if version == "" {
		return errors.New("xray version is required")
	}
	resp, err := c.doRequestTimeout(ctx, "POST", "/server/installXray/"+url.PathEscape(version), nil, 5*time.Minute)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	result, _, derr := decodeAPIResponse(resp)
	if derr != nil {
		return derr
	}
	if !result.Success {
		return fmt.Errorf("install xray failed: %s", firstNonEmpty(result.Msg, "panel rejected the version"))
	}
	return nil
}

// RestartXray asks the panel to restart its Xray service.
func (c *Client) RestartXray(ctx context.Context) error {
	resp, err := c.doRequestTimeout(ctx, "POST", "/server/restartXrayService", nil, 45*time.Second)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	result, _, derr := decodeAPIResponse(resp)
	if derr != nil {
		return derr
	}
	if !result.Success {
		return fmt.Errorf("restart xray failed: %s", result.Msg)
	}
	return nil
}

// CompareVersions compares two version strings (with or without a leading
// "v"). It returns -1 if a < b, 0 if equal and 1 if a > b. Only the numeric
// dot-separated core is compared, which matches Xray-core release tags such
// as "v26.12.31".
func CompareVersions(a, b string) int {
	pa := versionParts(a)
	pb := versionParts(b)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x < y {
			return -1
		}
		if x > y {
			return 1
		}
	}
	return 0
}

func versionParts(v string) []int {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		// Keep leading digits only ("31rc1" -> 31); ignore non-numeric suffixes.
		end := 0
		for end < len(p) && p[end] >= '0' && p[end] <= '9' {
			end++
		}
		if end == 0 {
			out = append(out, 0)
			continue
		}
		n, _ := strconv.Atoi(p[:end])
		out = append(out, n)
	}
	return out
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

// InboundSpec describes the VLESS+REALITY inbound to locate or create in the panel.
type InboundSpec struct {
	PreferredID int64 // explicit inbound ID from settings/config (0 = auto)
	// PreferredOwned marks PreferredID as an inbound previously created for this
	// tunnel (persisted xui_inbound_id), so it is updated in place even if the
	// operator renamed it in the panel.
	PreferredOwned bool
	// NoCreate forbids creating a brand-new inbound when PreferredID is not
	// found. Used when the operator explicitly selected an existing inbound in
	// the panel: a missing/deleted inbound must fail clearly instead of
	// silently creating another one.
	NoCreate bool
	// ExactPort forbids moving to another port when the requested port is
	// already taken. Used when the operator asked to apply the tunnel on the
	// exact same port instead of creating a new inbound on a free port.
	ExactPort bool
	// AdoptExisting binds to the existing inbound PreferredID without rewriting
	// its port/protocol/streamSettings. Only the tunnel client is ensured, and
	// when DirectDownload is true the xhttpSettings.downloadSettings and
	// externalProxy fields are merged into the existing streamSettings while
	// preserving every other field.
	AdoptExisting  bool
	DirectDownload bool
	// ExcludeID is an inbound that must be ignored while looking for a tunnel's
	// own inbound (tag/client match). Used after a tunnel is switched back to
	// automatic mode so the operator's previously selected inbounds are never
	// hijacked as tunnel-owned.
	ExcludeIDs []int64
	Tag        string // our tag (may be rewritten by the panel)
	Remark     string // remark used to find/create our own inbound
	Port       int
	Protocol   string
	Email      string
	ClientUUID string
	Flow       string
	SubID      string
	XHTTP      bool
	Path       string
	Host       string
	Mode       string
	SNI        string
	Dest       string
	PrivateKey string
	PublicKey  string
	ShortID    string
	SpiderX    string
	// DownloadAddr/DownloadPort describe the direct download leg embedded in
	// the inbound's xhttpSettings.downloadSettings (foreign server public IP
	// and its XHTTP port). Empty DownloadAddr omits downloadSettings.
	DownloadAddr string
	DownloadPort int
	// ExternalProxyDest/ExternalProxyPort/ExternalProxyRemark advertise the
	// Iran relay endpoint in streamSettings.externalProxy so panels/clients
	// can route the upload leg through the Iran hub.
	ExternalProxyDest   string
	ExternalProxyPort   int
	ExternalProxyRemark string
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
	Remark      string            `json:"remark,omitempty"`
	Tag         string            `json:"tag,omitempty"`
	Port        int               `json:"port,omitempty"`
	Panel       string            `json:"panel,omitempty"`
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
	sni := strings.ToLower(strings.TrimSpace(spec.SNI))
	privateKey := strings.TrimSpace(spec.PrivateKey)
	shortID := strings.ToLower(strings.TrimSpace(spec.ShortID))
	if sni == "" || privateKey == "" || shortID == "" {
		return nil, errors.New("reality settings are incomplete")
	}
	if len(shortID) > 16 || len(shortID)%2 != 0 {
		return nil, errors.New("invalid short_id (hex with even length, max 16 characters)")
	}
	if _, err := hex.DecodeString(shortID); err != nil {
		return nil, errors.New("invalid short_id (hex with even length, max 16 characters)")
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
		dest = sni + ":443"
	} else if !strings.Contains(dest, ":") {
		dest += ":443"
	}
	pubKey := strings.TrimSpace(spec.PublicKey)
	if pubKey == "" {
		if derived, err := PublicKeyFromPrivate(privateKey); err == nil {
			pubKey = derived
		}
	}
	spiderX := strings.TrimSpace(spec.SpiderX)
	if spiderX == "" {
		spiderX = "/"
	}
	reality := map[string]interface{}{
		"show":        false,
		"xver":        0,
		"target":      dest,
		"dest":        dest,
		"serverNames": []string{sni},
		"privateKey":  privateKey,
		"shortIds":    []string{shortID},
		// "settings" is the client half 3x-ui stores on the inbound; its link
		// builder reads publicKey/fingerprint/spiderX from here. Xray ignores it.
		"settings": map[string]interface{}{
			"publicKey":     pubKey,
			"fingerprint":   "chrome",
			"spiderX":       spiderX,
			"mldsa65Verify": "",
		},
	}
	stream := map[string]interface{}{
		"security":        "reality",
		"realitySettings": reality,
		"sockopt": map[string]interface{}{
			"tcpcongestion": "bbr",
		},
	}
	if spec.XHTTP {
		path := strings.TrimSpace(spec.Path)
		if path == "" {
			path = DefaultXHTTPPath
		}
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		mode := strings.ToLower(strings.TrimSpace(spec.Mode))
		if mode == "" {
			mode = DefaultXHTTPMode
		}
		switch mode {
		case "auto", "packet-up", "stream-up", "stream-one":
		default:
			return nil, fmt.Errorf("unsupported XHTTP mode %q", mode)
		}
		host := strings.TrimSpace(spec.Host)
		if host == "" {
			host = sni
		}
		stream["network"] = "xhttp"
		// Flat xhttpSettings mirror the 3x-ui v3 inbound form defaults: the
		// panel stores client-side knobs here and strips what the server core
		// must not receive. All values match the panel's own share links.
		xhttp := map[string]interface{}{
			"host":                 host,
			"path":                 path,
			"mode":                 mode,
			"headers":              map[string]interface{}{},
			"xPaddingBytes":        "",
			"xPaddingObfsMode":     false,
			"uplinkHTTPMethod":     "",
			"sessionIDPlacement":   "",
			"seqPlacement":         "",
			"noSSEHeader":          false,
			"serverMaxHeaderBytes": 0,
			"noGRPCHeader":         false,
			"scMinPostsIntervalMs": "",
		}
		// Direct download leg: the client uploads through the Iran relay and
		// downloads straight from the foreign node's public endpoint.
		if addr := strings.TrimSpace(spec.DownloadAddr); addr != "" && mode != "stream-one" && pubKey != "" {
			dport := spec.DownloadPort
			if dport < 1 || dport > 65535 {
				dport = spec.Port
			}
			xhttp["downloadSettings"] = map[string]interface{}{
				"address":  addr,
				"port":     dport,
				"network":  "xhttp",
				"security": "reality",
				"realitySettings": map[string]interface{}{
					"serverName":  sni,
					"fingerprint": "chrome",
					"password":    pubKey,
					"shortId":     shortID,
					"spiderX":     spiderX,
				},
				"xhttpSettings": map[string]interface{}{
					"host": host,
					"path": path,
					"mode": mode,
				},
			}
		}
		stream["xhttpSettings"] = xhttp
	} else {
		stream["network"] = "tcp"
		stream["tcpSettings"] = map[string]interface{}{
			"header":              map[string]interface{}{"type": "none"},
			"acceptProxyProtocol": false,
		}
	}
	// Iran relay endpoint for the upload leg (3x-ui stores this as a host and
	// strips it before generating the Xray config; Xray accepts it too).
	if epDest := strings.TrimSpace(spec.ExternalProxyDest); epDest != "" {
		epPort := spec.ExternalProxyPort
		if epPort < 1 || epPort > 65535 {
			epPort = spec.Port
		}
		remark := strings.TrimSpace(spec.ExternalProxyRemark)
		if remark == "" {
			remark = "Iran"
		}
		stream["externalProxy"] = []interface{}{
			map[string]interface{}{
				"forceTls": "same",
				"dest":     epDest,
				"port":     epPort,
				"remark":   remark,
			},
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

// InboundRuntime holds the connection parameters of an existing panel inbound
// so a tunnel can adopt them (instead of creating its own keys/config).
type InboundRuntime struct {
	Port       int
	Protocol   string
	Remark     string
	Tag        string
	Network    string
	Security   string
	Host       string
	Path       string
	Mode       string
	SNI        string
	Dest       string
	ShortID    string
	PrivateKey string
	PublicKey  string
	Flow       string
	XHTTP      bool
}

// RuntimeFromInbound extracts VLESS + REALITY connection parameters from a
// panel inbound. It supports both TCP and XHTTP inbounds created manually in
// x-ui / 3x-ui or by a previous tunnel.
func RuntimeFromInbound(inb *model.XUIInbound) (*InboundRuntime, error) {
	if inb == nil {
		return nil, errors.New("inbound not found")
	}
	proto := strings.ToLower(strings.TrimSpace(inb.Protocol))
	if proto != "vless" {
		return nil, fmt.Errorf("inbound #%d uses %q; only VLESS + REALITY inbounds can be used for Xray tunnels", inb.ID, firstNonEmpty(proto, "unknown"))
	}
	var stream map[string]interface{}
	if err := json.Unmarshal([]byte(inb.StreamSettings), &stream); err != nil || stream == nil {
		return nil, fmt.Errorf("inbound #%d stream settings are not valid JSON", inb.ID)
	}
	security := strings.ToLower(strField(stream, "security"))
	if security != "reality" {
		return nil, fmt.Errorf("inbound #%d security is %q; only REALITY inbounds are supported", inb.ID, firstNonEmpty(security, "none"))
	}
	reality, _ := stream["realitySettings"].(map[string]interface{})
	if reality == nil {
		return nil, fmt.Errorf("inbound #%d has no realitySettings", inb.ID)
	}
	rt := &InboundRuntime{
		Port:       inb.Port,
		Protocol:   proto,
		Remark:     inb.Remark,
		Tag:        inb.Tag,
		Network:    strings.ToLower(firstNonEmpty(strField(stream, "network"), "tcp")),
		Security:   security,
		PrivateKey: strings.TrimSpace(strField(reality, "privateKey")),
		ShortID:    strings.ToLower(strings.TrimSpace(firstStringListField(reality, "shortIds"))),
		SNI:        strings.ToLower(strings.TrimSpace(firstStringListField(reality, "serverNames"))),
		Dest:       strings.TrimSpace(firstNonEmpty(strField(reality, "dest"), strField(reality, "target"))),
	}
	if rset, ok := reality["settings"].(map[string]interface{}); ok {
		rt.PublicKey = strings.TrimSpace(strField(rset, "publicKey"))
		if rt.PrivateKey == "" {
			rt.PrivateKey = strings.TrimSpace(strField(rset, "privateKey"))
		}
		if rt.ShortID == "" {
			rt.ShortID = strings.ToLower(strings.TrimSpace(firstStringListField(rset, "shortIds")))
		}
		if rt.SNI == "" {
			rt.SNI = strings.ToLower(strings.TrimSpace(firstStringListField(rset, "serverNames")))
		}
	}
	if rt.PublicKey == "" && rt.PrivateKey != "" {
		if pub, err := PublicKeyFromPrivate(rt.PrivateKey); err == nil {
			rt.PublicKey = pub
		}
	}
	if rt.PrivateKey == "" || rt.PublicKey == "" || rt.SNI == "" || rt.ShortID == "" {
		return nil, fmt.Errorf("inbound #%d REALITY settings are incomplete (need serverNames, shortIds and privateKey)", inb.ID)
	}
	if rt.Dest == "" {
		rt.Dest = rt.SNI + ":443"
	}
	rt.XHTTP = rt.Network == "xhttp"
	if rt.XHTTP {
		xh, _ := stream["xhttpSettings"].(map[string]interface{})
		rt.Host = strings.ToLower(strings.TrimSpace(strField(xh, "host")))
		rt.Path = strings.TrimSpace(strField(xh, "path"))
		if rt.Path == "" {
			rt.Path = DefaultXHTTPPath
		}
		if !strings.HasPrefix(rt.Path, "/") {
			rt.Path = "/" + rt.Path
		}
		rt.Mode = strings.ToLower(strings.TrimSpace(strField(xh, "mode")))
		if rt.Mode == "" {
			rt.Mode = DefaultXHTTPMode
		}
		rt.Flow = ""
	} else if rt.Network == "tcp" {
		for _, cl := range parseInboundClients(inb.Settings) {
			if flow := strings.TrimSpace(strField(cl, "flow")); flow != "" {
				rt.Flow = flow
				break
			}
		}
	} else {
		return nil, fmt.Errorf("inbound #%d network is %q; only tcp and xhttp are supported", inb.ID, rt.Network)
	}
	return rt, nil
}

func firstStringListField(m map[string]interface{}, key string) string {
	list, _ := m[key].([]interface{})
	for _, v := range list {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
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

// freshInboundRemark returns base if no existing inbound uses it, otherwise
// base+"2", base+"3", ... so duplicate names never collide.
func freshInboundRemark(base string, existing []model.XUIInbound) string {
	base = strings.TrimSpace(base)
	if base == "" {
		base = DefaultInboundRemark
	}
	used := make(map[string]bool, len(existing))
	for _, inb := range existing {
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
	return base + "-" + randutil.Hex(4)
}

// freshInboundTag returns a unique panel tag (3x-ui v3 enforces unique tags).
func freshInboundTag(base string, existing []model.XUIInbound) string {
	base = strings.TrimSpace(base)
	if base == "" {
		base = "speedvpn-" + randutil.Hex(6)
	}
	used := make(map[string]bool, len(existing))
	for _, inb := range existing {
		used[strings.TrimSpace(inb.Tag)] = true
	}
	if !used[base] {
		return base
	}
	for i := 2; i < 100000; i++ {
		cand := fmt.Sprintf("%s-%d", base, i)
		if !used[cand] {
			return cand
		}
	}
	return base + "-" + randutil.Hex(4)
}

func isInboundNameConflict(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "remark") || strings.Contains(msg, "duplicate") ||
		strings.Contains(msg, "already exist") || strings.Contains(msg, "already exist") ||
		strings.Contains(msg, "tag") || strings.Contains(msg, "unique constraint")
}

// isInboundPortConflict reports whether the panel rejected an inbound because
// its port is already taken. alireza0/x-ui answers "Port already exists: N",
// while 3x-ui answers "port N (tcp) already used by inbound ..." (or "relay
// port N ...", "port already occupied ...").
func isInboundPortConflict(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, needle := range []string{
		"port already exists",
		"port already in use",
		"port already occupied",
		"port already used",
		"port is already",
		"port already",
		"already used by inbound",
		"already used by this panel",
		"already used by other",
		"already forwarded on inbound",
		"already in use",
		"already occupied",
		"address in use",
		"address already in use",
		"failed to listen",
		"listen tcp",
		"duplicate port",
		"port conflict",
		"port is occupied",
		"port occupied",
		"is occupied",
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

// nextFreeInboundPort returns a TCP port that is not used by any known panel
// inbound (nor listed in skip). It prefers the documented direct-download
// range (10443-10463) and then scans the remaining valid range so a busy port
// never blocks tunnel creation.
func nextFreeInboundPort(inbounds []model.XUIInbound, skip map[int]bool) (int, bool) {
	used := make(map[int]bool, len(inbounds)+len(skip))
	for _, inb := range inbounds {
		if inb.Port > 0 {
			used[inb.Port] = true
		}
	}
	for p := range skip {
		used[p] = true
	}
	if p := firstFreePort(10443, 10463, used); p > 0 {
		return p, true
	}
	if p := firstFreePort(10444, 65535, used); p > 0 {
		return p, true
	}
	if p := firstFreePort(1024, 10442, used); p > 0 {
		return p, true
	}
	return 0, false
}

func firstFreePort(from, to int, used map[int]bool) int {
	for p := from; p <= to; p++ {
		if !used[p] {
			return p
		}
	}
	return 0
}

// patchAdoptedInbound merges Direct Download fields (downloadSettings and
// externalProxy) into an existing inbound's streamSettings without touching
// its REALITY keys, transport options, sockopt or any other operator-defined
// field. It is used for inbounds the tunnel adopts instead of owning.
func patchAdoptedInbound(found *model.XUIInbound, spec InboundSpec) (*model.XUIInbound, bool, error) {
	var stream map[string]interface{}
	if err := json.Unmarshal([]byte(found.StreamSettings), &stream); err != nil || stream == nil {
		return nil, false, fmt.Errorf("inbound #%d stream settings are not valid JSON", found.ID)
	}
	if spec.XHTTP {
		xh, _ := stream["xhttpSettings"].(map[string]interface{})
		if xh == nil {
			xh = map[string]interface{}{}
		}
		host := strings.TrimSpace(strField(xh, "host"))
		if host == "" {
			host = strings.TrimSpace(spec.Host)
		}
		if host == "" {
			host = strings.ToLower(strings.TrimSpace(spec.SNI))
		}
		path := strings.TrimSpace(strField(xh, "path"))
		if path == "" {
			path = strings.TrimSpace(spec.Path)
		}
		if path == "" {
			path = DefaultXHTTPPath
		}
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		mode := strings.ToLower(strings.TrimSpace(strField(xh, "mode")))
		if mode == "" {
			mode = strings.ToLower(strings.TrimSpace(spec.Mode))
		}
		if mode == "" {
			mode = DefaultXHTTPMode
		}
		sni := strings.ToLower(strings.TrimSpace(spec.SNI))
		pubKey := strings.TrimSpace(spec.PublicKey)
		if pubKey == "" && strings.TrimSpace(spec.PrivateKey) != "" {
			if derived, derr := PublicKeyFromPrivate(spec.PrivateKey); derr == nil {
				pubKey = derived
			}
		}
		shortID := strings.ToLower(strings.TrimSpace(spec.ShortID))
		spiderX := strings.TrimSpace(spec.SpiderX)
		if spiderX == "" {
			spiderX = "/"
		}
		addr := strings.TrimSpace(spec.DownloadAddr)
		if addr != "" && mode != "stream-one" && pubKey != "" {
			dport := spec.DownloadPort
			if dport < 1 || dport > 65535 {
				dport = spec.Port
			}
			xh["downloadSettings"] = map[string]interface{}{
				"address":  addr,
				"port":     dport,
				"network":  "xhttp",
				"security": "reality",
				"realitySettings": map[string]interface{}{
					"serverName":  sni,
					"fingerprint": "chrome",
					"password":    pubKey,
					"shortId":     shortID,
					"spiderX":     spiderX,
				},
				"xhttpSettings": map[string]interface{}{
					"host": host,
					"path": path,
					"mode": mode,
				},
			}
		} else {
			delete(xh, "downloadSettings")
		}
		stream["xhttpSettings"] = xh
	}
	if epDest := strings.TrimSpace(spec.ExternalProxyDest); epDest != "" {
		epPort := spec.ExternalProxyPort
		if epPort < 1 || epPort > 65535 {
			epPort = spec.Port
		}
		remark := strings.TrimSpace(spec.ExternalProxyRemark)
		if remark == "" {
			remark = "Iran"
		}
		stream["externalProxy"] = []interface{}{
			map[string]interface{}{
				"forceTls": "same",
				"dest":     epDest,
				"port":     epPort,
				"remark":   remark,
			},
		}
	} else {
		delete(stream, "externalProxy")
	}
	raw, err := json.Marshal(stream)
	if err != nil {
		return nil, false, err
	}
	if sameJSON(found.StreamSettings, string(raw)) {
		return found, false, nil
	}
	cp := *found
	cp.StreamSettings = string(raw)
	return &cp, true, nil
}

// EnsureInbound locates the inbound belonging to a tunnel (by its persisted
// explicit ID, its tunnel tag, or its own client email/UUID inside an inbound)
// or creates a brand-new one, then makes sure the tunnel's client exists
// inside it with the matching UUID/flow. A shared/foreign inbound that only
// happens to have the same remark is never reused. New inbounds use the base
// remark (SpeedvpnNew); when that name is already taken by another inbound a
// numbered name (SpeedvpnNew2, SpeedvpnNew3, ...) is chosen.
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
	res := &EnsureResult{ClientEmail: spec.Email, ClientID: spec.ClientUUID, Panel: c.PanelName()}
	excluded := make(map[int64]bool, len(spec.ExcludeIDs))
	for _, id := range spec.ExcludeIDs {
		if id > 0 {
			excluded[id] = true
		}
	}

	inbounds, err := c.ListInbounds(ctx)
	if err != nil {
		return nil, err
	}
	var found *model.XUIInbound
	owned := false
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
		if found != nil {
			if spec.AdoptExisting {
				// An existing operator/selected inbound is never rewritten as
				// if it were tunnel-owned.
				owned = false
			} else {
				owned = spec.PreferredOwned ||
					(spec.Tag != "" && found.Tag == spec.Tag) ||
					(spec.Remark != "" && found.Remark == spec.Remark)
			}
		}
	}
	if found == nil && !spec.AdoptExisting && spec.Tag != "" {
		for i := range inbounds {
			if excluded[inbounds[i].ID] {
				continue
			}
			if inbounds[i].Tag == spec.Tag {
				found = &inbounds[i]
				owned = true
				break
			}
		}
	}
	if found == nil && !spec.AdoptExisting {
		// Panels rewrite the tag (inbound-<id>/inbound-<port>) and several
		// tunnels may share the base remark (SpeedvpnNew, SpeedvpnNew2, ...),
		// so the reliable owner marker is the tunnel's client inside the
		// inbound: its unique email (svp-<tunnel>) or its UUID. A bare remark
		// match is intentionally not enough (it could steal another tunnel's
		// inbound and cross-wire its port/keys).
		for i := range inbounds {
			if excluded[inbounds[i].ID] {
				continue
			}
			if inboundHasSpecClient(&inbounds[i], spec) {
				found = &inbounds[i]
				owned = true
				break
			}
		}
	}

	// Create the inbound when no owned/shared inbound was found, picking a
	// fresh remark (SpeedvpnNew, SpeedvpnNew2, ...) and tag.
	if found == nil && spec.NoCreate {
		return nil, fmt.Errorf("inbound #%d selected for this tunnel was not found in %s", spec.PreferredID, c.PanelName())
	}
	if found == nil {
		baseRemark := strings.TrimSpace(spec.Remark)
		if baseRemark == "" {
			baseRemark = DefaultInboundRemark
		}
		var lastErr error
		portTaken := map[int]bool{}
		for attempt := 0; attempt < 8 && found == nil; attempt++ {
			createSpec := spec
			createSpec.Remark = freshInboundRemark(baseRemark, inbounds)
			createSpec.Tag = freshInboundTag(spec.Tag, inbounds)
			desired, berr := buildVLESSInbound(createSpec, nil)
			if berr != nil {
				return nil, berr
			}
			id, aerr := c.AddInbound(ctx, desired)
			if aerr != nil {
				lastErr = aerr
				// Maybe another process created it concurrently, the panel
				// rejected the name/tag as duplicate, or the foreign port is
				// already taken by another inbound: re-list and retry.
				list2, lerr := c.ListInbounds(ctx)
				if lerr != nil {
					return nil, aerr
				}
				inbounds = list2
				for i := range inbounds {
					if (createSpec.Tag != "" && inbounds[i].Tag == createSpec.Tag) ||
						(createSpec.Remark != "" && inbounds[i].Remark == createSpec.Remark) {
						found = &inbounds[i]
						owned = true
						break
					}
				}
				if found != nil {
					break
				}
				if isInboundPortConflict(aerr) {
					if spec.ExactPort {
						// The operator explicitly asked to apply on this exact
						// port; never move the inbound to a different port.
						return nil, fmt.Errorf("پورت %d روی سرور خارج اشغال است و امکان ساخت اینباند روی همان پورت وجود ندارد: %w", createSpec.Port, aerr)
					}
					// The port is used by another panel inbound/service. Pick a
					// free port automatically instead of failing the tunnel and
					// falling back to a local Xray that cannot bind either.
					portTaken[createSpec.Port] = true
					nextPort, ok := nextFreeInboundPort(inbounds, portTaken)
					if !ok {
						return nil, aerr
					}
					oldPort := spec.Port
					spec.Port = nextPort
					if spec.DownloadPort == 0 || spec.DownloadPort == oldPort {
						spec.DownloadPort = nextPort
					}
					lastErr = fmt.Errorf("%w (port %d is taken; using %d instead)", aerr, createSpec.Port, nextPort)
					continue
				}
				if !isInboundNameConflict(aerr) {
					return nil, aerr
				}
				continue
			}
			spec.Remark = createSpec.Remark
			spec.Tag = createSpec.Tag
			spec.Port = createSpec.Port
			res.Created = true
			if id > 0 {
				for i := range inbounds {
					if inbounds[i].ID == id {
						found = &inbounds[i]
						break
					}
				}
				if found == nil {
					if inb, gerr := c.GetInbound(ctx, id); gerr == nil && inb != nil && inb.ID > 0 {
						found = inb
					}
				}
				if found == nil {
					found = &model.XUIInbound{ID: id, Port: spec.Port, Protocol: desired.Protocol, Tag: desired.Tag, Remark: desired.Remark, Settings: desired.Settings, StreamSettings: desired.StreamSettings}
				}
			} else {
				list2, lerr := c.ListInbounds(ctx)
				if lerr == nil {
					inbounds = list2
					for i := range inbounds {
						if (createSpec.Tag != "" && inbounds[i].Tag == createSpec.Tag) ||
							(createSpec.Remark != "" && inbounds[i].Remark == createSpec.Remark) {
							found = &inbounds[i]
							break
						}
					}
				}
				if found == nil {
					found = &model.XUIInbound{Port: spec.Port, Protocol: desired.Protocol, Tag: desired.Tag, Remark: desired.Remark, Settings: desired.Settings, StreamSettings: desired.StreamSettings}
				}
			}
		}
		if found == nil {
			if lastErr != nil {
				return nil, lastErr
			}
			return nil, errors.New("panel did not return the created inbound")
		}
	}

	if found == nil {
		return nil, errors.New("x-ui/3x-ui did not return the created inbound")
	}
	res.Inbound = found
	res.InboundID = found.ID
	res.Remark = found.Remark
	res.Tag = found.Tag
	res.Port = found.Port

	// Tunnel-owned inbounds follow the tunnel's current port/stream settings.
	if owned {
		existingClients := parseInboundClients(found.Settings)
		merged := make([]map[string]interface{}, 0, len(existingClients)+1)
		replaced := false
		desiredClient := clientFromSpec(spec)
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
		ownedSpec := spec
		if strings.TrimSpace(found.Remark) != "" {
			ownedSpec.Remark = found.Remark
		} else if strings.TrimSpace(ownedSpec.Remark) == "" {
			ownedSpec.Remark = DefaultInboundRemark
		}
		if strings.TrimSpace(found.Tag) != "" {
			ownedSpec.Tag = found.Tag
		} else if strings.TrimSpace(ownedSpec.Tag) == "" {
			ownedSpec.Tag = freshInboundTag(spec.Tag, inbounds)
		}
		desiredMerged, berr := buildVLESSInbound(ownedSpec, merged)
		if berr != nil {
			return nil, berr
		}
		desiredMerged.ID = found.ID
		desiredMerged.Tag = found.Tag
		if desiredMerged.Tag == "" {
			desiredMerged.Tag = ownedSpec.Tag
		}
		changed := found.Port != desiredMerged.Port ||
			!sameJSON(found.StreamSettings, desiredMerged.StreamSettings) ||
			found.Protocol != desiredMerged.Protocol ||
			(found.Remark == "" && desiredMerged.Remark != "")
		if changed {
			if uerr := c.UpdateInbound(ctx, found.ID, desiredMerged); uerr != nil {
				return nil, uerr
			}
			res.Updated = true
			found = desiredMerged
			res.Inbound = found
		}
		res.Remark = found.Remark
		res.Tag = found.Tag
		res.Port = found.Port
	}
	if spec.AdoptExisting && !owned && found.ID == spec.PreferredID && spec.DirectDownload {
		patched, changed, perr := patchAdoptedInbound(found, spec)
		if perr != nil {
			return nil, perr
		}
		if changed {
			if uerr := c.UpdateInbound(ctx, found.ID, patched); uerr != nil {
				return nil, uerr
			}
			res.Updated = true
			found = patched
			res.Inbound = found
			res.Remark = found.Remark
			res.Tag = found.Tag
			res.Port = found.Port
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

// inboundHasSpecClient reports whether the inbound already contains the
// tunnel's client (matched by email or by UUID).
func inboundHasSpecClient(inb *model.XUIInbound, spec InboundSpec) bool {
	for _, cl := range parseInboundClients(inb.Settings) {
		if spec.Email != "" && strField(cl, "email") == spec.Email {
			return true
		}
		if spec.ClientUUID != "" && strField(cl, "id") == spec.ClientUUID {
			return true
		}
	}
	return false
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

// ParseClientID extracts the client identifier from a path/query value and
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
