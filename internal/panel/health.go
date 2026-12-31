package panel

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/version"
)

const healthInterval = 20 * time.Second

// Health-loop tuning. These are variables so tests can shorten the timeouts.
// A node or tunnel must fail several consecutive checks before it is reported
// degraded/offline or restarted; a single slow probe over a high-latency link
// must never flap every tunnel or tear down working processes.
var (
	restartCooldown        = 2 * time.Minute
	nodePollTimeout        = 15 * time.Second
	tunnelRefreshTimeout   = 15 * time.Second
	autoRestartTimeout     = 30 * time.Second
	healthPassTimeout      = 3 * time.Minute
	nodeOfflineThreshold   = 2
	tunnelFailureThreshold = 2
)

// AutoStartEnabled brings up every enabled tunnel marked auto_start. It runs
// once when the panel starts.
func (s *Server) AutoStartEnabled(ctx context.Context) {
	now := time.Now().UTC()
	for _, t := range s.store.Tunnels() {
		if !t.Enabled || !t.AutoStart {
			continue
		}
		if !s.customerAllowsTunnel(t, now) {
			continue
		}
		node, ok := s.store.Node(t.NodeID)
		if !ok {
			continue
		}
		s.opMu.Lock()
		actx, cancel := context.WithTimeout(ctx, autoRestartTimeout)
		res := s.applyTunnelLocked(actx, t, node)
		cancel()
		s.opMu.Unlock()
		if res.OK {
			s.audit(nil, "system", "tunnel.autostart", t.ID, t.Name+" راه‌اندازی شد")
		} else {
			s.audit(nil, "system", "tunnel.autostart.failed", t.ID, t.Name+": "+res.Error)
		}
	}
}

// StartBackground launches the periodic health loop until ctx is cancelled.
func (s *Server) StartBackground(ctx context.Context) {
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
		s.healthPass(ctx)
		ticker := time.NewTicker(healthInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.healthPass(ctx)
			}
		}
	}()
}

type polledNode struct {
	status  model.AgentStatus
	ok      bool
	err     string
	offline bool
}

func (s *Server) noteNodeFailure(id string) int {
	s.healthMu.Lock()
	defer s.healthMu.Unlock()
	s.nodeFailures[id]++
	return s.nodeFailures[id]
}

func (s *Server) clearNodeFailure(id string) {
	s.healthMu.Lock()
	delete(s.nodeFailures, id)
	s.healthMu.Unlock()
}

func (s *Server) noteTunnelFailure(id string) int {
	s.healthMu.Lock()
	defer s.healthMu.Unlock()
	s.tunnelFailures[id]++
	return s.tunnelFailures[id]
}

func (s *Server) clearTunnelFailure(id string) {
	s.healthMu.Lock()
	delete(s.tunnelFailures, id)
	s.healthMu.Unlock()
}

