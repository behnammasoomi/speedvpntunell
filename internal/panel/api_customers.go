package panel

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"speedvpntunell/internal/model"
)

const (
	customerStatusActive    = "active"
	customerStatusSuspended = "suspended"
	customerStatusBlocked   = "blocked"
	customerStatusExpired   = "expired"
	customerStatusOverQuota = "over_quota"

	customerHistoryLimit = 100
	bytesPerGB           = 1024 * 1024 * 1024
)

// ---------- inputs ----------

type planInput struct {
	Name        *string  `json:"name"`
	Days        *int     `json:"days"`
	TrafficGB   *float64 `json:"traffic_gb"`
	PriceToman  *int64   `json:"price_toman"`
	Description *string  `json:"description"`
}

type customerInput struct {
	Name      *string  `json:"name"`
	Contact   *string  `json:"contact"`
	Notes     *string  `json:"notes"`
	PlanID    *string  `json:"plan_id"`
	Days      *int     `json:"days"`
	TrafficGB *float64 `json:"traffic_gb"`
	ExpiresAt *string  `json:"expires_at"`
}

// ---------- views ----------

type customerTunnelRef struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Engine      string `json:"engine"`
	Protocol    string `json:"protocol"`
	PublicPort  int    `json:"public_port"`
	TargetPort  int    `json:"target_port,omitempty"`
	Enabled     bool   `json:"enabled"`
	AutoStart   bool   `json:"auto_start"`
	Status      string `json:"status"`
	RXBytes     uint64 `json:"rx_bytes,omitempty"`
	TXBytes     uint64 `json:"tx_bytes,omitempty"`
	CustomerID  string `json:"customer_id,omitempty"`
	StatusLabel string `json:"status_label,omitempty"`
}

type customerView struct {
	model.Customer
	PlanName       string              `json:"plan_name,omitempty"`
	Status         string              `json:"status"`
	StatusLabel    string              `json:"status_label,omitempty"`
	DaysLeft       int                 `json:"days_left"`
	TrafficUsedPct float64             `json:"traffic_used_pct,omitempty"`
	Tunnels        []customerTunnelRef `json:"tunnels"`
}

// ---------- entitlement rules ----------

// customerStatusReason returns the blocking reason for a customer, or "" when
// the customer's tunnels are allowed to run.
func customerStatusReason(c model.Customer, now time.Time) string {
	if c.Blocked {
		return customerStatusBlocked
	}
	if !c.ExpiresAt.IsZero() && !now.Before(c.ExpiresAt) {
		return customerStatusExpired
	}
	if c.TrafficLimitBytes > 0 && c.TrafficUsedBytes >= c.TrafficLimitBytes {
		return customerStatusOverQuota
	}
	return ""
}

func customerReasonLabel(reason string) string {
	switch reason {
	case customerStatusBlocked:
		return "مسدود شده توسط مدیر"
	case customerStatusExpired:
		return "پایان مدت پلن"
	case customerStatusOverQuota:
		return "اتمام حجم پلن"
	case customerStatusSuspended:
		return "معلق شده"
	default:
		return "فعال"
	}
}

func gbToBytes(gb float64) int64 {
	return int64(math.Round(gb * bytesPerGB))
}

func appendCustomerHistory(c *model.Customer, kind, detail string) {
	c.History = append(c.History, model.CustomerEvent{Time: time.Now().UTC(), Kind: kind, Detail: detail})
	if len(c.History) > customerHistoryLimit {
		c.History = append([]model.CustomerEvent(nil), c.History[len(c.History)-customerHistoryLimit:]...)
	}
}

func actorLabel(actor string) string {
	if strings.TrimSpace(actor) == "" {
		return "system"
	}
	return actor
}

// customerAllowsTunnel reports whether a tunnel owned by a customer may run.
func (s *Server) customerAllowsTunnel(t model.Tunnel, now time.Time) bool {
	if t.CustomerID == "" {
		return true
	}
	c, ok := s.store.Customer(t.CustomerID)
	if !ok {
		return false
	}
	return !c.Suspended && customerStatusReason(c, now) == ""
}

