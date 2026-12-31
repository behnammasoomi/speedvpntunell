package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"speedvpntunell/internal/model"
)

const stateFileName = "state.json"

// State is the complete persistent state of a panel or node agent.
type State struct {
	Version        int                `json:"version"`
	Settings       model.Settings     `json:"settings"`
	Nodes          []model.Node       `json:"nodes,omitempty"`
	Tunnels        []model.Tunnel     `json:"tunnels,omitempty"`
	Plans          []model.Plan       `json:"plans,omitempty"`
	Customers      []model.Customer   `json:"customers,omitempty"`
	Audit          []model.AuditEntry `json:"audit,omitempty"`
	AppliedTunnels []model.Tunnel     `json:"applied_tunnels,omitempty"`
}

// Store provides concurrency-safe JSON persistence with atomic writes.
type Store struct {
	mu    sync.RWMutex
	dir   string
	path  string
	state State
}

// Open loads the state file from dir, creating the directory when needed.
func Open(dir string) (*Store, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("empty data directory")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return nil, err
	}
	s := &Store{dir: abs, path: filepath.Join(abs, stateFileName)}
	raw, err := os.ReadFile(s.path)
	if err == nil {
		if err := json.Unmarshal(raw, &s.state); err != nil {
			return nil, errors.New("state.json is corrupted: " + err.Error())
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if s.state.Version == 0 {
		s.state.Version = model.StateVersion
	}
	return s, nil
}

func (s *Store) Dir() string  { return s.dir }
func (s *Store) Path() string { return s.path }

func (s *Store) saveLocked() error {
	raw, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmp, err := os.CreateTemp(s.dir, ".state-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil && runtime.GOOS != "windows" {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		if runtime.GOOS == "windows" {
			_ = os.Remove(s.path)
			if err2 := os.Rename(tmpName, s.path); err2 == nil {
				return nil
			}
		}
		return err
	}
	return nil
}

func (s *Store) mutate(fn func(*State) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	backup, err := json.Marshal(s.state)
	if err != nil {
		return err
	}
	if err := fn(&s.state); err != nil {
		return err
	}
	if s.state.Version == 0 {
		s.state.Version = model.StateVersion
	}
	if err := s.saveLocked(); err != nil {
		_ = json.Unmarshal(backup, &s.state)
		return err
	}
	return nil
}

func cloneState(st State) State {
	raw, err := json.Marshal(st)
	if err != nil {
		return st
	}
	var out State
	if err := json.Unmarshal(raw, &out); err != nil {
		return st
	}
	return out
}

// Snapshot returns a deep copy of the entire state.
func (s *Store) Snapshot() State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneState(s.state)
}

// Settings returns a copy of the current settings.
func (s *Store) Settings() model.Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.Settings
}

// UpdateSettings applies fn to a copy of settings and persists it.
func (s *Store) UpdateSettings(fn func(*model.Settings) error) error {
	return s.mutate(func(st *State) error {
		if err := fn(&st.Settings); err != nil {
			return err
		}
		st.Settings.UpdatedAt = time.Now().UTC()
		return nil
	})
}

func (s *Store) Nodes() []model.Node {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Node, len(s.state.Nodes))
	copy(out, s.state.Nodes)
	return out
}

func (s *Store) Node(id string) (model.Node, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, n := range s.state.Nodes {
		if n.ID == id {
			return n, true
		}
	}
	return model.Node{}, false
}

func (s *Store) UpsertNode(n model.Node) error {
	now := time.Now().UTC()
	return s.mutate(func(st *State) error {
		for i := range st.Nodes {
			if st.Nodes[i].ID == n.ID {
				n.CreatedAt = st.Nodes[i].CreatedAt
				n.UpdatedAt = now
				st.Nodes[i] = n
				return nil
			}
		}
		if n.CreatedAt.IsZero() {
			n.CreatedAt = now
		}
		n.UpdatedAt = now
		st.Nodes = append(st.Nodes, n)
		return nil
	})
}

func (s *Store) DeleteNode(id string) bool {
	removed := false
	_ = s.mutate(func(st *State) error {
		for i := range st.Nodes {
			if st.Nodes[i].ID == id {
				st.Nodes = append(st.Nodes[:i], st.Nodes[i+1:]...)
				removed = true
				break
			}
		}
		return nil
	})
	return removed
}

func (s *Store) Tunnels() []model.Tunnel {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Tunnel, len(s.state.Tunnels))
	copy(out, s.state.Tunnels)
	return out
}

