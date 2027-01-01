package panel

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/tunnel"
)

// repairIssue is one problem found by the one-click tunnel auto-repair. Fixed
// issues were changed automatically; remaining issues need operator action
// (for example a service that is not running on the foreign server).
type repairIssue struct {
	TunnelID   string `json:"tunnel_id,omitempty"`
	TunnelName string `json:"tunnel_name,omitempty"`
	Message    string `json:"message"`
	Action     string `json:"action,omitempty"`
	Fixed      bool   `json:"fixed"`
}

// repairOutcome is the result of re-applying one enabled tunnel.
type repairOutcome struct {
	TunnelID   string   `json:"tunnel_id,omitempty"`
	TunnelName string   `json:"tunnel_name,omitempty"`
	OK         bool     `json:"ok"`
	Message    string   `json:"message,omitempty"`
	Warnings   []string `json:"warnings,omitempty"`
}

type repairJob struct {
	ID             string          `json:"id"`
	Running        bool            `json:"running"`
	Step           string          `json:"step,omitempty"`
	StartedAt      time.Time       `json:"started_at"`
	FinishedAt     *time.Time      `json:"finished_at,omitempty"`
	Issues         []repairIssue   `json:"issues"`
	Outcomes       []repairOutcome `json:"outcomes"`
	FixedCount     int             `json:"fixed_count"`
	RemainingCount int             `json:"remaining_count"`
	Message        string          `json:"message,omitempty"`
}

func (j repairJob) clone() repairJob {
	cp := j
	if j.FinishedAt != nil {
		t := *j.FinishedAt
		cp.FinishedAt = &t
	}
	cp.Issues = append([]repairIssue(nil), j.Issues...)
	cp.Outcomes = make([]repairOutcome, len(j.Outcomes))
	for i, o := range j.Outcomes {
		cp.Outcomes[i] = o
		cp.Outcomes[i].Warnings = append([]string(nil), o.Warnings...)
	}
	return cp
}

func recountRepair(j *repairJob) {
	j.FixedCount, j.RemainingCount = 0, 0
	for _, is := range j.Issues {
		if is.Fixed {
			j.FixedCount++
		} else {
			j.RemainingCount++
		}
	}
}

func (s *Server) publishRepair(job *repairJob) {
	recountRepair(job)
	cp := job.clone()
	s.repairMu.Lock()
	if s.repairJob != nil && s.repairJob.ID == job.ID {
		s.repairJob = &cp
	}
	s.repairMu.Unlock()
}

func (s *Server) repairSnapshot() *repairJob {
	s.repairMu.Lock()
	defer s.repairMu.Unlock()
	if s.repairJob == nil {
		return nil
	}
	cp := s.repairJob.clone()
	return &cp
}

// handleTunnelRepairStart starts the one-click repair job (or returns the
// already-running job so repeated clicks never start two repairs at once).
func (s *Server) handleTunnelRepairStart(w http.ResponseWriter, r *http.Request) {
	s.repairMu.Lock()
	if s.repairJob != nil && s.repairJob.Running {
		cp := s.repairJob.clone()
		s.repairMu.Unlock()
		writeOK(w, map[string]any{"repair": cp, "started": false})
		return
	}
	job := repairJob{
		ID:        model.NewID("rep"),
		Running:   true,
		Step:      "در حال شروع بررسی…",
		StartedAt: time.Now().UTC(),
		Issues:    []repairIssue{},
		Outcomes:  []repairOutcome{},
	}
	cp := job.clone()
	s.repairJob = &cp
	s.repairMu.Unlock()

	user := sessionFrom(r).User
	s.audit(r, user, "tunnels.repair", "", "auto repair started")
	go s.executeRepairJob(job, user)
	writeOK(w, map[string]any{"repair": cp, "started": true})
}

// handleTunnelRepairStatus returns the current/last repair job so the UI can
// poll progress and show the final report.
func (s *Server) handleTunnelRepairStatus(w http.ResponseWriter, r *http.Request) {
	writeOK(w, map[string]any{"repair": s.repairSnapshot()})
}

