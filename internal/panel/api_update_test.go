package panel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"speedvpntunell/internal/version"
)

const testReleaseTag = "v9.9.9"

var testNewBinary = []byte{0x7f, 'E', 'L', 'F', 2, 1, 1, 0, 's', 'v', 'p', '-', 'n', 'e', 'w'}

type updateMockOpts struct {
	sums        string
	binary      []byte
	apiStatus   int
	webStatus   int
	webRedirect bool
}

func setupUpdateMock(t *testing.T, opts updateMockOpts) (string, *int, *string) {
	t.Helper()
	if opts.binary == nil {
		opts.binary = testNewBinary
	}
	if opts.sums == "" {
		sum := sha256.Sum256(opts.binary)
		opts.sums = hex.EncodeToString(sum[:]) + "  speedvpntunell-linux-amd64\n"
	}
	if opts.apiStatus == 0 {
		opts.apiStatus = http.StatusOK
	}
	if opts.webStatus == 0 {
		opts.webStatus = http.StatusFound
	}

	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/repos/behnammasoomi/speedvpntunell/releases/latest":
			if opts.apiStatus != http.StatusOK {
				http.Error(w, "nope", opts.apiStatus)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":     testReleaseTag,
				"name":         "SpeedVPN Tunnel Panel " + testReleaseTag,
				"html_url":     "https://github.com/behnammasoomi/speedvpntunell/releases/tag/" + testReleaseTag,
				"body":         "notes",
				"published_at": "2026-12-29T00:00:00Z",
			})
		case r.URL.Path == "/behnammasoomi/speedvpntunell/releases/latest":
			if opts.webStatus == http.StatusFound {
				w.Header().Set("Location", "/behnammasoomi/speedvpntunell/releases/tag/"+testReleaseTag)
				w.WriteHeader(http.StatusFound)
				return
			}
			http.Error(w, "nope", opts.webStatus)
		case strings.HasSuffix(r.URL.Path, "/SHA256SUMS"):
			_, _ = w.Write([]byte(opts.sums))
		case strings.HasSuffix(r.URL.Path, "/speedvpntunell-linux-amd64"):
			if opts.apiStatus == http.StatusBadGateway {
				http.Error(w, "asset failed", http.StatusBadGateway)
				return
			}
			_, _ = w.Write(opts.binary)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(gh.Close)

	oldClient, oldAPI, oldWeb, oldDown := updateHTTPClient, updateAPIBase, updateWebBase, updateDownloadBase
	oldGOOS, oldGOARCH, oldExe, oldRestart := updateGOOS, updateGOARCH, updateExePath, updateRestart
	t.Cleanup(func() {
		updateHTTPClient, updateAPIBase, updateWebBase, updateDownloadBase = oldClient, oldAPI, oldWeb, oldDown
		updateGOOS, updateGOARCH, updateExePath, updateRestart = oldGOOS, oldGOARCH, oldExe, oldRestart
	})

	updateHTTPClient = &http.Client{Timeout: 10 * time.Second}
	updateAPIBase = gh.URL
	updateWebBase = gh.URL
	updateDownloadBase = gh.URL + "/download"
	updateGOOS = func() string { return "linux" }
	updateGOARCH = func() string { return "amd64" }

	dir := t.TempDir()
	exe := filepath.Join(dir, "speedvpntunell")
	if err := os.WriteFile(exe, []byte("old-binary"), 0o755); err != nil {
		t.Fatalf("write old exe: %v", err)
	}
	updateExePath = func() (string, error) { return exe, nil }
	restartCalls := 0
	updateRestart = func() bool {
		restartCalls++
		return true
	}
	return exe, &restartCalls, &gh.URL
}

func TestPanelUpdateRequiresAuth(t *testing.T) {
	setupUpdateMock(t, updateMockOpts{})
	p := newTestPanel(t, true)
	expectStatus(t, "update check without login", p.request(http.MethodGet, "/panel/api/update/check", nil), http.StatusUnauthorized)
	expectStatus(t, "update apply without login", p.request(http.MethodPost, "/panel/api/update/apply", map[string]any{}), http.StatusUnauthorized)
}