// ---------- plans ----------

func applyPlanInput(base model.Plan, in planInput) (model.Plan, error) {
	p := base
	if in.Name != nil {
		p.Name = strings.TrimSpace(*in.Name)
	}
	if in.Days != nil {
		p.Days = *in.Days
	}
	if in.TrafficGB != nil {
		p.TrafficGB = *in.TrafficGB
	}
	if in.PriceToman != nil {
		p.PriceToman = *in.PriceToman
	}
	if in.Description != nil {
		p.Description = strings.TrimSpace(*in.Description)
	}
	if p.Name == "" || len([]rune(p.Name)) > 80 || !validShortText(p.Name, 240) {
		return p, errors.New("نام پلن الزامی است (حداکثر ۸۰ کاراکتر)")
	}
	if p.Days < 1 || p.Days > 3650 {
		return p, errors.New("مدت پلن باید بین ۱ تا ۳۶۵۰ روز باشد")
	}
	if p.TrafficGB < 0 || p.TrafficGB > 1000000 || math.IsNaN(p.TrafficGB) || math.IsInf(p.TrafficGB, 0) {
		return p, errors.New("حجم پلن باید عددی بین ۰ (نامحدود) تا ۱۰۰۰۰۰۰ گیگابایت باشد")
	}
	if p.PriceToman < 0 || p.PriceToman > 1_000_000_000_000 {
		return p, errors.New("قیمت پلن نامعتبر است")
	}
	if len([]rune(p.Description)) > 500 || !validShortText(p.Description, 2000) {
		return p, errors.New("توضیح پلن حداکثر ۵۰۰ کاراکتر است")
	}
	return p, nil
}

func (s *Server) handlePlansList(w http.ResponseWriter, r *http.Request) {
	plans := s.store.Plans()
	if plans == nil {
		plans = []model.Plan{}
	}
	writeOK(w, map[string]any{"plans": plans})
}

