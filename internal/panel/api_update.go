package panel

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"speedvpntunell/internal/version"
)

// Variables below are overridden in tests to keep the updater hermetic.
var (
	updateHTTPClient   = &http.Client{Timeout: 3 * time.Minute}
	updateAPIBase      = "https://api.github.com"
	updateWebBase      = "https://github.com"
	updateDownloadBase = "https://github.com/" + version.RepoSlug + "/releases/download"
	updateGOOS         = func() string { return runtime.GOOS }
	updateGOARCH       = func() string { return runtime.GOARCH }
	updateExePath      = defaultUpdateExePath
	updateRestart      = defaultUpdateRestart
)

const (
	updateMaxBinaryBytes = 128 << 20
	updateMaxSumsBytes   = 1 << 20
)

type updateRelease struct {
	Tag         string `json:"tag_name"`
	Name        string `json:"name"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	Body        string `json:"body"`
}

func defaultUpdateExePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Abs(exe)
}

// defaultUpdateRestart exits the process so systemd (Restart=always in the
// installed unit) starts the freshly written binary. Without systemd the
// process stays up and the API reports that a manual restart is required.
func defaultUpdateRestart() bool {
	if strings.TrimSpace(os.Getenv("INVOCATION_ID")) == "" {
		return false
	}
	go func() {
		time.Sleep(1500 * time.Millisecond)
		os.Exit(0)
	}()
	return true
}

func updateAssetName() string {
	return version.BinaryName + "-linux-" + updateGOARCH()
}

func updatePlatformSupport() (bool, string) {
	if updateGOOS() != "linux" {
		return false, "بروزرسانی خودکار فقط روی سرور لینوکسی (نصب‌شده با systemd) پشتیبانی می‌شود."
	}
	switch updateGOARCH() {
	case "amd64", "arm64":
	default:
		return false, "معماری " + updateGOARCH() + " برای بروزرسانی خودکار پشتیبانی نمی‌شود."
	}
	if _, err := updateExePath(); err != nil {
		return false, "مسیر اجرایی پنل قابل تشخیص نیست: " + err.Error()
	}
	return true, ""
}

// fetchLatestRelease checks GitHub for the latest published release. It uses
// the REST API first and falls back to the public /releases/latest redirect,
// which works even when the unauthenticated API rate limit is exhausted.
func fetchLatestRelease(ctx context.Context) (updateRelease, error) {
	var rel updateRelease
	apiURL := strings.TrimRight(updateAPIBase, "/") + "/repos/" + version.RepoSlug + "/releases/latest"
	body, _, err := httpGetBytes(ctx, apiURL, true, 2<<20)
	if err == nil {
		if jerr := json.Unmarshal(body, &rel); jerr != nil {
			err = jerr
		} else if strings.TrimSpace(rel.Tag) == "" {
			err = errors.New("پاسخ GitHub تگ نسخه نداشت")
		} else {
			if rel.HTMLURL == "" {
				rel.HTMLURL = updateReleasePageURL(rel.Tag)
			}
			return rel, nil
		}
	}
	apiErr := err

	webURL := strings.TrimRight(updateWebBase, "/") + "/" + version.RepoSlug + "/releases/latest"
	req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, webURL, nil)
	if rerr != nil {
		return rel, rerr
	}
	req.Header.Set("User-Agent", updateUserAgent())
	client := *updateHTTPClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, herr := client.Do(req)
	if herr != nil {
		if apiErr != nil {
			return rel, apiErr
		}
		return rel, herr
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	loc := strings.TrimSpace(resp.Header.Get("Location"))
	if resp.StatusCode < 300 || resp.StatusCode >= 400 || loc == "" {
		if apiErr != nil {
			return rel, apiErr
		}
		return rel, fmt.Errorf("بررسی نسخه از GitHub ناموفق بود (HTTP %d)", resp.StatusCode)
	}
	tag := ""
	if u, perr := url.Parse(loc); perr == nil {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 2 && parts[len(parts)-2] == "tag" {
			tag, _ = url.PathUnescape(parts[len(parts)-1])
		}
	}
	if tag == "" {
		if apiErr != nil {
			return rel, apiErr
		}
		return rel, errors.New("تگ آخرین نسخه از GitHub خوانده نشد")
	}
	rel.Tag = tag
	rel.HTMLURL = updateReleasePageURL(tag)
	rel.Name = "SpeedVPN Tunnel Panel " + tag
	return rel, nil
}

func updateReleasePageURL(tag string) string {
	return strings.TrimRight(updateWebBase, "/") + "/" + version.RepoSlug + "/releases/tag/" + url.PathEscape(tag)
}

func updateUserAgent() string {
	return version.BinaryName + "/" + version.Version
}

func httpGetBytes(ctx context.Context, rawURL string, acceptJSON bool, maxBytes int64) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", updateUserAgent())
	if acceptJSON {
		req.Header.Set("Accept", "application/vnd.github+json")
	} else {
		req.Header.Set("Accept", "application/octet-stream")
	}
	resp, err := updateHTTPClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if int64(len(data)) > maxBytes {
		return nil, resp.StatusCode, errors.New("حجم پاسخ دریافتی بیش از حد مجاز است")
	}
	return data, resp.StatusCode, nil
}

func downloadReleaseAsset(ctx context.Context, rawURL string, maxBytes int64) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, status, err := httpGetBytes(ctx, rawURL, false, maxBytes)
		if err == nil {
			return data, nil
		}
		lastErr = err
		if status == http.StatusNotFound || status == http.StatusUnauthorized || status == http.StatusForbidden {
			break
		}
		if attempt < 2 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt+1) * 1200 * time.Millisecond):
			}
		}
	}
	return nil, lastErr
}

func checksumForAsset(sums []byte, asset string) (string, bool) {
	text := strings.TrimPrefix(string(sums), "\uFEFF")
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		sum := strings.ToLower(fields[0])
		if len(sum) != sha256.Size*2 {
			continue
		}
		if _, err := hex.DecodeString(sum); err != nil {
			continue
		}
		name := strings.TrimPrefix(fields[len(fields)-1], "*")
		name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
		if name == asset {
			return sum, true
		}
	}
	return "", false
}

func verifyReleaseChecksum(sums []byte, asset string, binary []byte) error {
	expected, ok := checksumForAsset(sums, asset)
	if !ok {
		return fmt.Errorf("هش SHA-256 برای فایل %s در SHA256SUMS پیدا نشد", asset)
	}
	actual := sha256.Sum256(binary)
	actualHex := hex.EncodeToString(actual[:])
	if subtle.ConstantTimeCompare([]byte(expected), []byte(actualHex)) != 1 {
		return errors.New("هش SHA-256 فایل دانلودشده با SHA256SUMS مطابقت ندارد")
	}
	return nil
}

func looksLikeELFFile(b []byte) bool {
	return len(b) >= 4 && b[0] == 0x7f && b[1] == 'E' && b[2] == 'L' && b[3] == 'F'
}

func (s *Server) updateCheckPayload(rel updateRelease) map[string]any {
	latest := version.Normalize(rel.Tag)
	current := version.Normalize(version.Version)
	available := version.Compare(latest, current) > 0
	can, reason := updatePlatformSupport()
	return map[string]any{
		"current":          version.Version,
		"latest":           latest,
		"latest_tag":       rel.Tag,
		"update_available": available,
		"can_update":       can,
		"reason":           reason,
		"asset":            updateAssetName(),
		"release_url":      rel.HTMLURL,
		"release_notes":    rel.Body,
		"published_at":     rel.PublishedAt,
	}
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	rel, err := fetchLatestRelease(ctx)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "بررسی بروزرسانی از GitHub ناموفق بود: "+err.Error()+" — اتصال خروجی سرور به GitHub را بررسی کنید یا از دستور نصبی (install.sh update) استفاده کنید.")
		return
	}
	writeOK(w, s.updateCheckPayload(rel))
}

func (s *Server) handleUpdateApply(w http.ResponseWriter, r *http.Request) {
	if !s.updateMu.TryLock() {
		writeErr(w, http.StatusConflict, "یک بروزرسانی دیگر در حال انجام است؛ کمی بعد دوباره تلاش کنید.")
		return
	}
	defer s.updateMu.Unlock()

	can, reason := updatePlatformSupport()
	if !can {
		writeErr(w, http.StatusBadRequest, reason)
		return
	}

	// Downloading the release from Iran can take longer than the server's
	// default write timeout, so extend the deadline only for this response.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(7 * time.Minute))

	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Minute)
	defer cancel()

	metaCtx, metaCancel := context.WithTimeout(ctx, 25*time.Second)
	rel, err := fetchLatestRelease(metaCtx)
	metaCancel()
	if err != nil {
		writeErr(w, http.StatusBadGateway, "بررسی بروزرسانی از GitHub ناموفق بود: "+err.Error())
		return
	}
	latest := version.Normalize(rel.Tag)
	current := version.Normalize(version.Version)
	if latest == "" || version.Compare(latest, current) <= 0 {
		writeErr(w, http.StatusConflict, "پنل روی آخرین نسخه است ("+version.Version+"؛ آخرین نسخه: "+rel.Tag+").")
		return
	}

	asset := updateAssetName()
	base := strings.TrimRight(updateDownloadBase, "/") + "/" + url.PathEscape(rel.Tag) + "/"
	sums, err := downloadReleaseAsset(ctx, base+"SHA256SUMS", updateMaxSumsBytes)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "دانلود فایل SHA256SUMS از GitHub ناموفق بود: "+err.Error())
		return
	}
	binary, err := downloadReleaseAsset(ctx, base+asset, updateMaxBinaryBytes)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "دانلود باینری نسخه جدید از GitHub ناموفق بود: "+err.Error())
		return
	}
	if !looksLikeELFFile(binary) {
		writeErr(w, http.StatusBadGateway, "فایل دانلودشده یک باینری معتبر لینوکس نیست؛ بروزرسانی انجام نشد.")
		return
	}
	if err := verifyReleaseChecksum(sums, asset, binary); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error()+"؛ بروزرسانی انجام نشد.")
		return
	}

	exe, err := updateExePath()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "مسیر اجرایی پنل قابل تشخیص نیست: "+err.Error())
		return
	}
	if err := replaceExecutable(exe, binary); err != nil {
		writeErr(w, http.StatusInternalServerError, "نوشتن باینری جدید ناموفق بود: "+err.Error())
		return
	}

	s.audit(r, sessionFrom(r).User, "panel.update", rel.Tag, "پنل از نسخه "+version.Version+" به "+latest+" به‌روزرسانی شد")
	restarting := updateRestart()
	writeOK(w, map[string]any{
		"ok":         true,
		"from":       version.Version,
		"to":         latest,
		"tag":        rel.Tag,
		"restarting": restarting,
		"note": func() string {
			if restarting {
				return "نسخه " + latest + " نصب شد؛ پنل در حال راه‌اندازی مجدد است."
			}
			return "نسخه " + latest + " نصب شد؛ برای اعمال، سرویس speedvpntunell را ری‌استارت کنید."
		}(),
	})
}

func replaceExecutable(exe string, binary []byte) error {
	dir := filepath.Dir(exe)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return fmt.Errorf("پوشه %s در دسترس نیست", dir)
	}
	tmp, err := os.CreateTemp(dir, ".speedvpntunell-update-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(binary); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, exe); err != nil {
		if runtime.GOOS != "windows" {
			return err
		}
		// Windows cannot atomically rename over an existing file; this path is
		// only used for local preview/testing (production updates run on Linux).
		if rmErr := os.Remove(exe); rmErr != nil && !os.IsNotExist(rmErr) {
			return err
		}
		if err2 := os.Rename(tmpName, exe); err2 != nil {
			return err2
		}
	}
	cleanup = false
	return nil
}
