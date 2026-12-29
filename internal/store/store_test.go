package store

import (
	"os"
	"path/filepath"
	"testing"

	"speedvpntunell/internal/model"
)

func TestOpenCreatesDirAndPersistsSettings(t *testing.T) {
	if _, err := Open("  "); err == nil {
		t.Fatal("empty dir accepted")
	}
	dir := filepath.Join(t.TempDir(), "nested", "data")
	st, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if st.Settings().Role != "" {
		t.Fatalf("expected empty defaults, got %+v", st.Settings())
	}
	err = st.UpdateSettings(func(sp *model.Settings) error {
		sp.Role = model.RoleHub
		sp.PanelPort = 8080
		sp.AdminUser = "admin"
		sp.AdminHash = "hash"
		return nil
	})
	if err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	// Re-open and confirm persistence.
	st2, err := Open(dir)
	if err != nil {
		t.Fatalf("re-Open: %v", err)
	}
	s := st2.Settings()
	if s.Role != model.RoleHub || s.AdminUser != "admin" || s.AdminHash != "hash" || s.UpdatedAt.IsZero() {
		t.Fatalf("settings not persisted: %+v", s)
	}
	raw, err := os.ReadFile(filepath.Join(dir, stateFileName))
	if err != nil || len(raw) == 0 {
		t.Fatalf("state.json missing: %v", err)
	}
}

func TestCorruptedStateIsRejected(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, stateFileName), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil {
		t.Fatal("corrupted state accepted")
	}
}

func TestNodesAndTunnelsCRUD(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	n := model.Node{ID: "node_1", Name: "DE", PublicIP: "198.51.100.10", Enabled: true}
	if err := st.UpsertNode(n); err != nil {
		t.Fatal(err)
	}
	if len(st.Nodes()) != 1 {
		t.Fatalf("expected 1 node, got %d", len(st.Nodes()))
	}
	if _, ok := st.Node("missing"); ok {
		t.Fatal("found nonexistent node")
	}
	updated, ok := st.UpdateNode("node_1", func(n *model.Node) { n.Name = "Germany" })
	if !ok || updated.Name != "Germany" || updated.CreatedAt.IsZero() {
		t.Fatalf("UpdateNode: %+v %v", updated, ok)
	}
	// Upsert of existing node must not duplicate it.
	if err := st.UpsertNode(updated); err != nil {
		t.Fatal(err)
	}
	if len(st.Nodes()) != 1 {
		t.Fatalf("duplicate node after upsert: %d", len(st.Nodes()))
	}

	tun := model.Tunnel{ID: "tun_1", Name: "SSH", Engine: model.EngineGREFRP, PublicPort: 2022}
	if err := st.UpsertTunnel(tun); err != nil {
		t.Fatal(err)
	}
	if len(st.Tunnels()) != 1 {
		t.Fatalf("expected 1 tunnel, got %d", len(st.Tunnels()))
	}
	if got, ok := st.Tunnel("tun_1"); !ok || got.Name != "SSH" {
		t.Fatalf("Tunnel: %+v %v", got, ok)
	}
	upd, ok := st.UpdateTunnel("tun_1", func(x *model.Tunnel) { x.Status = model.StatusRunning })
	if !ok || upd.Status != model.StatusRunning {
		t.Fatalf("UpdateTunnel: %+v %v", upd, ok)
	}
	if _, ok := st.UpdateTunnel("missing", func(x *model.Tunnel) {}); ok {
		t.Fatal("updated nonexistent tunnel")
	}

	// Applied tunnels (agent side).
	if err := st.UpsertAppliedTunnel(tun); err != nil {
		t.Fatal(err)
	}
	if len(st.AppliedTunnels()) != 1 {
		t.Fatalf("expected 1 applied tunnel, got %d", len(st.AppliedTunnels()))
	}
	if !st.DeleteAppliedTunnel("tun_1") || len(st.AppliedTunnels()) != 0 {
		t.Fatal("DeleteAppliedTunnel failed")
	}

	// Deleting a node must not touch tunnels; callers enforce that at the API level.
	if !st.DeleteNode("node_1") || len(st.Nodes()) != 0 {
		t.Fatal("DeleteNode failed")
	}
	if st.DeleteNode("node_1") {
		t.Fatal("deleted node twice")
	}
	if !st.DeleteTunnel("tun_1") || len(st.Tunnels()) != 0 {
		t.Fatal("DeleteTunnel failed")
	}
}

func TestSnapshotIsDeepCopy(t *testing.T) {
	st, _ := Open(t.TempDir())
	_ = st.UpsertNode(model.Node{ID: "node_1", Name: "DE"})
	snap := st.Snapshot()
	snap.Nodes[0].Name = "mutated"
	if got, _ := st.Node("node_1"); got.Name != "DE" {
		t.Fatalf("snapshot mutation leaked into store: %+v", got)
	}
}

func TestAuditKeepsNewestEntries(t *testing.T) {
	st, _ := Open(t.TempDir())
	st.Audit(model.AuditEntry{User: "admin", Action: "test", Detail: "oldest"})
	for i := 0; i < 510; i++ {
		st.Audit(model.AuditEntry{User: "admin", Action: "test", Detail: "entry"})
	}
	all := st.AuditLogs(0)
	if len(all) != 500 {
		t.Fatalf("expected 500 audit entries, got %d", len(all))
	}
	limit := st.AuditLogs(5)
	if len(limit) != 5 {
		t.Fatalf("expected 5 entries, got %d", len(limit))
	}
	// Newest first.
	if !limit[0].Time.After(limit[4].Time) && !limit[0].Time.Equal(limit[4].Time) {
		t.Fatal("audit logs are not newest-first")
	}
}

func TestRestoreValidatesAndReplaces(t *testing.T) {
	st, _ := Open(t.TempDir())
	_ = st.UpsertNode(model.Node{ID: "node_old", Name: "Old"})
	st.Audit(model.AuditEntry{User: "admin", Action: "old"})

	// Missing credentials must be rejected without changing state.
	err := st.Restore(State{Settings: model.Settings{AdminUser: "admin"}})
	if err == nil {
		t.Fatal("Restore without admin hash accepted")
	}
	if len(st.Nodes()) != 1 {
		t.Fatal("failed Restore modified state")
	}

	next := State{
		Version:  99,
		Settings: model.Settings{Role: model.RoleHub, AdminUser: "admin", AdminHash: "newhash"},
		Nodes:    []model.Node{{ID: "node_new", Name: "New"}},
		Tunnels:  []model.Tunnel{{ID: "tun_new", Name: "T", Engine: model.EngineXray}},
	}
	if err := st.Restore(next); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if len(st.Nodes()) != 1 || st.Nodes()[0].ID != "node_new" {
		t.Fatalf("restore did not replace nodes: %+v", st.Nodes())
	}
	if len(st.Tunnels()) != 1 || st.Tunnels()[0].ID != "tun_new" {
		t.Fatalf("restore did not replace tunnels: %+v", st.Tunnels())
	}
	if logs := st.AuditLogs(0); len(logs) != 1 || logs[0].Action != "old" {
		t.Fatalf("restore should preserve the local audit log, got %+v", logs)
	}
	if st.Snapshot().Version != model.StateVersion {
		t.Fatal("restore should normalize state version")
	}
	// Restored state must be persisted.
	st2, err := Open(st.Dir())
	if err != nil {
		t.Fatal(err)
	}
	if len(st2.Nodes()) != 1 || st2.Nodes()[0].ID != "node_new" {
		t.Fatal("restored state not persisted")
	}
}