func (s *Server) handlePlanCreate(w http.ResponseWriter, r *http.Request) {
	var in planInput
	if err := decodeJSON(r, &in, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	p, err := applyPlanInput(model.Plan{ID: model.NewID("plan")}, in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.UpsertPlan(p); err != nil {
		writeErr(w, http.StatusInternalServerError, "ذخیره پلن ناموفق بود")
		return
	}
	s.audit(r, sessionFrom(r).User, "plan.create", p.ID, p.Name)
	writeJSON(w, http.StatusCreated, map[string]any{"plan": p})
}

func (s *Server) handlePlanUpdate(w http.ResponseWriter, r *http.Request) {
	cur, ok := s.store.Plan(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "پلن پیدا نشد")
		return
	}
	var in planInput
	if err := decodeJSON(r, &in, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	next, err := applyPlanInput(cur, in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.UpsertPlan(next); err != nil {
		writeErr(w, http.StatusInternalServerError, "ذخیره پلن ناموفق بود")
		return
	}
	s.audit(r, sessionFrom(r).User, "plan.update", next.ID, next.Name)
	writeOK(w, map[string]any{"plan": next})
}

func (s *Server) handlePlanDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, ok := s.store.Plan(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "پلن پیدا نشد")
		return
	}
	used := 0
	for _, c := range s.store.Customers() {
		if c.PlanID == id {
			used++
		}
	}
	if used > 0 {
		writeErr(w, http.StatusConflict, fmt.Sprintf("این پلن به %d مشتری اختصاص دارد؛ ابتدا پلن آن‌ها را تغییر دهید", used))
		return
	}
	if !s.store.DeletePlan(id) {
		writeErr(w, http.StatusNotFound, "پلن پیدا نشد")
		return
	}
	s.audit(r, sessionFrom(r).User, "plan.delete", id, p.Name)
	writeOK(w, map[string]any{"ok": true})
}

// ---------- customer views ----------

func (s *Server) viewCustomer(c model.Customer, plans []model.Plan, tunnels []model.Tunnel, now time.Time) customerView {
	v := customerView{Customer: c, Tunnels: []customerTunnelRef{}}
	for _, p := range plans {
		if p.ID == c.PlanID {
			v.PlanName = p.Name
			break
		}
	}
	reason := customerStatusReason(c, now)
	switch {
	case reason != "":
		v.Status = reason
	case c.Suspended:
		v.Status = customerStatusSuspended
	default:
		v.Status = customerStatusActive
	}
	v.StatusLabel = customerReasonLabel(v.Status)
	if !c.ExpiresAt.IsZero() {
		v.DaysLeft = int(math.Ceil(c.ExpiresAt.Sub(now).Hours() / 24))
	}
	if c.TrafficLimitBytes > 0 {
		pct := float64(c.TrafficUsedBytes) / float64(c.TrafficLimitBytes) * 100
		if pct > 999 {
			pct = 999
		}
		v.TrafficUsedPct = math.Round(pct*10) / 10
	}
	for _, t := range tunnels {
		if t.CustomerID != c.ID {
			continue
		}
		v.Tunnels = append(v.Tunnels, customerTunnelRef{
			ID: t.ID, Name: t.Name, Engine: t.Engine, Protocol: t.Protocol,
			PublicPort: t.PublicPort, TargetPort: t.TargetPort, Enabled: t.Enabled,
			AutoStart: t.AutoStart, Status: t.Status, RXBytes: t.RXBytes, TXBytes: t.TXBytes,
			CustomerID: t.CustomerID, StatusLabel: statusLabel(t.Status),
		})
	}
	return v
}

func (s *Server) customerViewByID(id string) (customerView, bool) {
	c, ok := s.store.Customer(id)
	if !ok {
		return customerView{}, false
	}
	return s.viewCustomer(c, s.store.Plans(), s.store.Tunnels(), time.Now().UTC()), true
}

// ---------- usage accounting & enforcement ----------

// accountCustomerUsage turns the growth of RX+TX counters of customer-owned
// tunnels into customer traffic usage. Counters are cumulative per interface;
// a decrease means the interface was recreated, so the new value is counted.
func (s *Server) accountCustomerUsage() {
	deltas := map[string]int64{}
	active := map[string]bool{}
	s.usageMu.Lock()
	for _, t := range s.store.Tunnels() {
		if t.CustomerID == "" {
			continue
		}
		active[t.ID] = true
		cur := t.RXBytes + t.TXBytes
		prev, seen := s.usageSeen[t.ID]
		s.usageSeen[t.ID] = cur
		if !seen {
			continue
		}
		var d uint64
		if cur >= prev {
			d = cur - prev
		} else {
			d = cur
		}
		if d > 0 {
			deltas[t.CustomerID] += int64(d)
		}
	}
	for id := range s.usageSeen {
		if !active[id] {
			delete(s.usageSeen, id)
		}
	}
	s.usageMu.Unlock()
	for id, d := range deltas {
		if d <= 0 {
			continue
		}
		_, _ = s.store.UpdateCustomer(id, func(c *model.Customer) {
			c.TrafficUsedBytes += d
		})
	}
}

// reconcileCustomer enforces a customer's entitlement: when the plan has
// ended, traffic is exhausted, or the customer is blocked, linked tunnels are
// stopped; when the customer becomes entitled again, enabled auto-start
// tunnels are brought back up. actor is recorded in audit/history (use
// "system" for the background loop).
func (s *Server) reconcileCustomer(ctx context.Context, id, actor string) []string {
	s.custMu.Lock()
	defer s.custMu.Unlock()

	c, ok := s.store.Customer(id)
	if !ok {
		return nil
	}
	now := time.Now().UTC()
	reason := customerStatusReason(c, now)
	var linked []model.Tunnel
	for _, t := range s.store.Tunnels() {
		if t.CustomerID == id {
			linked = append(linked, t)
		}
	}
	var warnings []string

	if reason != "" {
		if !c.Suspended || c.SuspendReason != reason {
			c.Suspended = true
			c.SuspendReason = reason
			appendCustomerHistory(&c, "suspended", customerReasonLabel(reason))
			_ = s.store.UpsertCustomer(c)
			s.audit(nil, actorLabel(actor), "customer.suspend", c.ID, c.Name+": "+customerReasonLabel(reason))
			s.notifyEvent("cust:"+c.ID+":state", fmt.Sprintf("مشتری «%s» به دلیل %s معلق شد و تونل‌هایش متوقف شدند.", c.Name, customerReasonLabel(reason)), 2*time.Minute)
		}
		for _, t := range linked {
			if t.Status != model.StatusRunning && t.Status != model.StatusDegraded && t.Status != model.StatusError {
				continue
			}
			node, ok := s.store.Node(t.NodeID)
			if !ok {
				continue
			}
			s.opMu.Lock()
			sctx, cancel := context.WithTimeout(ctx, autoRestartTimeout)
			w := s.stopTunnelLocked(sctx, t, node)
			cancel()
			s.opMu.Unlock()
			warnings = append(warnings, w...)
			s.audit(nil, actorLabel(actor), "customer.tunnel.stop", t.ID, t.Name+" ("+c.Name+")")
		}
		return warnings
	}

	if !c.Suspended && c.SuspendReason == "" {
		return nil
	}
	// Entitled again: lift the suspension, then bring auto-start tunnels back.
	c.Suspended = false
	c.SuspendReason = ""
	appendCustomerHistory(&c, "reactivated", "پلن دوباره فعال شد")
	if err := s.store.UpsertCustomer(c); err != nil {
		warnings = append(warnings, "ذخیره وضعیت مشتری ناموفق بود: "+err.Error())
		return warnings
	}
	s.audit(nil, actorLabel(actor), "customer.reactivate", c.ID, c.Name)
	s.notifyEvent("cust:"+c.ID+":state", fmt.Sprintf("مشتری «%s» دوباره فعال شد.", c.Name), 2*time.Minute)
	for _, t := range linked {
		if !t.Enabled || !t.AutoStart {
			continue
		}
		fresh, ok := s.store.Tunnel(t.ID)
		if !ok || fresh.CustomerID != id {
			continue
		}
		node, ok := s.store.Node(fresh.NodeID)
		if !ok {
			continue
		}
		s.opMu.Lock()
		actx, cancel := context.WithTimeout(ctx, autoRestartTimeout)
		res := s.applyTunnelLocked(actx, fresh, node)
		cancel()
		s.opMu.Unlock()
		if res.OK {
			s.audit(nil, actorLabel(actor), "customer.tunnel.apply", fresh.ID, fresh.Name+" ("+c.Name+")")
		} else {
			warnings = append(warnings, fresh.Name+": "+firstNonEmptyStr(res.Error, res.Message))
		}
	}
	return warnings
}

// runCustomerChecks accounts usage, sends one-time reminders and reconciles
// every customer. It runs at the beginning of each background health pass.
func (s *Server) runCustomerChecks(ctx context.Context) {
	s.accountCustomerUsage()
	now := time.Now().UTC()
	for _, c := range s.store.Customers() {
		if ctx.Err() != nil {
			return
		}
		changed := false
		if !c.Reminder90 && c.TrafficLimitBytes > 0 && c.TrafficUsedBytes < c.TrafficLimitBytes &&
			float64(c.TrafficUsedBytes) >= 0.9*float64(c.TrafficLimitBytes) {
			c.Reminder90 = true
			changed = true
			appendCustomerHistory(&c, "reminder", "۹۰٪ حجم پلن مصرف شد")
			s.notifyEvent("cust:"+c.ID+":r90", fmt.Sprintf("مشتری «%s» به ۹۰٪ حجم پلن رسیده است (%s از %s).", c.Name, fmtBytesIEC(c.TrafficUsedBytes), fmtBytesIEC(c.TrafficLimitBytes)), 6*time.Hour)
		}
		if !c.ExpiresAt.IsZero() {
			left := c.ExpiresAt.Sub(now)
			if left > 0 && left <= 24*time.Hour && !c.Reminder1d {
				c.Reminder1d = true
				changed = true
				appendCustomerHistory(&c, "reminder", "کمتر از ۱ روز تا پایان پلن")
				s.notifyEvent("cust:"+c.ID+":r1d", fmt.Sprintf("کمتر از ۱ روز تا پایان پلن مشتری «%s» باقی مانده است.", c.Name), 6*time.Hour)
			} else if left > 24*time.Hour && left <= 72*time.Hour && !c.Reminder3d {
				c.Reminder3d = true
				changed = true
				appendCustomerHistory(&c, "reminder", "کمتر از ۳ روز تا پایان پلن")
				s.notifyEvent("cust:"+c.ID+":r3d", fmt.Sprintf("کمتر از ۳ روز تا پایان پلن مشتری «%s» باقی مانده است.", c.Name), 6*time.Hour)
			}
		}
		if changed {
			_ = s.store.UpsertCustomer(c)
		}
	}
	for _, c := range s.store.Customers() {
		if ctx.Err() != nil {
			return
		}
		s.reconcileCustomer(ctx, c.ID, "system")
	}
}

func fmtBytesIEC(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	v := float64(n)
	i := -1
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

// ---------- customer handlers ----------

func (s *Server) handleCustomersList(w http.ResponseWriter, r *http.Request) {
	customers := s.store.Customers()
	plans := s.store.Plans()
	tunnels := s.store.Tunnels()
	now := time.Now().UTC()
	out := make([]customerView, 0, len(customers))
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	for i := len(customers) - 1; i >= 0; i-- {
		c := customers[i]
		if q != "" && !strings.Contains(strings.ToLower(c.Name), q) && !strings.Contains(strings.ToLower(c.Contact), q) {
			continue
		}
		out = append(out, s.viewCustomer(c, plans, tunnels, now))
	}
	writeOK(w, map[string]any{"customers": out})
}

func (s *Server) handleCustomerGet(w http.ResponseWriter, r *http.Request) {
	v, ok := s.customerViewByID(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "مشتری پیدا نشد")
		return
	}
	writeOK(w, map[string]any{"customer": v})
}

// applyCustomerInput validates and merges input into c. creating controls
// defaults (plan templates fill days/traffic, expiry starts now).
func (s *Server) applyCustomerInput(c model.Customer, in customerInput, creating bool) (model.Customer, error) {
	out := c
	if in.Name != nil {
		out.Name = strings.TrimSpace(*in.Name)
	}
	if in.Contact != nil {
		out.Contact = strings.TrimSpace(*in.Contact)
	}
	if in.Notes != nil {
		out.Notes = strings.TrimSpace(*in.Notes)
	}
	if out.Name == "" || len([]rune(out.Name)) > 80 || !validShortText(out.Name, 240) {
		return out, errors.New("نام مشتری الزامی است (حداکثر ۸۰ کاراکتر)")
	}
	if len([]rune(out.Contact)) > 120 || !validShortText(out.Contact, 400) {
		return out, errors.New("اطلاعات تماس حداکثر ۱۲۰ کاراکتر است")
	}
	if len([]rune(out.Notes)) > 500 || !validShortText(out.Notes, 2000) {
		return out, errors.New("یادداشت حداکثر ۵۰۰ کاراکتر است")
	}

	planChanged := false
	if in.PlanID != nil {
		pid := strings.TrimSpace(*in.PlanID)
		if pid != out.PlanID {
			planChanged = true
		}
		out.PlanID = pid
	}
	var plan model.Plan
	hasPlan := false
	if out.PlanID != "" {
		p, ok := s.store.Plan(out.PlanID)
		if !ok {
			return out, errors.New("پلن انتخاب‌شده پیدا نشد")
		}
		plan, hasPlan = p, true
	}

	if in.Days != nil {
		out.Days = *in.Days
	} else if creating && hasPlan && out.Days == 0 {
		out.Days = plan.Days
	}
	if creating && out.Days == 0 {
		out.Days = 30
	}
	if out.Days < 1 || out.Days > 3650 {
		return out, errors.New("مدت پلن باید بین ۱ تا ۳۶۵۰ روز باشد")
	}

	switch {
	case in.TrafficGB != nil:
		gb := *in.TrafficGB
		if gb < 0 || gb > 1000000 || math.IsNaN(gb) || math.IsInf(gb, 0) {
			return out, errors.New("حجم پلن باید عددی بین ۰ (نامحدود) تا ۱۰۰۰۰۰۰ گیگابایت باشد")
		}
		out.TrafficLimitBytes = gbToBytes(gb)
	case creating && hasPlan:
		out.TrafficLimitBytes = gbToBytes(plan.TrafficGB)
	}

	if in.ExpiresAt != nil {
		raw := strings.TrimSpace(*in.ExpiresAt)
		if raw == "" {
			return out, errors.New("تاریخ پایان پلن نامعتبر است")
		}
		t, err := parseCustomerExpiry(raw)
		if err != nil {
			return out, err
		}
		out.ExpiresAt = t
	} else if creating {
		out.ExpiresAt = time.Now().UTC().Add(time.Duration(out.Days) * 24 * time.Hour)
	}
	_ = planChanged
	return out, nil
}

func parseCustomerExpiry(raw string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.UTC(), nil
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		// Date-only values expire at the end of that day (UTC).
		return t.UTC().Add(24*time.Hour - time.Second), nil
	}
	return time.Time{}, errors.New("تاریخ پایان پلن باید به شکل YYYY-MM-DD یا RFC3339 باشد")
}

