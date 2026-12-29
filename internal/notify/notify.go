package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Dispatcher sends notifications to Telegram and/or a generic JSON webhook.
type Dispatcher struct {
	client *http.Client
}

func New() *Dispatcher {
	return &Dispatcher{client: &http.Client{Timeout: 10 * time.Second}}
}

// Send delivers text to every configured channel and joins all errors.
func (d *Dispatcher) Send(ctx context.Context, telegramToken, telegramChat, webhookURL, text string) error {
	var errs []string
	token := strings.TrimSpace(telegramToken)
	chat := strings.TrimSpace(telegramChat)
	if token != "" && chat != "" {
		if err := d.sendTelegram(ctx, token, chat, text); err != nil {
			errs = append(errs, "تلگرام: "+err.Error())
		}
	}
	if hook := strings.TrimSpace(webhookURL); hook != "" {
		if err := d.sendWebhook(ctx, hook, text); err != nil {
			errs = append(errs, "وب‌هوک: "+err.Error())
		}
	}
	if len(errs) == 0 {
		return nil
	}
	return errors.New(strings.Join(errs, " | "))
}

func (d *Dispatcher) sendTelegram(ctx context.Context, token, chat, text string) error {
	body, _ := json.Marshal(map[string]any{
		"chat_id":                  chat,
		"text":                     text,
		"disable_web_page_preview": true,
	})
	url := "https://api.telegram.org/bot" + token + "/sendMessage"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if json.Unmarshal(raw, &parsed) == nil && !parsed.OK {
		if parsed.Description != "" {
			return errors.New(parsed.Description)
		}
		return errors.New("پاسخ ناموفق از تلگرام")
	}
	return nil
}

func (d *Dispatcher) sendWebhook(ctx context.Context, hook, text string) error {
	body, _ := json.Marshal(map[string]any{
		"source": "speedvpntunell",
		"text":   text,
		"time":   time.Now().UTC(),
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hook, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "SpeedVPNTunnelPanel")
	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}