func (s *Store) Tunnel(id string) (model.Tunnel, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, t := range s.state.Tunnels {
		if t.ID == id {
			return t, true
		}
	}
	return model.Tunnel{}, false
}

func (s *Store) UpsertTunnel(t model.Tunnel) error {
	now := time.Now().UTC()
	return s.mutate(func(st *State) error {
		for i := range st.Tunnels {
			if st.Tunnels[i].ID == t.ID {
				t.CreatedAt = st.Tunnels[i].CreatedAt
				t.UpdatedAt = now
				st.Tunnels[i] = t
				return nil
			}
		}
		if t.CreatedAt.IsZero() {
			t.CreatedAt = now
		}
		t.UpdatedAt = now
		st.Tunnels = append(st.Tunnels, t)
		return nil
	})
}

func (s *Store) DeleteTunnel(id string) bool {
	removed := false
	_ = s.mutate(func(st *State) error {
		for i := range st.Tunnels {
			if st.Tunnels[i].ID == id {
				st.Tunnels = append(st.Tunnels[:i], st.Tunnels[i+1:]...)
				removed = true
				break
			}
		}
		return nil
	})
	return removed
}

// Plans returns a copy of all customer plan templates.
func (s *Store) Plans() []model.Plan {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Plan, len(s.state.Plans))
	copy(out, s.state.Plans)
	return out
}

// Plan returns one plan template by ID.
func (s *Store) Plan(id string) (model.Plan, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.state.Plans {
		if p.ID == id {
			return p, true
		}
	}
	return model.Plan{}, false
}

// UpsertPlan inserts or replaces a plan template, preserving CreatedAt.
func (s *Store) UpsertPlan(p model.Plan) error {
	now := time.Now().UTC()
	return s.mutate(func(st *State) error {
		for i := range st.Plans {
			if st.Plans[i].ID == p.ID {
				p.CreatedAt = st.Plans[i].CreatedAt
				p.UpdatedAt = now
				st.Plans[i] = p
				return nil
			}
		}
		if p.CreatedAt.IsZero() {
			p.CreatedAt = now
		}
		p.UpdatedAt = now
		st.Plans = append(st.Plans, p)
		return nil
	})
}

// DeletePlan removes a plan template and reports whether it existed.
func (s *Store) DeletePlan(id string) bool {
	removed := false
	_ = s.mutate(func(st *State) error {
		for i := range st.Plans {
			if st.Plans[i].ID == id {
				st.Plans = append(st.Plans[:i], st.Plans[i+1:]...)
				removed = true
				break
			}
		}
		return nil
	})
	return removed
}

// Customers returns a deep copy of all customers.
func (s *Store) Customers() []model.Customer {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Customer, len(s.state.Customers))
	for i, c := range s.state.Customers {
		out[i] = cloneCustomer(c)
	}
	return out
}

// Customer returns one customer by ID.
func (s *Store) Customer(id string) (model.Customer, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, c := range s.state.Customers {
		if c.ID == id {
			return cloneCustomer(c), true
		}
	}
	return model.Customer{}, false
}

func cloneCustomer(c model.Customer) model.Customer {
	if c.History != nil {
		h := make([]model.CustomerEvent, len(c.History))
		copy(h, c.History)
		c.History = h
	}
	return c
}

// UpsertCustomer inserts or replaces a customer, preserving CreatedAt.
func (s *Store) UpsertCustomer(c model.Customer) error {
	now := time.Now().UTC()
	return s.mutate(func(st *State) error {
		c = cloneCustomer(c)
		for i := range st.Customers {
			if st.Customers[i].ID == c.ID {
				c.CreatedAt = st.Customers[i].CreatedAt
				c.UpdatedAt = now
				st.Customers[i] = c
				return nil
			}
		}
		if c.CreatedAt.IsZero() {
			c.CreatedAt = now
		}
		c.UpdatedAt = now
		st.Customers = append(st.Customers, c)
		return nil
	})
}

// DeleteCustomer removes a customer and reports whether it existed.
func (s *Store) DeleteCustomer(id string) bool {
	removed := false
	_ = s.mutate(func(st *State) error {
		for i := range st.Customers {
			if st.Customers[i].ID == id {
				st.Customers = append(st.Customers[:i], st.Customers[i+1:]...)
				removed = true
				break
			}
		}
		return nil
	})
	return removed
}