func (s *Server) healthPass(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, healthPassTimeout)
	defer cancel()

	// ---- 1) Poll all enabled nodes once, in parallel ----
	nodes := s.store.Nodes()
	var mu sync.Mutex
	polled := map[string]polledNode{}
	var wg sync.WaitGroup
	for _, n := range nodes {
		n := n
		if !n.Enabled || n.AgentURL == "" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			cctx, ccancel := context.WithTimeout(ctx, nodePollTimeout)
			defer ccancel()
			st, latency, err := s.nc.Status(cctx, n)
			if err != nil {
				failures := s.noteNodeFailure(n.ID)
				entry := polledNode{err: err.Error()}
				if failures >= nodeOfflineThreshold {
					entry.offline = true
					_, _ = s.store.UpdateNode(n.ID, func(nn *model.Node) {
						nn.Online = false
						nn.LastError = err.Error()
					})
					if n.Online {
						s.onNodeOffline(n, err)
					}
				}
				mu.Lock()
				polled[n.ID] = entry
				mu.Unlock()
				return
			}
			s.clearNodeFailure(n.ID)
			lastSeen := st.Time
			if lastSeen.IsZero() {
				lastSeen = time.Now().UTC()
			}
			mu.Lock()
			polled[n.ID] = polledNode{status: st, ok: true}
			mu.Unlock()
			_, _ = s.store.UpdateNode(n.ID, func(nn *model.Node) {
				nn.Online = true
				nn.LastSeen = lastSeen
				nn.LatencyMS = roundTo1(latency)
				nn.Metrics = st.Metrics
				nn.LastError = ""
			})
			if !n.Online {
				s.onNodeOnline(n, st)
			}
		}()
	}
	wg.Wait()

	// ---- 1.5) Customer usage accounting, reminders and entitlement ----
	if ctx.Err() == nil {
		s.runCustomerChecks(ctx)
	}

	// ---- 2) Refresh tunnel states (reusing the polled node status) ----
	for _, t := range s.store.Tunnels() {
		if ctx.Err() != nil {
			return
		}
		if !t.Enabled {
			continue
		}
		if !s.customerAllowsTunnel(t, time.Now().UTC()) {
			continue
		}
		node, ok := s.store.Node(t.NodeID)
		if !ok || !node.Enabled {
			continue
		}
		pn, seen := polled[node.ID]
		if !seen {
			// The node was not polled (for example its agent URL is empty).
			pn = polledNode{err: "آدرس عامل نود تنظیم نشده است", offline: true}
		}
		if !pn.ok && !pn.offline {
			// Transient poll failure: keep the previous state until the node
			// crosses the offline threshold so a single slow call cannot flap
			// every tunnel attached to it.
			continue
		}
		if !pn.ok && pn.offline {
			res := applyResult{
				Error:   "سرور خارج در دسترس نیست: " + pn.err,
				Message: "ارتباط با عامل سرور خارج برقرار نشد: " + pn.err,
			}
			s.clearTunnelFailure(t.ID)
			if t.Status != model.StatusDegraded || t.StatusMessage != res.Message {
				s.saveTunnelStatus(t.ID, model.StatusDegraded, res.Message, t.LatencyMS, t.RXBytes, t.TXBytes)
				s.recordStatusChange(t, t.Status, res)
			}
			continue
		}

		s.opMu.Lock()
		rctx, rcancel := context.WithTimeout(ctx, tunnelRefreshTimeout)
		res := s.evaluateTunnelLocked(rctx, t, node, &pn.status, "")
		rcancel()
		s.opMu.Unlock()

		if res.OK {
			s.clearTunnelFailure(t.ID)
			s.saveTunnelStatus(t.ID, res.state, res.Message, res.latency, res.rxBytes, res.txBytes)
			s.recordStatusChange(t, t.Status, res)
			continue
		}

		if s.noteTunnelFailure(t.ID) < tunnelFailureThreshold {
			// First failed probe: keep the previous state and do not restart.
			continue
		}
		s.saveTunnelStatus(t.ID, res.state, res.Message, res.latency, res.rxBytes, res.txBytes)
		s.recordStatusChange(t, t.Status, res)

		if !t.AutoRestart {
			continue
		}
		freshNode, ok := s.store.Node(t.NodeID)
		if !ok || !freshNode.Online || !freshNode.Enabled {
			// Nothing the hub can fix while the foreign agent is unreachable.
			continue
		}
		if !s.allowRestart(t.ID) {
			continue
		}
		s.opMu.Lock()
		fresh, ok := s.store.Tunnel(t.ID)
		if !ok || !fresh.Enabled || !fresh.AutoRestart {
			s.opMu.Unlock()
			continue
		}
		actx, acancel := context.WithTimeout(ctx, autoRestartTimeout)
		ares := s.applyTunnelLocked(actx, fresh, freshNode)
		acancel()
		s.opMu.Unlock()
		if ares.OK {
			s.clearTunnelFailure(fresh.ID)
			detail := "تونل به‌صورت خودکار بازیابی شد"
			s.audit(nil, "system", "tunnel.autorestart", fresh.ID, fresh.Name+": "+detail)
			s.notifyEvent(fresh.ID+":auto", fmt.Sprintf("♻️ تونل «%s» به‌صورت خودکار بازیابی شد.", fresh.Name), 2*time.Minute)
		} else {
			detail := "راه‌اندازی خودکار: " + ares.Message
			s.audit(nil, "system", "tunnel.autorestart.failed", fresh.ID, fresh.Name+": "+strings.TrimSpace(detail+" — "+ares.Error))
		}
	}
}