func (s *Server) executeRepairJob(job repairJob, user string) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()

	s.opMu.Lock()
	defer s.opMu.Unlock()
	defer func() {
		now := time.Now().UTC()
		job.Running = false
		job.FinishedAt = &now
		job.Step = ""
		recountRepair(&job)
		switch {
		case job.RemainingCount > 0 && job.FixedCount > 0:
			job.Message = fmt.Sprintf("%d مشکل به‌صورت خودکار برطرف شد و %d مورد نیاز به اقدام دستی دارد.", job.FixedCount, job.RemainingCount)
		case job.RemainingCount > 0:
			job.Message = fmt.Sprintf("%d مشکل پیدا شد که نیاز به اقدام دستی دارد.", job.RemainingCount)
		case job.FixedCount > 0:
			job.Message = fmt.Sprintf("%d مشکل به‌صورت خودکار برطرف شد و همهٔ تونل‌های فعال سالم هستند.", job.FixedCount)
		default:
			job.Message = "مشکلی پیدا نشد؛ وضعیت تونل‌ها بررسی و اعمال شد."
		}
		s.publishRepair(&job)
		s.audit(nil, user, "tunnels.repair", "", job.Message)
	}()

	s.repairTunnelsLocked(ctx, &job)
}

func (s *Server) repairTunnelsLocked(ctx context.Context, job *repairJob) {
	settings := s.store.Settings()
	s.mgr.SetSettings(settings)

	addFixed := func(t model.Tunnel, message, action string) {
		job.Issues = append(job.Issues, repairIssue{
			TunnelID: t.ID, TunnelName: t.Name, Message: message, Action: action, Fixed: true,
		})
		s.publishRepair(job)
	}
	addRemaining := func(t model.Tunnel, message, action string) {
		job.Issues = append(job.Issues, repairIssue{
			TunnelID: t.ID, TunnelName: t.Name, Message: message, Action: action, Fixed: false,
		})
		s.publishRepair(job)
	}

	tunnels := s.store.Tunnels()
	changed := map[string]bool{}

	// ---- 1. Structural repairs (persisted before re-applying) ----

	// 1a. GRE keys: migrate legacy key 0 / duplicate keys to unique positive
	// keys per foreign server. This is the fix for
	// `add tunnel ... File exists` when two tunnels share the same endpoints.
	job.Step = "بررسی تداخل کلید GRE و آدرس‌های GRE…"
	s.publishRepair(job)
	greTunnels := make([]model.Tunnel, 0, len(tunnels))
	for _, t := range tunnels {
		if tunnelRequiresGRE(t) {
			greTunnels = append(greTunnels, t)
		}
	}
	keyFixes := planGREKeyFixes(greTunnels, s.sameGREEndpoints)
	for i := range tunnels {
		t := tunnels[i]
		newKey, ok := keyFixes[t.ID]
		if !ok {
			continue
		}
		oldKey := t.GreKey
		updated, ok := s.store.UpdateTunnel(t.ID, func(tt *model.Tunnel) { tt.GreKey = newKey })
		if !ok {
			addRemaining(t, fmt.Sprintf("اصلاح کلید GRE از %d به %d ناموفق بود؛ تونل دیگر پیدا نشد.", oldKey, newKey), "صفحه را رفرش کنید و دوباره تلاش کنید.")
			continue
		}
		tunnels[i] = updated
		changed[updated.ID] = true
		addFixed(updated,
			fmt.Sprintf("کلید GRE تونل «%s» (%d) با تونل دیگری روی همان سرور خارج تداخل داشت یا صفر بود.", updated.Name, oldKey),
			fmt.Sprintf("کلید GRE به %d تغییر کرد و تونل از نو اعمال می‌شود.", newKey))
	}

	// 1b. GRE /30 addressing: repair missing, invalid or duplicate subnets.
	ipFixes := planGREIPFixes(tunnels, tunnelRequiresGRE)
	for i := range tunnels {
		t := tunnels[i]
		pair, ok := ipFixes[t.ID]
		if !ok {
			continue
		}
		oldLocal, oldRemote := t.GreLocalIP, t.GreRemoteIP
		updated, ok := s.store.UpdateTunnel(t.ID, func(tt *model.Tunnel) {
			tt.GreLocalIP = pair[0]
			tt.GreRemoteIP = pair[1]
		})
		if !ok {
			addRemaining(t, "اصلاح آدرس GRE ناموفق بود؛ تونل پیدا نشد.", "صفحه را رفرش کنید و دوباره تلاش کنید.")
			continue
		}
		tunnels[i] = updated
		changed[updated.ID] = true
		addFixed(updated,
			fmt.Sprintf("آدرس GRE تونل «%s» (%s ⇄ %s) نامعتبر یا تکراری بود.", updated.Name, oldLocal, oldRemote),
			fmt.Sprintf("آدرس GRE به %s ⇄ %s تغییر کرد.", pair[0], pair[1]))
	}

	// 1c. A tunnel explicitly bound to an existing x-ui / 3x-ui inbound must
	// recover if that inbound was deleted in the panel (for example the
	// operator cleaned up all old inbounds). Convert it back to automatic mode
	// so the apply step creates a fresh dedicated inbound instead of failing
	// forever with "inbound not found".
	xst := settings.XUI
	if xst.Enabled && strings.TrimSpace(xst.URL) != "" && strings.TrimSpace(xst.Username) != "" && xst.Password != "" {
		hasBound := false
		for _, t := range tunnels {
			if t.Engine == model.EngineXray && tunnel.XUIInboundSelected(t) {
				hasBound = true
				break
			}
		}
		if hasBound {
			if client, cerr := xuiClientFor(xst); cerr == nil {
				lctx, lcancel := context.WithTimeout(ctx, 15*time.Second)
				inbounds, lerr := client.ListInbounds(lctx)
				lcancel()
				if lerr == nil {
					present := make(map[int64]bool, len(inbounds))
					for _, inb := range inbounds {
						present[inb.ID] = true
					}
					for i := range tunnels {
						t := tunnels[i]
						if t.Engine != model.EngineXray || !tunnel.XUIInboundSelected(t) {
							continue
						}
						oldID, _ := cfgInt64(t.EngineConfig["xui_inbound_id"])
						if oldID > 0 && present[oldID] {
							continue
						}
						updated, ok := s.store.UpdateTunnel(t.ID, func(tt *model.Tunnel) {
							if tt.EngineConfig == nil {
								tt.EngineConfig = map[string]any{}
							}
							prevIDs := cfgInt64Slice(tt.EngineConfig["xui_prev_selected_ids"])
							if oldID > 0 {
								prevIDs = append(prevIDs, oldID)
							}
							if len(prevIDs) > 0 {
								tt.EngineConfig["xui_prev_selected_ids"] = prevIDs
							}
							for _, k := range []string{
								"xui_inbound_selected", "xui_inbound_id", "xui_managed",
								"xui_inbound_adopted", "xui_inbound_remark", "xui_tag", "xui_client_email",
								"xui_domain", "xui_last_error", "create_new_inbound",
							} {
								delete(tt.EngineConfig, k)
							}
						})
						if !ok {
							addRemaining(t, fmt.Sprintf("اینباند انتخاب‌شده #%d حذف شده و به‌روزرسانی تونل ناموفق بود.", oldID), "صفحه را رفرش کنید و دوباره تلاش کنید.")
							continue
						}
						tunnels[i] = updated
						changed[updated.ID] = true
						addFixed(updated,
							fmt.Sprintf("اینباند انتخاب‌شده #%d تونل «%s» در پنل x-ui / 3x-ui وجود ندارد (حذف شده است).", oldID, updated.Name),
							"تونل به حالت خودکار منتقل شد و در ادامه یک اینباند جدید اختصاصی برای آن ساخته می‌شود.")
					}
				}
			}
		}
	}

	// ---- 2. Diagnose, stop only broken/changed tunnels, check ports, re-apply ----

	enabledTotal := 0
	for _, t := range tunnels {
		if t.Enabled {
			enabledTotal++
		}
	}
	stepNo := 0
	for i := range tunnels {
		t := tunnels[i]
		if !t.Enabled {
			continue
		}
		stepNo++
		if ctx.Err() != nil {
			addRemaining(t, "زمان رفع خودکار به پایان رسید و این تونل بررسی نشد.", "دوباره دکمهٔ «رفع خودکار مشکلات» را بزنید.")
			continue
		}
		node, ok := s.store.Node(t.NodeID)
		if !ok {
			addRemaining(t, "سرور خارجی این تونل پیدا نشد.", "تونل را ویرایش کنید و یک سرور خارجی معتبر انتخاب کنید.")
			job.Outcomes = append(job.Outcomes, repairOutcome{TunnelID: t.ID, TunnelName: t.Name, OK: false, Message: "سرور خارجی پیدا نشد"})
			s.publishRepair(job)
			continue
		}
		if !node.Enabled {
			addRemaining(t, "سرور خارجی «"+node.Name+"» غیرفعال است.", "در صفحهٔ «سرورهای خارجی» آن را فعال کنید.")
			job.Outcomes = append(job.Outcomes, repairOutcome{TunnelID: t.ID, TunnelName: t.Name, OK: false, Message: "سرور خارجی غیرفعال است"})
			s.publishRepair(job)
			continue
		}

		job.Step = fmt.Sprintf("بررسی و اعمال تونل «%s» (%d از %d)…", t.Name, stepNo, enabledTotal)
		s.publishRepair(job)

		// Diagnose first and leave healthy tunnels untouched. Re-applying a
		// working tunnel (especially Direct Download behind x-ui) can rewrite
		// its inbound/ports and break it, so only structurally changed
		// tunnels or tunnels that are not healthy are stopped and re-applied.
		ectx, ecancel := context.WithTimeout(ctx, 20*time.Second)
		ev := s.evaluateTunnelLocked(ectx, t, node, nil, "")
		ecancel()
		if fresh, ok := s.store.Tunnel(t.ID); ok {
			t = fresh
			tunnels[i] = fresh
		}
		if ev.NodeError != "" {
			msg := "ارتباط با عامل سرور خارج برقرار نشد: " + ev.NodeError
			job.Outcomes = append(job.Outcomes, repairOutcome{
				TunnelID: t.ID, TunnelName: t.Name, OK: false, Message: msg,
			})
			addRemaining(t, msg, repairHint(msg))
			continue
		}
		if !changed[t.ID] && ev.state == model.StatusRunning {
			job.Outcomes = append(job.Outcomes, repairOutcome{
				TunnelID: t.ID, TunnelName: t.Name, OK: true,
				Message: "بررسی شد؛ تونل سالم است و نیازی به تغییر نداشت.",
			})
			s.publishRepair(job)
			continue
		}

		// Stop the tunnel first so a stale relay/process/GRE interface of
		// this tunnel itself cannot look like an occupied port, and so both
		// servers start from a clean state.
		sctx, scancel := context.WithTimeout(ctx, 18*time.Second)
		_ = s.stopTunnelLocked(sctx, t, node)
		scancel()
		if fresh, ok := s.store.Tunnel(t.ID); ok {
			t = fresh
		}

		// 2a. Public port pre-flight: after stopping this tunnel, the port
		// must be free and must not collide with panel/agent ports. If an
		// external service (for example an old Xray/x-ui listener) holds it,
		// move this tunnel to a free public port instead of failing forever.
		publicOK := t.PublicPort >= 1 && t.PublicPort <= 65535 &&
			t.PublicPort != settings.PanelPort && t.PublicPort != settings.AgentPort &&
			tunnel.PortIsFree(t.PublicPort)
		if !publicOK {
			oldPort := t.PublicPort
			newPort := allocatePublicPort(s.repairSiblings(t.ID), settings)
			if newPort > 0 && newPort != oldPort {
				if updated, ok := s.store.UpdateTunnel(t.ID, func(tt *model.Tunnel) { tt.PublicPort = newPort }); ok {
					t = updated
					tunnels[i] = updated
					addFixed(t,
						fmt.Sprintf("پورت عمومی %d روی سرور ایران آزاد نبود یا توسط سرویس دیگری اشغال شده بود.", oldPort),
						fmt.Sprintf("پورت عمومی به %d تغییر کرد؛ لینک اتصال جدید را از همین صفحه کپی کنید.", newPort))
				}
			}
		}

		// 2b. Control port pre-flight for engines that listen on a control port.
		needControl := t.Engine == model.EngineGREFRP || t.Engine == model.EngineBackhaul
		if needControl {
			controlOK := t.ControlPort >= 1 && t.ControlPort <= 65535 &&
				t.ControlPort != settings.PanelPort && t.ControlPort != settings.AgentPort &&
				t.ControlPort != t.PublicPort && tunnel.PortIsFree(t.ControlPort)
			if !controlOK {
				oldCP := t.ControlPort
				newCP := allocateFreeControlPort(s.repairSiblings(t.ID), settings, t.PublicPort)
				if newCP > 0 && newCP != oldCP {
					if updated, ok := s.store.UpdateTunnel(t.ID, func(tt *model.Tunnel) { tt.ControlPort = newCP }); ok {
						t = updated
						tunnels[i] = updated
						addFixed(t,
							fmt.Sprintf("پورت کنترل %d روی سرور ایران آزاد نبود یا اشغال شده بود.", oldCP),
							fmt.Sprintf("پورت کنترل به %d تغییر کرد.", newCP))
					}
				}
			}
		}

		// 2c. Apply on both servers, with automatic retry for race/leftover
		// port or GRE-key conflicts discovered during the actual apply.
		for attempt := 0; attempt < 3; attempt++ {
			if ctx.Err() != nil {
				job.Outcomes = append(job.Outcomes, repairOutcome{TunnelID: t.ID, TunnelName: t.Name, OK: false, Message: "زمان رفع خودکار تمام شد"})
				addRemaining(t, "زمان رفع خودکار به پایان رسید و اعمال این تونل کامل نشد.", "دوباره دکمهٔ «رفع خودکار مشکلات» را بزنید.")
				break
			}
			job.Step = fmt.Sprintf("اعمال تونل «%s» روی دو سرور (تلاش %d)…", t.Name, attempt+1)
			s.publishRepair(job)

			actx, acancel := context.WithTimeout(ctx, 35*time.Second)
			res := s.applyTunnelLocked(actx, t, node)
			acancel()

			if fresh, ok := s.store.Tunnel(t.ID); ok {
				t = fresh
				tunnels[i] = fresh
			}
			if res.OK {
				job.Outcomes = append(job.Outcomes, repairOutcome{
					TunnelID: t.ID, TunnelName: t.Name, OK: true,
					Message: firstNonEmptyStr(res.Message, "تونل فعال شد."), Warnings: res.Warnings,
				})
				s.publishRepair(job)
				break
			}

			errMsg := firstNonEmptyStr(res.Error, res.Message, "اعمال تونل ناموفق بود.")
			retried := false

			// Only hub-side ("سرور ایران") bind conflicts should move the
			// tunnel's hub ports; a foreign port/x-ui conflict must not change
			// the Iran public port.
			if attempt < 2 && strings.Contains(errMsg, "سرور ایران") && repairLooksLikePortConflict(errMsg) {
				lowErr := strings.ToLower(errMsg)
				controlConflict := needControl && (strings.Contains(errMsg, fmt.Sprintf(":%d", t.ControlPort)) ||
					strings.Contains(errMsg, "پورت کنترل") ||
					strings.Contains(lowErr, "control") || strings.Contains(lowErr, "frps did not listen"))
				if controlConflict {
					oldCP := t.ControlPort
					newCP := allocateFreeControlPort(s.repairSiblings(t.ID), settings, t.PublicPort)
					if newCP > 0 && newCP != oldCP {
						if updated, ok := s.store.UpdateTunnel(t.ID, func(tt *model.Tunnel) { tt.ControlPort = newCP }); ok {
							t = updated
							tunnels[i] = updated
							addFixed(t,
								fmt.Sprintf("پورت کنترل %d هنگام اعمال تونل اشغال بود.", oldCP),
								fmt.Sprintf("پورت کنترل به %d تغییر کرد.", newCP))
							retried = true
						}
					}
				} else {
					oldPort := t.PublicPort
					newPort := allocatePublicPort(s.repairSiblings(t.ID), settings)
					if newPort > 0 && newPort != oldPort {
						if updated, ok := s.store.UpdateTunnel(t.ID, func(tt *model.Tunnel) { tt.PublicPort = newPort }); ok {
							t = updated
							tunnels[i] = updated
							addFixed(t,
								fmt.Sprintf("پورت عمومی %d هنگام اعمال تونل اشغال بود.", oldPort),
								fmt.Sprintf("پورت عمومی به %d تغییر کرد؛ لینک اتصال جدید را از همین صفحه کپی کنید.", newPort))
							retried = true
						}
					}
				}
				if retried {
					rctx, rcancel := context.WithTimeout(ctx, 12*time.Second)
					_ = s.stopTunnelLocked(rctx, t, node)
					rcancel()
					continue
				}
			}

			if attempt < 2 && repairLooksLikeGREConflict(errMsg) {
				oldKey := t.GreKey
				newKey := nextGREKeyForTunnel(s, t)
				if newKey > 0 && newKey != oldKey {
					if updated, ok := s.store.UpdateTunnel(t.ID, func(tt *model.Tunnel) { tt.GreKey = newKey }); ok {
						t = updated
						tunnels[i] = updated
						addFixed(t,
							fmt.Sprintf("کلید GRE %d هنگام ساخت اینترفیس GRE روی سرور تداخل داشت.", oldKey),
							fmt.Sprintf("کلید GRE به %d تغییر کرد و تونل دوباره اعمال شد.", newKey))
						rctx, rcancel := context.WithTimeout(ctx, 12*time.Second)
						_ = s.stopTunnelLocked(rctx, t, node)
						rcancel()
						retried = true
						continue
					}
				}
			}

			if !retried {
				job.Outcomes = append(job.Outcomes, repairOutcome{
					TunnelID: t.ID, TunnelName: t.Name, OK: false,
					Message: errMsg, Warnings: res.Warnings,
				})
				addRemaining(t, errMsg, repairHint(errMsg))
				break
			}
		}
	}
}