// Audit appends an audit entry and keeps the newest 500 records.
func (s *Store) Audit(entry model.AuditEntry) {
	_ = s.mutate(func(st *State) error {
		if entry.ID == "" {
			entry.ID = model.NewID("aud")
		}
		if entry.Time.IsZero() {
			entry.Time = time.Now().UTC()
		}
		st.Audit = append(st.Audit, entry)
		if len(st.Audit) > 500 {
			st.Audit = append([]model.AuditEntry(nil), st.Audit[len(st.Audit)-500:]...)
		}
		return nil
	})
}

// AuditLogs returns audit entries newest first, limited to limit (0 = all).
func (s *Store) AuditLogs(limit int) []model.AuditEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := len(s.state.Audit)
	if limit <= 0 || limit > n {
		limit = n
	}
	out := make([]model.AuditEntry, 0, limit)
	for i := n - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, s.state.Audit[i])
	}
	return out
}

func (s *Store) AppliedTunnels() []model.Tunnel {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Tunnel, len(s.state.AppliedTunnels))
	copy(out, s.state.AppliedTunnels)
	return out
}

func (s *Store) UpsertAppliedTunnel(t model.Tunnel) error {
	now := time.Now().UTC()
	return s.mutate(func(st *State) error {
		for i := range st.AppliedTunnels {
			if st.AppliedTunnels[i].ID == t.ID {
				t.CreatedAt = st.AppliedTunnels[i].CreatedAt
				t.UpdatedAt = now
				st.AppliedTunnels[i] = t
				return nil
			}
		}
		if t.CreatedAt.IsZero() {
			t.CreatedAt = now
		}
		t.UpdatedAt = now
		st.AppliedTunnels = append(st.AppliedTunnels, t)
		return nil
	})
}

func (s *Store) DeleteAppliedTunnel(id string) bool {
	removed := false
	_ = s.mutate(func(st *State) error {
		for i := range st.AppliedTunnels {
			if st.AppliedTunnels[i].ID == id {
				st.AppliedTunnels = append(st.AppliedTunnels[:i], st.AppliedTunnels[i+1:]...)
				removed = true
				break
			}
		}
		return nil
	})
	return removed
}

// Restore replaces the complete state after validating its shape. The local
// audit trail is always preserved (never rolled back from a backup) so that a
// restore cannot erase the history of who did what on this panel.
func (s *Store) Restore(st State) error {
	if st.Settings.AdminUser == "" || st.Settings.AdminHash == "" {
		return errors.New("backup does not contain valid admin credentials")
	}
	st.Version = model.StateVersion
	s.mu.Lock()
	defer s.mu.Unlock()
	st.Audit = append([]model.AuditEntry(nil), s.state.Audit...)
	old := s.state
	s.state = cloneState(st)
	if err := s.saveLocked(); err != nil {
		s.state = old
		return err
	}
	return nil
}

// UpdateNode mutates one node in place under the store lock. It reports
// whether the node was found.
func (s *Store) UpdateNode(id string, fn func(*model.Node)) (model.Node, bool) {
	var out model.Node
	found := false
	_ = s.mutate(func(st *State) error {
		for i := range st.Nodes {
			if st.Nodes[i].ID == id {
				fn(&st.Nodes[i])
				st.Nodes[i].UpdatedAt = time.Now().UTC()
				out = st.Nodes[i]
				found = true
				break
			}
		}
		return nil
	})
	return out, found
}

// UpdateTunnel mutates one tunnel in place under the store lock.
func (s *Store) UpdateTunnel(id string, fn func(*model.Tunnel)) (model.Tunnel, bool) {
	var out model.Tunnel
	found := false
	_ = s.mutate(func(st *State) error {
		for i := range st.Tunnels {
			if st.Tunnels[i].ID == id {
				fn(&st.Tunnels[i])
				st.Tunnels[i].UpdatedAt = time.Now().UTC()
				out = st.Tunnels[i]
				found = true
				break
			}
		}
		return nil
	})
	return out, found
}

// UpdateCustomer atomically mutates one customer under the store lock.
func (s *Store) UpdateCustomer(id string, fn func(*model.Customer)) (model.Customer, bool) {
	var out model.Customer
	found := false
	_ = s.mutate(func(st *State) error {
		for i := range st.Customers {
			if st.Customers[i].ID == id {
				fn(&st.Customers[i])
				st.Customers[i].UpdatedAt = time.Now().UTC()
				out = cloneCustomer(st.Customers[i])
				found = true
				break
			}
		}
		return nil
	})
	return out, found
}

// View returns a read-only copy for use by the backup package.
func (s *Store) View() State { return s.Snapshot() }
