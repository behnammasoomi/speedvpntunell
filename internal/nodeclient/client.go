package nodeclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"speedvpntunell/internal/model"
)

// Client talks to a node agent over HTTP(S) with a bearer token. Node agents
// use a self-signed certificate generated at first start, so HTTPS endpoints
// skip CA verification (the bearer token is still encrypted in transit).
type Client struct {
	http *http.Client
}

func New() *Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true} //nolint:gosec // pinned by deployment, self-signed agent cert
	return &Client{http: &http.Client{Timeout: 20 * time.Second, Transport: tr}}
}

func (c *Client) do(ctx context.Context, node model.Node, method, path string, body any) ([]byte, time.Duration, error) {
	base := strings.TrimRight(strings.TrimSpace(node.AgentURL), "/")
	if base == "" {
		return nil, 0, errors.New("آدرس عامل نود تنظیم نشده است")
	}
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, 0, err
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, rdr)
	if err != nil {
		return nil, 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+node.AgentToken)
	req.Header.Set("Accept", "application/json")
	start := time.Now()
	resp, err := c.http.Do(req)
	elapsed := time.Since(start)
	if err != nil {
		return nil, elapsed, fmt.Errorf("اتصال به نود ناموفق بود: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, elapsed, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(raw, &e) == nil && e.Error != "" {
			msg = e.Error
		}
		if len(msg) > 400 {
			msg = msg[:400]
		}
		return raw, elapsed, fmt.Errorf("نود خطا داد (HTTP %d): %s", resp.StatusCode, msg)
	}
	return raw, elapsed, nil
}

func (c *Client) Status(ctx context.Context, node model.Node) (model.AgentStatus, float64, error) {
	var out model.AgentStatus
	raw, elapsed, err := c.do(ctx, node, http.MethodGet, "/agent/v1/status", nil)
	if err != nil {
		return out, elapsed.Seconds() * 1000, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, elapsed.Seconds() * 1000, fmt.Errorf("پاسخ نامعتبر نود: %w", err)
	}
	return out, elapsed.Seconds() * 1000, nil
}

func (c *Client) Apply(ctx context.Context, node model.Node, req model.ApplyRequest) (model.AgentTunnelStatus, error) {
	var out struct {
		Status model.AgentTunnelStatus `json:"status"`
	}
	raw, _, err := c.do(ctx, node, http.MethodPost, "/agent/v1/tunnels/apply", req)
	if err != nil {
		return out.Status, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out.Status, err
	}
	return out.Status, nil
}

func (c *Client) Stop(ctx context.Context, node model.Node, tunnelID string) error {
	_, _, err := c.do(ctx, node, http.MethodDelete, "/agent/v1/tunnels/"+url.PathEscape(tunnelID), nil)
	return err
}

func (c *Client) PathTest(ctx context.Context, node model.Node, target string, port, count int) (model.PathTestResult, error) {
	var out model.PathTestResult
	body := map[string]any{"target": target, "port": port, "count": count}
	raw, _, err := c.do(ctx, node, http.MethodPost, "/agent/v1/path-test", body)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, err
	}
	return out, nil
}