func (s *Server) handleCustomerCreate(w http.ResponseWriter, r *http.Request) {
	var in customerInput
	if err := decodeJSON(r, &in, 16<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	c, err := s.applyCustomerInput(model.Customer{ID: model.NewID("cus")}, in, true)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	appendCustomerHistory(&c, "created", fmt.Sprintf("مدت %d روز", c.Days))
	if err := s.store.UpsertCustomer(c); err != nil {
		writeErr(w, http.StatusInternalServerError, "ذخیره مشتری ناموفق بود")
		return
	}
	s.audit(r, sessionFrom(r).User, "customer.create", c.ID, c.Name)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	warnings := s.reconcileCustomer(ctx, c.ID, sessionFrom(r).User)
	cancel()
	v, _ := s.customerViewByID(c.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"customer": v, "warnings": warnings})
}

func (s *Server) handleCustomerUpdate(w http.ResponseWriter, r *http.Request) {
	cur, ok := s.store.Customer(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "مشتری پیدا نشد")
		return
	}
	var in customerInput
	if err := decodeJSON(r, &in, 16<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	next, err := s.applyCustomerInput(cur, in, false)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if next.PlanID != cur.PlanID || next.TrafficLimitBytes != cur.TrafficLimitBytes ||
		!next.ExpiresAt.Equal(cur.ExpiresAt) || next.Days != cur.Days {
		appendCustomerHistory(&next, "updated", "تغییر پلن/مدت/حجم/تاریخ پایان")
	}
	if err := s.store.UpsertCustomer(next); err != nil {
		writeErr(w, http.StatusInternalServerError, "ذخیره مشتری ناموفق بود")
		return
	}
	s.audit(r, sessionFrom(r).User, "customer.update", next.ID, next.Name)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	warnings := s.reconcileCustomer(ctx, next.ID, sessionFrom(r).User)
	cancel()
	v, _ := s.customerViewByID(next.ID)
	writeOK(w, map[string]any{"customer": v, "warnings": warnings})
}