func (s *Server) allowRestart(tunnelID string) bool {
	s.healthMu.Lock()
	defer s.healthMu.Unlock()
	if last, ok := s.restartAfter[tunnelID]; ok && time.Since(last) < restartCooldown {
		return false
	}
	s.restartAfter[tunnelID] = time.Now()
	return true
}

func (s *Server) recordStatusChange(t model.Tunnel, prevStatus string, res applyResult) {
	s.healthMu.Lock()
	s.statusSeen[t.ID] = resState(res)
	s.healthMu.Unlock()

	if prevStatus == resState(res) {
		return
	}
	detail := res.Message
	if detail == "" {
		detail = res.Error
	}
	s.store.Audit(model.AuditEntry{
		User: "system", Action: "tunnel.status", Target: t.ID,
		Detail: fmt.Sprintf("%s: %s → %s (%s)", t.Name, emptyDash(prevStatus), resState(res), detail),
	})
	if res.OK {
		s.notifyEvent(t.ID+":state", fmt.Sprintf("✅ تونل «%s» فعال شد.", t.Name), time.Minute)
	} else {
		s.notifyEvent(t.ID+":state", fmt.Sprintf("⚠️ تونل «%s» وضعیتش %s شد: %s", t.Name, statusLabel(resState(res)), detail), 4*time.Minute)
	}
}

func resState(res applyResult) string {
	if res.OK {
		return model.StatusRunning
	}
	// Derive the state from the hub status when available.
	if res.Hub != nil && res.Hub.State != "" && res.Hub.State != model.StatusRunning {
		if res.Hub.State == model.StatusError {
			return model.StatusError
		}
		if res.Hub.State == model.StatusStopped {
			return model.StatusStopped
		}
	}
	if res.Node != nil && !res.Node.Active && res.Node.Status == model.StatusError {
		return model.StatusError
	}
	return model.StatusDegraded
}

func emptyDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func statusLabel(st string) string {
	switch st {
	case model.StatusRunning:
		return "فعال"
	case model.StatusStopped:
		return "متوقف"
	case model.StatusDegraded:
		return "ناقص/هشدار"
	case model.StatusError:
		return "خطا"
	default:
		return st
	}
}

func (s *Server) onNodeOnline(n model.Node, st model.AgentStatus) {
	s.audit(nil, "system", "node.online", n.ID, n.Name+" آنلاین شد")
	s.notifyEvent("node:"+n.ID, fmt.Sprintf("🟢 سرور خارجی «%s» (%s) آنلاین شد.", n.Name, n.PublicIP), time.Minute)
}

func (s *Server) onNodeOffline(n model.Node, err error) {
	s.audit(nil, "system", "node.offline", n.ID, n.Name+": "+err.Error())
	s.notifyEvent("node:"+n.ID, fmt.Sprintf("🔴 سرور خارجی «%s» (%s) از دسترس خارج شد:\n%s", n.Name, n.PublicIP, err.Error()), 5*time.Minute)
}

// notifyEvent sends a throttled notification through configured channels.
func (s *Server) notifyEvent(key, text string, gap time.Duration) {
	settings := s.store.Settings()
	hasTG := strings.TrimSpace(settings.TelegramToken) != "" && strings.TrimSpace(settings.TelegramChat) != ""
	hasHook := strings.TrimSpace(settings.WebhookURL) != ""
	if !hasTG && !hasHook {
		return
	}
	s.healthMu.Lock()
	if last, ok := s.lastNotify[key]; ok && time.Since(last) < gap {
		s.healthMu.Unlock()
		return
	}
	s.lastNotify[key] = time.Now()
	s.healthMu.Unlock()

	msg := "[" + version.ProductName + "] " + text
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		_ = s.notifier.Send(ctx, settings.TelegramToken, settings.TelegramChat, settings.WebhookURL, msg)
	}()
}