// repairSiblings returns every tunnel except excludeID for port allocation.
func (s *Server) repairSiblings(excludeID string) []model.Tunnel {
	all := s.store.Tunnels()
	out := make([]model.Tunnel, 0, len(all))
	for _, t := range all {
		if t.ID != excludeID {
			out = append(out, t)
		}
	}
	return out
}

// planGREKeyFixes returns tunnel ID → new positive GRE key for every tunnel in
// a multi-tunnel endpoint group whose key is 0 or duplicates an earlier key.
// A single tunnel on its server cannot collide, so its legacy key 0 is left
// untouched to avoid a needless re-apply. Linux refuses to create an
// unkeyed/duplicate GRE interface sharing the same local/remote public IP
// tuple ("add tunnel ... File exists").
func planGREKeyFixes(tunnels []model.Tunnel, same func(a, b model.Tunnel) bool) map[string]int {
	fixes := map[string]int{}
	done := make([]bool, len(tunnels))
	for i := range tunnels {
		if done[i] {
			continue
		}
		group := []int{i}
		done[i] = true
		for j := i + 1; j < len(tunnels); j++ {
			if done[j] {
				continue
			}
			if same(tunnels[i], tunnels[j]) {
				group = append(group, j)
				done[j] = true
			}
		}
		if len(group) < 2 {
			// A single tunnel on its foreign server cannot have a GRE key
			// collision, so leave a healthy key-0 tunnel alone instead of
			// needlessly re-applying it. New tunnels still get positive keys.
			continue
		}
		used := map[int]bool{}
		keep := map[int]bool{}
		for _, idx := range group {
			k := tunnels[idx].GreKey
			if k > 0 && !used[k] {
				used[k] = true
				keep[idx] = true
			}
		}
		for _, idx := range group {
			if keep[idx] {
				continue
			}
			k := 1
			for used[k] {
				k++
			}
			used[k] = true
			fixes[tunnels[idx].ID] = k
		}
	}
	return fixes
}

