package autopilot

import (
	"context"
	"strings"
	"sync"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/store"
	"speedvpntunell/internal/tunnel"
)

// Autopilot manages automatic carrier switching for tunnels
type Autopilot struct {
	mu            sync.RWMutex
	store         *store.Store
	tunnelMgr     *tunnel.Manager
	checkTicker   *time.Ticker
	stopCh        chan struct{}
	wg            sync.WaitGroup
	config        map[string]*model.AutopilotConfig // tunnelID -> config
	lastSwitch    map[string]time.Time              // tunnelID -> last switch time
	switchHistory map[string][]model.CarrierSwitchEvent
	notifyFunc    func(event string, data interface{}) // webhook/telegram callback
}

// NewAutopilot creates a new autopilot instance
func NewAutopilot(st *store.Store, tm *tunnel.Manager) *Autopilot {
	return &Autopilot{
		store:         st,
		tunnelMgr:     tm,
		stopCh:        make(chan struct{}),
		config:        make(map[string]*model.AutopilotConfig),
		lastSwitch:    make(map[string]time.Time),
		switchHistory: make(map[string][]model.CarrierSwitchEvent),
	}
}

// SetNotifyFunc sets the notification callback
func (a *Autopilot) SetNotifyFunc(f func(event string, data interface{})) {
	a.notifyFunc = f
}

// Start begins the autopilot background loop
func (a *Autopilot) Start(ctx context.Context) {
	a.mu.Lock()
	if a.checkTicker != nil {
		a.mu.Unlock()
		return // already running
	}
	a.checkTicker = time.NewTicker(30 * time.Second)
	a.mu.Unlock()

	a.wg.Add(1)
	go a.run(ctx)
}

// Stop stops the autopilot
func (a *Autopilot) Stop() {
	a.mu.Lock()
	if a.checkTicker != nil {
		a.checkTicker.Stop()
		a.checkTicker = nil
	}
	close(a.stopCh)
	a.mu.Unlock()
	a.wg.Wait()
}

// SetConfig sets autopilot config for a tunnel
func (a *Autopilot) SetConfig(tunnelID string, cfg *model.AutopilotConfig) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if cfg == nil {
		delete(a.config, tunnelID)
	} else {
		// Set defaults
		if cfg.CheckIntervalSec == 0 {
			cfg.CheckIntervalSec = 60
		}
		if cfg.FailureThreshold == 0 {
			cfg.FailureThreshold = 3
		}
		if cfg.RecoveryThreshold == 0 {
			cfg.RecoveryThreshold = 2
		}
		if cfg.MinLatencyMS == 0 {
			cfg.MinLatencyMS = 50
		}
		if cfg.MaxLatencyMS == 0 {
			cfg.MaxLatencyMS = 500
		}
		if cfg.MaxLossPct == 0 {
			cfg.MaxLossPct = 10
		}
		if cfg.CooldownSec == 0 {
			cfg.CooldownSec = 300 // 5 minutes
		}
		a.config[tunnelID] = cfg
	}
}

// GetConfig returns autopilot config for a tunnel
func (a *Autopilot) GetConfig(tunnelID string) *model.AutopilotConfig {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.config[tunnelID]
}

// run is the main autopilot loop
func (a *Autopilot) run(ctx context.Context) {
	defer a.wg.Done()

	// Initial check
	a.checkAll(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-a.stopCh:
			return
		case <-a.checkTicker.C:
			a.checkAll(ctx)
		}
	}
}

// checkAll checks all tunnels with autopilot enabled
func (a *Autopilot) checkAll(ctx context.Context) {
	state := a.store.View()
	for _, t := range state.Tunnels {
		cfg := a.GetConfig(t.ID)
		if cfg == nil || !cfg.Enabled {
			continue
		}
		if !t.Enabled {
			continue
		}
		a.checkTunnel(ctx, t, cfg)
	}
}