func TestPanelUpdateCheckApplyAndAudit(t *testing.T) {
	exe, restartCalls, _ := setupUpdateMock(t, updateMockOpts{})
	p := newTestPanel(t, true)
	if r := p.login(testAdminUser, testAdminPass, ""); r.status != http.StatusOK {
		t.Fatalf("login: %d %s", r.status, r.body)
	}

	chk := p.request(http.MethodGet, "/panel/api/update/check", nil)
	expectStatus(t, "update check", chk, http.StatusOK)
	obj := chk.obj(t)
	if obj["update_available"] != true || obj["can_update"] != true || obj["latest"] != "9.9.9" {
		t.Fatalf("unexpected check payload: %s", chk.body)
	}
	if obj["asset"] != "speedvpntunell-linux-amd64" {
		t.Fatalf("unexpected asset: %v", obj["asset"])
	}

	expectStatus(t, "update apply without csrf", p.request(http.MethodPost, "/panel/api/update/apply", map[string]any{}, withoutCSRF), http.StatusForbidden)

	apply := p.request(http.MethodPost, "/panel/api/update/apply", map[string]any{})
	expectStatus(t, "update apply", apply, http.StatusOK)
	res := apply.obj(t)
	if res["ok"] != true || res["to"] != "9.9.9" || res["restarting"] != true {
		t.Fatalf("unexpected apply payload: %s", apply.body)
	}
	if *restartCalls != 1 {
		t.Fatalf("restart calls = %d, want 1", *restartCalls)
	}
	got, err := os.ReadFile(exe)
	if err != nil {
		t.Fatalf("read exe: %v", err)
	}
	if string(got) != string(testNewBinary) {
		t.Fatalf("exe was not replaced with new binary: %q", got)
	}
	// Audit entry should be recorded.
	logs := p.srv.store.AuditLogs(20)
	found := false
	for _, l := range logs {
		if l.Action == "panel.update" && strings.Contains(l.Detail, "9.9.9") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("panel.update audit entry not found: %+v", logs)
	}
}

func TestPanelUpdateSkipsWhenCurrentOrChecksumMismatch(t *testing.T) {
	exe, _, _ := setupUpdateMock(t, updateMockOpts{sums: strings.Repeat("0", 64) + "  speedvpntunell-linux-amd64\n"})
	p := newTestPanel(t, true)
	if r := p.login(testAdminUser, testAdminPass, ""); r.status != http.StatusOK {
		t.Fatalf("login: %d %s", r.status, r.body)
	}
	resp := p.request(http.MethodPost, "/panel/api/update/apply", map[string]any{})
	expectStatus(t, "checksum mismatch", resp, http.StatusBadGateway)
	if !strings.Contains(resp.obj(t)["error"].(string), "SHA-256") {
		t.Fatalf("expected checksum error, got %s", resp.body)
	}
	got, _ := os.ReadFile(exe)
	if string(got) != "old-binary" {
		t.Fatalf("exe changed after checksum failure: %q", got)
	}
}

func TestPanelUpdateUnsupportedPlatform(t *testing.T) {
	setupUpdateMock(t, updateMockOpts{})
	updateGOOS = func() string { return "windows" }
	p := newTestPanel(t, true)
	if r := p.login(testAdminUser, testAdminPass, ""); r.status != http.StatusOK {
		t.Fatalf("login: %d %s", r.status, r.body)
	}
	chk := p.request(http.MethodGet, "/panel/api/update/check", nil)
	expectStatus(t, "check unsupported", chk, http.StatusOK)
	obj := chk.obj(t)
	if obj["can_update"] != false || strings.TrimSpace(obj["reason"].(string)) == "" {
		t.Fatalf("expected unsupported reason: %s", chk.body)
	}
	resp := p.request(http.MethodPost, "/panel/api/update/apply", map[string]any{})
	expectStatus(t, "apply unsupported", resp, http.StatusBadRequest)
}

func TestPanelUpdateFallsBackToReleaseRedirect(t *testing.T) {
	_, _, _ = setupUpdateMock(t, updateMockOpts{apiStatus: http.StatusForbidden})
	p := newTestPanel(t, true)
	if r := p.login(testAdminUser, testAdminPass, ""); r.status != http.StatusOK {
		t.Fatalf("login: %d %s", r.status, r.body)
	}
	chk := p.request(http.MethodGet, "/panel/api/update/check", nil)
	expectStatus(t, "check fallback", chk, http.StatusOK)
	obj := chk.obj(t)
	if obj["latest"] != "9.9.9" || obj["update_available"] != true {
		t.Fatalf("unexpected fallback payload: %s", chk.body)
	}
}