// planGREIPFixes returns tunnel ID → new local/remote GRE /30 pair for GRE
// tunnels with missing, invalid or duplicate GRE subnets.
func planGREIPFixes(tunnels []model.Tunnel, requiresGRE func(model.Tunnel) bool) map[string][2]string {
	fixes := map[string][2]string{}
	used := map[string]bool{}
	// Reserve subnets referenced by non-GRE engines so the allocator never
	// picks a range that prepareTunnel would reject.
	for _, t := range tunnels {
		if requiresGRE(t) {
			continue
		}
		if local := strings.TrimSpace(t.GreLocalIP); local != "" {
			if key := greNetworkKey(local); key != "" {
				used[key] = true
			}
		}
	}
	for _, t := range tunnels {
		if !requiresGRE(t) {
			continue
		}
		local, remote := strings.TrimSpace(t.GreLocalIP), strings.TrimSpace(t.GreRemoteIP)
		if err := validateGrePair(local, remote); err == nil && !used[greNetworkKey(local)] {
			used[greNetworkKey(local)] = true
			continue
		}
		for n := 0; n < 2944; n++ {
			l, r := grePairFor(n)
			key := greNetworkKey(l)
			if used[key] {
				continue
			}
			used[key] = true
			fixes[t.ID] = [2]string{l, r}
			break
		}
	}
	return fixes
}