func (s *Server) handleCustomerDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	c, ok := s.store.Customer(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "مشتری پیدا نشد")
		return
	}
	// Unlink tunnels but leave them running: they stay operator tunnels.
	for _, t := range s.store.Tunnels() {
		if t.CustomerID == id {
			_, _ = s.store.UpdateTunnel(t.ID, func(tt *model.Tunnel) { tt.CustomerID = "" })
		}
	}
	s.store.DeleteCustomer(id)
	s.audit(r, sessionFrom(r).User, "customer.delete", id, c.Name)
	writeOK(w, map[string]any{"ok": true})
}

func (s *Server) handleCustomerRenew(w http.ResponseWriter, r *http.Request) {
	cur, ok := s.store.Customer(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "مشتری پیدا نشد")
		return
	}
	var in struct {
		Days          int     `json:"days"`
		ExtraTrafficG float64 `json:"extra_traffic_gb"`
		PlanID        *string `json:"plan_id"`
	}
	if err := decodeJSON(r, &in, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.Days == 0 {
		in.Days = cur.Days
		if in.Days == 0 {
			if p, ok := s.store.Plan(cur.PlanID); ok {
				in.Days = p.Days
			}
		}
	}
	if in.Days < 1 || in.Days > 3650 {
		writeErr(w, http.StatusBadRequest, "مدت تمدید باید بین ۱ تا ۳۶۵۰ روز باشد")
		return
	}
	if in.ExtraTrafficG < 0 || in.ExtraTrafficG > 1000000 || math.IsNaN(in.ExtraTrafficG) || math.IsInf(in.ExtraTrafficG, 0) {
		writeErr(w, http.StatusBadRequest, "حجم اضافه نامعتبر است")
		return
	}
	next := cur
	now := time.Now().UTC()
	base := next.ExpiresAt
	if base.Before(now) {
		base = now
	}
	next.ExpiresAt = base.Add(time.Duration(in.Days) * 24 * time.Hour)
	next.Days = in.Days
	next.Reminder3d = false
	next.Reminder1d = false
	if in.ExtraTrafficG > 0 {
		next.TrafficLimitBytes += gbToBytes(in.ExtraTrafficG)
		next.Reminder90 = false
	}
	if in.PlanID != nil {
		pid := strings.TrimSpace(*in.PlanID)
		if pid != "" {
			if _, ok := s.store.Plan(pid); !ok {
				writeErr(w, http.StatusBadRequest, "پلن انتخاب‌شده پیدا نشد")
				return
			}
		}
		next.PlanID = pid
	}
	detail := fmt.Sprintf("تمدید %d روز", in.Days)
	if in.ExtraTrafficG > 0 {
		detail += fmt.Sprintf(" + %.2f گیگابایت", in.ExtraTrafficG)
	}
	appendCustomerHistory(&next, "renewed", detail)
	if err := s.store.UpsertCustomer(next); err != nil {
		writeErr(w, http.StatusInternalServerError, "ذخیره مشتری ناموفق بود")
		return
	}
	s.audit(r, sessionFrom(r).User, "customer.renew", next.ID, next.Name+" - "+detail)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	warnings := s.reconcileCustomer(ctx, next.ID, sessionFrom(r).User)
	cancel()
	v, _ := s.customerViewByID(next.ID)
	writeOK(w, map[string]any{"customer": v, "warnings": warnings})
}