func TestPanelUpdateNetworkFailure(t *testing.T) {
	_, _, _ = setupUpdateMock(t, updateMockOpts{apiStatus: http.StatusBadGateway, webStatus: http.StatusBadGateway})
	p := newTestPanel(t, true)
	if r := p.login(testAdminUser, testAdminPass, ""); r.status != http.StatusOK {
		t.Fatalf("login: %d %s", r.status, r.body)
	}
	resp := p.request(http.MethodGet, "/panel/api/update/check", nil)
	expectStatus(t, "check failure", resp, http.StatusBadGateway)
	if !strings.Contains(resp.obj(t)["error"].(string), "GitHub") {
		t.Fatalf("expected GitHub error, got %s", resp.body)
	}
}

func TestPanelUpdateAlreadyLatest(t *testing.T) {
	_, restartCalls, _ := setupUpdateMock(t, updateMockOpts{})
	oldVersion := version.Version
	version.Version = "10.0.0"
	t.Cleanup(func() { version.Version = oldVersion })

	p := newTestPanel(t, true)
	if r := p.login(testAdminUser, testAdminPass, ""); r.status != http.StatusOK {
		t.Fatalf("login: %d %s", r.status, r.body)
	}
	chk := p.request(http.MethodGet, "/panel/api/update/check", nil)
	expectStatus(t, "check latest", chk, http.StatusOK)
	if chk.obj(t)["update_available"] != false {
		t.Fatalf("expected update_available=false: %s", chk.body)
	}
	resp := p.request(http.MethodPost, "/panel/api/update/apply", map[string]any{})
	expectStatus(t, "apply latest", resp, http.StatusConflict)
	if *restartCalls != 0 {
		t.Fatalf("restart should not be called, got %d", *restartCalls)
	}
}

func TestReplaceExecutableKeepsContent(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "bin")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	payload := []byte("new-binary-content")
	if err := replaceExecutable(exe, payload); err != nil {
		t.Fatalf("replaceExecutable: %v", err)
	}
	got, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatalf("content = %q, want %q", got, payload)
	}
}

func TestVerifyReleaseChecksumVariants(t *testing.T) {
	sum := sha256.Sum256(testNewBinary)
	hexSum := hex.EncodeToString(sum[:])
	for _, sums := range []string{
		hexSum + "  speedvpntunell-linux-amd64\n",
		"\uFEFF" + strings.ToUpper(hexSum) + " *speedvpntunell-linux-amd64\r\n",
		"# comment\n" + hexSum + "  ./dist/speedvpntunell-linux-amd64\n",
	} {
		if err := verifyReleaseChecksum([]byte(sums), "speedvpntunell-linux-amd64", testNewBinary); err != nil {
			t.Fatalf("verifyReleaseChecksum(%q): %v", sums, err)
		}
	}
	if err := verifyReleaseChecksum([]byte(hexSum+"  other-asset\n"), "speedvpntunell-linux-amd64", testNewBinary); err == nil {
		t.Fatal("expected missing asset error")
	}
}

func TestUpdateAssetNameAndPlatform(t *testing.T) {
	oldGOOS, oldGOARCH := updateGOOS, updateGOARCH
	t.Cleanup(func() { updateGOOS, updateGOARCH = oldGOOS, oldGOARCH })
	updateGOOS = func() string { return "linux" }
	updateGOARCH = func() string { return "arm64" }
	if got := updateAssetName(); got != "speedvpntunell-linux-arm64" {
		t.Fatalf("asset = %q", got)
	}
	updateGOOS = func() string { return "darwin" }
	if ok, _ := updatePlatformSupport(); ok {
		t.Fatal("darwin must not be supported")
	}
	updateGOOS = func() string { return "linux" }
	updateGOARCH = func() string { return "386" }
	if ok, _ := updatePlatformSupport(); ok {
		t.Fatal("386 must not be supported")
	}
}