func tunnelRequiresGRE(t model.Tunnel) bool {
	switch t.Engine {
	case model.EngineXray, model.EngineGREFRP, model.EngineBackhaul, model.EngineGRELink:
		return true
	}
	return false
}

// allocateFreeControlPort picks a free control port avoiding all tunnel public
// and control ports and ports already bound on the host.
func allocateFreeControlPort(siblings []model.Tunnel, settings model.Settings, publicPort int) int {
	used := map[int]bool{
		settings.PanelPort: true,
		settings.AgentPort: true,
		publicPort:         true,
	}
	for _, o := range siblings {
		if o.PublicPort > 0 {
			used[o.PublicPort] = true
		}
		if o.ControlPort > 0 {
			used[o.ControlPort] = true
		}
	}
	for p := 7100; p <= 65000; p++ {
		if used[p] {
			continue
		}
		if tunnel.PortIsFree(p) {
			return p
		}
	}
	return 0
}

// nextGREKeyForTunnel returns a key greater than every key currently used by
// sibling tunnels on the same endpoints, so it also avoids an unknown stale
// key left on the host.
func nextGREKeyForTunnel(s *Server, t model.Tunnel) int {
	max := 0
	for _, o := range s.store.Tunnels() {
		if o.ID == t.ID || !s.sameGREEndpoints(o, t) {
			continue
		}
		if o.GreKey > max {
			max = o.GreKey
		}
	}
	if max < 0 || max >= maxAutoGreKey {
		return 1
	}
	return max + 1
}

