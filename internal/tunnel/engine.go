package tunnel

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/system"
)

// Env is the execution environment shared by engines.
type Env struct {
	DataDir  string
	Role     string // model.RoleHub or model.RoleNode
	Settings model.Settings
	Runner   system.Runner
	Procs    *ProcessManager
	Relays   *RelayManager
	DryRun   bool
	Now      func() time.Time
}

func (e Env) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func (e Env) logPath(name string) string {
	return filepath.Join(e.DataDir, "logs", name)
}

// ApplyInput carries everything an engine needs on either side.
type ApplyInput struct {
	Tunnel       model.Tunnel
	HubPublicIP  string
	NodePublicIP string
	HubGreIP     string
	NodeGreIP    string
}

// Status describes the live state of one side of a tunnel.
type Status struct {
	Active    bool      `json:"active"`
	State     string    `json:"state"`
	Message   string    `json:"message,omitempty"`
	LatencyMS float64   `json:"latency_ms,omitempty"`
	RXBytes   uint64    `json:"rx_bytes,omitempty"`
	TXBytes   uint64    `json:"tx_bytes,omitempty"`
	CheckedAt time.Time `json:"checked_at"`
}

// EngineInfo describes an engine for the API/UI.
type EngineInfo struct {
	Name        string   `json:"name"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	RequiresGRE bool     `json:"requires_gre"`
	Binary      string   `json:"binary"`
	Protocols   []string `json:"protocols"`
	Ready       bool     `json:"ready"`
	ReadyNote   string   `json:"ready_note,omitempty"`
}

// Engine is implemented by every tunnel transport.
type Engine interface {
	Name() string
	Info(env Env) EngineInfo
	Validate(t model.Tunnel) error
	Apply(ctx context.Context, env Env, in ApplyInput) (string, error)
	Stop(ctx context.Context, env Env, in ApplyInput) error
	Status(ctx context.Context, env Env, in ApplyInput) (Status, error)
}

// Manager owns the local side of all tunnels and a set of engines.
type Manager struct {
	env     Env
	engines map[string]Engine
	mu      sync.RWMutex
	last    map[string]Status
}

func NewManager(env Env) *Manager {
	if env.Procs == nil {
		env.Procs = NewProcessManager(env.DryRun)
	}
	if env.Relays == nil {
		env.Relays = NewRelayManager(env.DryRun)
	}
	m := &Manager{env: env, engines: map[string]Engine{}, last: map[string]Status{}}
	m.Register(&GREFRPEngine{})
	m.Register(&BackhaulEngine{})
	m.Register(&XrayEngine{})
	m.Register(&GRELinkEngine{})
	m.Register(&SarabEngine{})
	return m
}

func (m *Manager) Register(e Engine) {
	m.engines[e.Name()] = e
}

func (m *Manager) Env() Env {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.env
}

// SetSettings swaps the runtime settings snapshot used by engines (binary
// paths etc.). It is safe to call concurrently with Apply/Stop/Status.
func (m *Manager) SetSettings(s model.Settings) {
	m.mu.Lock()
	m.env.Settings = s
	m.mu.Unlock()
}

func (m *Manager) Engine(name string) (Engine, bool) {
	e, ok := m.engines[name]
	return e, ok
}

func (m *Manager) EngineInfos() []EngineInfo {
	env := m.Env()
	order := []string{model.EngineGREFRP, model.EngineBackhaul, model.EngineXray, model.EngineGRELink, string(model.EngineSarab)}
	out := make([]EngineInfo, 0, len(order))
	for _, name := range order {
		if e, ok := m.engines[name]; ok {
			out = append(out, e.Info(env))
		}
	}
	return out
}

func (m *Manager) Apply(ctx context.Context, in ApplyInput) (Status, error) {
	e, ok := m.engines[in.Tunnel.Engine]
	if !ok {
		return Status{}, errf("unsupported engine %q", in.Tunnel.Engine)
	}
	env := m.Env()
	msg, err := e.Apply(ctx, env, in)
	st := Status{State: model.StatusStopped, Message: msg, CheckedAt: env.now().UTC()}
	if err != nil {
		st.State = model.StatusError
		st.Message = err.Error()
	} else {
		st.State = model.StatusRunning
		st.Active = true
	}
	m.mu.Lock()
	m.last[in.Tunnel.ID] = st
	m.mu.Unlock()
	return st, err
}

func (m *Manager) Stop(ctx context.Context, in ApplyInput) error {
	e, ok := m.engines[in.Tunnel.Engine]
	if !ok {
		return errf("unsupported engine %q", in.Tunnel.Engine)
	}
	env := m.Env()
	err := e.Stop(ctx, env, in)
	st := Status{State: model.StatusStopped, CheckedAt: env.now().UTC()}
	if err == nil {
		st.Message = "stopped"
	} else {
		st.State = model.StatusError
		st.Message = err.Error()
	}
	m.mu.Lock()
	m.last[in.Tunnel.ID] = st
	m.mu.Unlock()
	return err
}

func (m *Manager) Status(ctx context.Context, in ApplyInput) Status {
	e, ok := m.engines[in.Tunnel.Engine]
	if !ok {
		return Status{State: model.StatusError, Message: "unsupported engine", CheckedAt: m.Env().now().UTC()}
	}
	env := m.Env()
	st, err := e.Status(ctx, env, in)
	if err != nil {
		st.State = model.StatusDegraded
		if st.Message == "" {
			st.Message = err.Error()
		}
	}
	st.CheckedAt = env.now().UTC()
	m.mu.Lock()
	m.last[in.Tunnel.ID] = st
	m.mu.Unlock()
	return st
}

func (m *Manager) LastStatus(tunnelID string) (Status, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	st, ok := m.last[tunnelID]
	return st, ok
}

func (m *Manager) Shutdown() {
	env := m.Env()
	env.Procs.StopAll()
	env.Relays.StopAll()
}

func errf(format string, args ...any) error {
	return fmt.Errorf(format, args...)
}