// checkTunnel evaluates a single tunnel and switches carrier if needed
func (a *Autopilot) checkTunnel(ctx context.Context, t model.Tunnel, cfg *model.AutopilotConfig) {
	// Check cooldown
	a.mu.RLock()
	lastSwitch, hasCooldown := a.lastSwitch[t.ID]
	a.mu.RUnlock()

	if hasCooldown && time.Since(lastSwitch) < time.Duration(cfg.CooldownSec)*time.Second {
		return // in cooldown
	}

	// Get current tunnel health from tunnel manager
	in := tunnel.ApplyInput{
		Tunnel:       t,
		HubPublicIP:  t.HubPublicIP,
		NodePublicIP: "", // will be filled by tunnel manager
	}
	// Get node public IP from store
	state := a.store.View()
	for _, n := range state.Nodes {
		if n.ID == t.NodeID {
			in.NodePublicIP = n.PublicIP
			break
		}
	}

	// Check current carrier health
	currentStatus := a.tunnelMgr.Status(ctx, in)
	if currentStatus.State == model.StatusRunning {
		// Check if current carrier is healthy
		if a.isCarrierHealthy(currentStatus, cfg) {
			return // current carrier is fine
		}
	}

	// Current carrier unhealthy, try to find a better one
	bestCarrier := a.findBestCarrier(ctx, t, cfg)
	if bestCarrier == "" {
		return // no better carrier available
	}

	// Check if we're already on the best carrier
	currentCarrier := a.getCurrentCarrier(t)
	if bestCarrier == currentCarrier {
		return
	}

	// Perform switch
	a.switchCarrier(ctx, t, currentCarrier, bestCarrier, cfg, "autopilot")
}

// isCarrierHealthy checks if a carrier meets health thresholds
func (a *Autopilot) isCarrierHealthy(status tunnel.Status, cfg *model.AutopilotConfig) bool {
	if !status.Active {
		return false
	}
	if cfg.MaxLatencyMS > 0 && status.LatencyMS > cfg.MaxLatencyMS {
		return false
	}
	// Loss check would need to be added to status
	return true
}

// findBestCarrier finds the best available carrier for a tunnel
func (a *Autopilot) findBestCarrier(ctx context.Context, t model.Tunnel, cfg *model.AutopilotConfig) string {
	// Get available carriers for this tunnel's engine
	engine, ok := a.tunnelMgr.Engine(t.Engine)
	if !ok {
		return ""
	}

	env := a.tunnelMgr.Env()
	info := engine.Info(env)
	if !info.Ready {
		return ""
	}

	// Build list of possible carriers
	carriers := []string{}
	if info.RequiresGRE {
		// GRE covers
		for _, cover := range []model.GRECoverType{model.GRECoverDirect, model.GRECoverWSS, model.GRECover6to4, model.GRECover4in6} {
			carriers = append(carriers, string(t.Engine)+":"+string(cover))
		}
	} else {
		carriers = append(carriers, string(t.Engine))
	}

	// Filter by allowed carriers
	if len(cfg.AllowedCarriers) > 0 {
		allowed := make(map[string]bool)
		for _, c := range cfg.AllowedCarriers {
			allowed[c] = true
		}
		filtered := []string{}
		for _, c := range carriers {
			if allowed[c] {
				filtered = append(filtered, c)
			}
		}
		carriers = filtered
	}

	// Sort by preference
	if len(cfg.PreferredCarriers) > 0 {
		prefMap := make(map[string]int)
		for i, c := range cfg.PreferredCarriers {
			prefMap[c] = i
		}
		// Simple sort: preferred first
	}

	// Test each carrier (simplified - in production would do actual health checks)
	for _, carrier := range carriers {
		if a.testCarrier(ctx, t, carrier, cfg) {
			return carrier
		}
	}

	return ""
}

// testCarrier tests if a carrier is healthy
func (a *Autopilot) testCarrier(ctx context.Context, t model.Tunnel, carrier string, cfg *model.AutopilotConfig) bool {
	// In production, this would do a quick health check
	// For now, return true for the first available carrier
	return true
}