func (s *Server) setCustomerBlocked(w http.ResponseWriter, r *http.Request, blocked bool) {
	id := r.PathValue("id")
	cur, ok := s.store.Customer(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "مشتری پیدا نشد")
		return
	}
	if cur.Blocked != blocked {
		cur.Blocked = blocked
		if blocked {
			appendCustomerHistory(&cur, "blocked", "مسدود شد توسط مدیر")
		} else {
			appendCustomerHistory(&cur, "unblocked", "رفع مسدودی شد")
		}
		if err := s.store.UpsertCustomer(cur); err != nil {
			writeErr(w, http.StatusInternalServerError, "ذخیره مشتری ناموفق بود")
			return
		}
		action := "customer.block"
		if !blocked {
			action = "customer.unblock"
		}
		s.audit(r, sessionFrom(r).User, action, cur.ID, cur.Name)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	warnings := s.reconcileCustomer(ctx, id, sessionFrom(r).User)
	cancel()
	v, _ := s.customerViewByID(id)
	writeOK(w, map[string]any{"customer": v, "warnings": warnings})
}

func (s *Server) handleCustomerBlock(w http.ResponseWriter, r *http.Request) {
	s.setCustomerBlocked(w, r, true)
}

func (s *Server) handleCustomerUnblock(w http.ResponseWriter, r *http.Request) {
	s.setCustomerBlocked(w, r, false)
}

