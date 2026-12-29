package panel

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"speedvpntunell/internal/auth"
	"speedvpntunell/internal/model"
	"speedvpntunell/internal/version"
)

var usernameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{2,31}$`)

func validUsername(u string) bool { return usernameRe.MatchString(u) }

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		TOTP     string `json:"totp"`
	}
	if err := decodeJSON(r, &req, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ip := clientIP(r)
	if err := s.authMgr.CheckLoginRate(ip); err != nil {
		writeErr(w, http.StatusTooManyRequests, "تلاش‌های ناموفق زیاد بوده است؛ چند دقیقه دیگر دوباره امتحان کنید")
		return
	}
	settings := s.store.Settings()
	if settings.AdminHash == "" {
		writeErr(w, http.StatusConflict, "پنل هنوز راه‌اندازی نشده است")
		return
	}
	userOK := subtle.ConstantTimeCompare([]byte(strings.TrimSpace(req.Username)), []byte(settings.AdminUser)) == 1
	passOK := auth.VerifyPassword(settings.AdminHash, req.Password)
	totpOK := true
	if settings.TOTPEnabled {
		totpOK = auth.VerifyTOTP(settings.TOTPSecret, req.TOTP, time.Now())
	}
	if !userOK || !passOK || !totpOK {
		s.authMgr.RecordLoginFailure(ip)
		s.audit(r, strings.TrimSpace(req.Username), "login.failed", "", "نام کاربری، رمز عبور یا کد تأیید نادرست")
		writeErr(w, http.StatusUnauthorized, "نام کاربری، رمز عبور یا کد تأیید نادرست است")
		return
	}
	s.authMgr.ResetLoginFailures(ip)
	token, sess, err := s.authMgr.NewSession(settings.AdminUser)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "ایجاد نشست ناموفق بود")
		return
	}
	s.setSessionCookie(w, r, token)
	s.audit(r, settings.AdminUser, "login.success", "", "")
	writeOK(w, map[string]any{
		"user":    sess.User,
		"csrf":    sess.CSRF,
		"base":    s.base,
		"version": version.Version,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		s.authMgr.Revoke(c.Value)
	}
	s.clearSessionCookie(w, r)
	if sess := sessionFrom(r); sess != nil {
		s.audit(r, sess.User, "logout", "", "")
	}
	writeOK(w, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	sess := sessionFrom(r)
	settings := s.store.Settings()
	writeOK(w, map[string]any{
		"user":         sess.User,
		"csrf":         sess.CSRF,
		"base":         s.base,
		"version":      version.Version,
		"product":      version.ProductName,
		"role":         settings.Role,
		"dry_run":      s.dryRun,
		"totp_enabled": settings.TOTPEnabled,
	})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := decodeJSON(r, &req, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	settings := s.store.Settings()
	if !auth.VerifyPassword(settings.AdminHash, req.Current) {
		// Deliberately not 401: the session is still valid and the UI treats
		// 401 globally as "session expired" by redirecting to the login page.
		writeErr(w, http.StatusBadRequest, "رمز عبور فعلی نادرست است")
		return
	}
	if len(req.New) < 10 {
		writeErr(w, http.StatusBadRequest, "رمز عبور جدید باید حداقل ۱۰ کاراکتر باشد")
		return
	}
	if req.New == req.Current {
		writeErr(w, http.StatusBadRequest, "رمز عبور جدید نباید با رمز فعلی یکسان باشد")
		return
	}
	hash, err := auth.HashPassword(req.New)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "تعیین رمز عبور ناموفق بود: "+err.Error())
		return
	}
	if err := s.store.UpdateSettings(func(sp *model.Settings) error {
		sp.AdminHash = hash
		return nil
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "ذخیره تنظیمات ناموفق بود")
		return
	}
	// Rotate the current session so the old cookie can no longer be reused.
	if c, err := r.Cookie(sessionCookie); err == nil {
		s.authMgr.Revoke(c.Value)
	}
	auditSess := sessionFrom(r)
	s.audit(r, auditSess.User, "account.password", settings.AdminUser, "رمز عبور تغییر کرد")
	resp := map[string]any{"ok": true}
	token, sess, err := s.authMgr.NewSession(settings.AdminUser)
	if err == nil {
		s.setSessionCookie(w, r, token)
		resp["csrf"] = sess.CSRF
	} else {
		resp["note"] = "رمز عبور تغییر کرد اما تمدید نشست ناموفق بود؛ دوباره وارد شوید."
	}
	writeOK(w, resp)
}

func (s *Server) handleTOTPSetup(w http.ResponseWriter, r *http.Request) {
	settings := s.store.Settings()
	if settings.TOTPEnabled {
		writeOK(w, map[string]any{"enabled": true})
		return
	}
	secret := auth.NewTOTPSecret()
	writeOK(w, map[string]any{
		"enabled": false,
		"secret":  secret,
		"account": settings.AdminUser,
		"issuer":  version.ProductName,
		"uri":     auth.TOTPURI(version.ProductName, settings.AdminUser, secret),
	})
}

func (s *Server) handleTOTPEnable(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Secret string `json:"secret"`
		Code   string `json:"code"`
	}
	if err := decodeJSON(r, &req, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	secret := strings.ToUpper(strings.TrimSpace(req.Secret))
	if _, err := auth.TOTPCode(secret, time.Now()); err != nil {
		writeErr(w, http.StatusBadRequest, "کلید TOTP نامعتبر است")
		return
	}
	if !auth.VerifyTOTP(secret, req.Code, time.Now()) {
		writeErr(w, http.StatusBadRequest, "کد ۶ رقمی تأییدکننده نادرست است")
		return
	}
	if err := s.store.UpdateSettings(func(sp *model.Settings) error {
		sp.TOTPSecret = secret
		sp.TOTPEnabled = true
		return nil
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "ذخیره تنظیمات ناموفق بود")
		return
	}
	s.audit(r, sessionFrom(r).User, "account.totp.enable", "", "")
	writeOK(w, map[string]any{"ok": true, "enabled": true})
}

func (s *Server) handleTOTPDisable(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := decodeJSON(r, &req, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	settings := s.store.Settings()
	if !auth.VerifyPassword(settings.AdminHash, req.Password) {
		writeErr(w, http.StatusBadRequest, "رمز عبور نادرست است")
		return
	}
	if settings.TOTPEnabled && !auth.VerifyTOTP(settings.TOTPSecret, req.Code, time.Now()) {
		writeErr(w, http.StatusBadRequest, "کد ۶ رقمی تأییدکننده نادرست است")
		return
	}
	if err := s.store.UpdateSettings(func(sp *model.Settings) error {
		sp.TOTPSecret = ""
		sp.TOTPEnabled = false
		return nil
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, "ذخیره تنظیمات ناموفق بود")
		return
	}
	s.audit(r, sessionFrom(r).User, "account.totp.disable", "", "")
	writeOK(w, map[string]any{"ok": true, "enabled": false})
}

func (s *Server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	writeOK(w, map[string]any{
		"initialized": s.initialized(),
		"version":     version.Version,
	})
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if s.initialized() {
		writeErr(w, http.StatusConflict, "پنل قبلاً راه‌اندازی شده است")
		return
	}
	ip := clientIP(r)
	if err := s.authMgr.CheckLoginRate(ip); err != nil {
		writeErr(w, http.StatusTooManyRequests, "تلاش‌های زیاد؛ کمی بعد دوباره امتحان کنید")
		return
	}
	var req struct {
		SetupCode string `json:"setup_code"`
		Username  string `json:"username"`
		Password  string `json:"password"`
	}
	if err := decodeJSON(r, &req, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	want := s.SetupCode()
	got := strings.TrimSpace(req.SetupCode)
	if want == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		s.authMgr.RecordLoginFailure(ip)
		writeErr(w, http.StatusForbidden, "کد راه‌اندازی اولیه نادرست است")
		return
	}
	username := strings.TrimSpace(req.Username)
	if !validUsername(username) {
		writeErr(w, http.StatusBadRequest, "نام کاربری باید ۳ تا ۳۲ کاراکتر و شامل حروف انگلیسی، عدد، نقطه، خط تیره یا زیرخط باشد")
		return
	}
	if len(req.Password) < 10 {
		writeErr(w, http.StatusBadRequest, "رمز عبور مدیر باید حداقل ۱۰ کاراکتر باشد")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "تعیین رمز عبور ناموفق بود: "+err.Error())
		return
	}
	err = s.store.UpdateSettings(func(sp *model.Settings) error {
		if sp.AdminHash != "" {
			return errors.New("already initialized")
		}
		if sp.SessionSecret == "" || sp.AgentToken == "" || sp.PanelPath == "" {
			return fmt.Errorf("panel settings were not prepared")
		}
		sp.AdminUser = username
		sp.AdminHash = hash
		sp.InitializedAt = time.Now().UTC()
		return nil
	})
	if err != nil {
		writeErr(w, http.StatusConflict, "راه‌اندازی ناموفق بود: "+err.Error())
		return
	}
	s.clearSetupCode()
	s.authMgr.ResetLoginFailures(ip)
	token, sess, err := s.authMgr.NewSession(username)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "ایجاد نشست ناموفق بود")
		return
	}
	s.setSessionCookie(w, r, token)
	s.audit(r, username, "setup.completed", "", "حساب مدیر ساخته شد")
	writeOK(w, map[string]any{"ok": true, "user": username, "csrf": sess.CSRF, "base": s.base})
}