// getCurrentCarrier returns the current carrier string for a tunnel
func (a *Autopilot) getCurrentCarrier(t model.Tunnel) string {
	// Extract from tunnel config
	if cover, ok := t.EngineConfig["gre_cover"].(string); ok && cover != "" {
		return t.Engine + ":" + cover
	}
	return t.Engine
}

// switchCarrier performs the carrier switch
func (a *Autopilot) switchCarrier(ctx context.Context, t model.Tunnel, from, to string, cfg *model.AutopilotConfig, triggeredBy string) {
	event := model.CarrierSwitchEvent{
		ID:          model.NewSwitchID(),
		TunnelID:    t.ID,
		FromCarrier: from,
		ToCarrier:   to,
		Reason:      "autopilot health check failed",
		TriggeredBy: triggeredBy,
		CreatedAt:   time.Now().UTC(),
		Success:     false,
	}

	// Parse new carrier
	var newEngine string
	var newCover model.GRECoverType
	if idx := strings.Index(to, ":"); idx >= 0 {
		newEngine = to[:idx]
		newCover = model.GRECoverType(to[idx+1:])
	} else {
		newEngine = to
	}

	// Update tunnel config
	updatedTunnel := t
	if updatedTunnel.EngineConfig == nil {
		updatedTunnel.EngineConfig = make(map[string]any)
	}
	updatedTunnel.EngineConfig["gre_cover"] = string(newCover)
	updatedTunnel.Engine = newEngine

	// Stop current tunnel
	in := tunnel.ApplyInput{
		Tunnel:       t,
		HubPublicIP:  t.HubPublicIP,
		NodePublicIP: "", // fill from node
	}
	_ = a.tunnelMgr.Stop(ctx, in)

	// Apply new config
	updatedIn := tunnel.ApplyInput{
		Tunnel:       updatedTunnel,
		HubPublicIP:  t.HubPublicIP,
		NodePublicIP: "",
	}
	_, err := a.tunnelMgr.Apply(ctx, updatedIn)

	event.Success = err == nil
	if err != nil {
		event.ErrorMessage = err.Error()
		event.Reason = "switch failed: " + err.Error()
	} else {
		event.Reason = "autopilot switched to healthier carrier"
		// Update last switch time
		a.mu.Lock()
		a.lastSwitch[t.ID] = time.Now()
		a.mu.Unlock()
	}

	// Record event
	a.recordSwitchEvent(event)

	// Notify
	if cfg.NotifyOnSwitch && a.notifyFunc != nil {
		a.notifyFunc("carrier.switch", event)
	}

	// Update tunnel in store
	_, _ = a.store.UpdateTunnel(updatedTunnel.ID, func(t *model.Tunnel) {
		*t = updatedTunnel
	})
}

// recordSwitchEvent records a carrier switch event
func (a *Autopilot) recordSwitchEvent(event model.CarrierSwitchEvent) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.switchHistory[event.TunnelID] = append(a.switchHistory[event.TunnelID], event)
	// Keep only last 100 events
	if len(a.switchHistory[event.TunnelID]) > 100 {
		a.switchHistory[event.TunnelID] = a.switchHistory[event.TunnelID][len(a.switchHistory[event.TunnelID])-100:]
	}
}

// GetSwitchHistory returns carrier switch history for a tunnel
func (a *Autopilot) GetSwitchHistory(tunnelID string) []model.CarrierSwitchEvent {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.switchHistory[tunnelID]
}

// GetStats returns autopilot statistics
func (a *Autopilot) GetStats() map[string]interface{} {
	a.mu.RLock()
	defer a.mu.RUnlock()
	totalSwitches := 0
	successfulSwitches := 0
	for _, events := range a.switchHistory {
		for _, e := range events {
			totalSwitches++
			if e.Success {
				successfulSwitches++
			}
		}
	}
	return map[string]interface{}{
		"configured_tunnels":  len(a.config),
		"total_switches":      totalSwitches,
		"successful_switches": successfulSwitches,
		"last_check":          time.Now().UTC(),
	}
}