func (s *Server) handleCustomerResetUsage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cur, ok := s.store.Customer(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "مشتری پیدا نشد")
		return
	}
	cur.TrafficUsedBytes = 0
	cur.Reminder90 = false
	appendCustomerHistory(&cur, "usage_reset", "مصرف حجم صفر شد")
	if err := s.store.UpsertCustomer(cur); err != nil {
		writeErr(w, http.StatusInternalServerError, "ذخیره مشتری ناموفق بود")
		return
	}
	s.audit(r, sessionFrom(r).User, "customer.usage.reset", cur.ID, cur.Name)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	warnings := s.reconcileCustomer(ctx, id, sessionFrom(r).User)
	cancel()
	v, _ := s.customerViewByID(id)
	writeOK(w, map[string]any{"customer": v, "warnings": warnings})
}

func (s *Server) handleCustomerLinkTunnel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cur, ok := s.store.Customer(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "مشتری پیدا نشد")
		return
	}
	var in struct {
		TunnelID string `json:"tunnel_id"`
	}
	if err := decodeJSON(r, &in, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	t, ok := s.store.Tunnel(strings.TrimSpace(in.TunnelID))
	if !ok {
		writeErr(w, http.StatusNotFound, "تونل پیدا نشد")
		return
	}
	if t.CustomerID != "" && t.CustomerID != id {
		writeErr(w, http.StatusConflict, "این تونل در حال حاضر به مشتری دیگری اختصاص دارد")
		return
	}
	if t.CustomerID != id {
		if _, ok := s.store.UpdateTunnel(t.ID, func(tt *model.Tunnel) { tt.CustomerID = id }); !ok {
			writeErr(w, http.StatusInternalServerError, "ذخیره تونل ناموفق بود")
			return
		}
		cur.History = append(cur.History, model.CustomerEvent{Time: time.Now().UTC(), Kind: "tunnel_added", Detail: t.Name})
		if len(cur.History) > customerHistoryLimit {
			cur.History = append([]model.CustomerEvent(nil), cur.History[len(cur.History)-customerHistoryLimit:]...)
		}
		_ = s.store.UpsertCustomer(cur)
		s.audit(r, sessionFrom(r).User, "customer.tunnel.link", cur.ID, cur.Name+" ← "+t.Name)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	warnings := s.reconcileCustomer(ctx, id, sessionFrom(r).User)
	cancel()
	v, _ := s.customerViewByID(id)
	writeOK(w, map[string]any{"customer": v, "warnings": warnings})
}

func (s *Server) handleCustomerUnlinkTunnel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	cur, ok := s.store.Customer(id)
	if !ok {
		writeErr(w, http.StatusNotFound, "مشتری پیدا نشد")
		return
	}
	t, ok := s.store.Tunnel(r.PathValue("tunnelID"))
	if !ok || t.CustomerID != id {
		writeErr(w, http.StatusNotFound, "این تونل به این مشتری اختصاص ندارد")
		return
	}
	if _, ok := s.store.UpdateTunnel(t.ID, func(tt *model.Tunnel) { tt.CustomerID = "" }); !ok {
		writeErr(w, http.StatusInternalServerError, "ذخیره تونل ناموفق بود")
		return
	}
	appendCustomerHistory(&cur, "tunnel_removed", t.Name)
	_ = s.store.UpsertCustomer(cur)
	s.audit(r, sessionFrom(r).User, "customer.tunnel.unlink", cur.ID, cur.Name+" ✕ "+t.Name)
	v, _ := s.customerViewByID(id)
	writeOK(w, map[string]any{"customer": v})
}