func repairLooksLikePortConflict(msg string) bool {
	low := strings.ToLower(msg)
	for _, needle := range []string{
		"address already in use",
		"only one usage of each socket address",
		"اشغال",
		"bind:",
		"already bound",
	} {
		if strings.Contains(low, needle) {
			return true
		}
	}
	return false
}

func repairLooksLikeGREConflict(msg string) bool {
	low := strings.ToLower(msg)
	if strings.Contains(low, "create gre interface") || strings.Contains(low, "another gre tunnel") {
		return true
	}
	return strings.Contains(low, "gre") && (strings.Contains(low, "file exists") || strings.Contains(low, "already exists"))
}

func repairHint(msg string) string {
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(msg, "سرویس مقصد") || (strings.Contains(low, "target") && strings.Contains(msg, "در دسترس نیست")):
		return "سرویس مقصد باید روی سرور خارج دقیقاً روی همان target_host:target_port در حال گوش دادن باشد؛ آن سرویس را اجرا/ری‌استارت کنید یا پورت مقصد را در ویرایش تونل اصلاح کنید."
	case strings.Contains(low, "gre"):
		return "برقراری GRE ممکن است به دلیل بسته بودن پروتکل 47 یا آدرس/کلید GRE تکراری باشد؛ فایروال هر دو سرور را بررسی کنید."
	case strings.Contains(low, "frps") || strings.Contains(low, "frpc") || strings.Contains(low, "control port"):
		return "لاگ‌های frps/frpc را از بخش «گزارش‌ها» ببینید و نصب بودن frp و آزاد بودن پورت کنترل را بررسی کنید."
	case strings.Contains(low, "x-ui") || strings.Contains(low, "xui"):
		return "اتصال پنل x-ui / 3x-ui و اینباند انتخاب‌شده را در تنظیمات و صفحهٔ x-ui بررسی کنید."
	case strings.Contains(msg, "عامل") || strings.Contains(low, "agent") || strings.Contains(low, "connection refused") || strings.Contains(low, "timeout") || strings.Contains(low, "deadline"):
		return "دسترسی سرور ایران به عامل سرور خارج را بررسی کنید (اجرا بودن speedvpntunell-agent، پورت عامل، توکن و فایروال سرور خارج)."
	case strings.Contains(low, "firewall") || strings.Contains(msg, "فایروال"):
		return "پورت مربوطه را در فایروال محلی و ابری سرور مربوطه باز کنید."
	default:
		return "جزئیات خطا در پیام وضعیت تونل و بخش «گزارش‌ها» موجود است؛ پس از رفع علت، دوباره «رفع خودکار مشکلات» یا «اعمال مجدد» را بزنید."
	}
}
