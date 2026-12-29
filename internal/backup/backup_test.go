package backup

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/store"
)

func sampleState() store.State {
	return store.State{
		Version: model.StateVersion,
		Settings: model.Settings{
			Version:        model.StateVersion,
			Role:           model.RoleHub,
			PanelPort:      8080,
			PanelPath:      "panel",
			AdminUser:      "admin",
			AdminHash:      "pbkdf2-sha256$210000$c2FsdA$aGFzaA",
			SessionSecret:  "session-secret-value",
			PublicIP:       "203.0.113.10",
			InitializedAt:  time.Now().UTC(),
			TelegramChat:   "12345",
			BackhaulBinary: "/usr/local/bin/backhaul",
		},
		Nodes: []model.Node{{
			ID: "node_abc123", Name: "Germany 1", PublicIP: "198.51.100.20",
			AgentURL: "https://198.51.100.20:8443", AgentToken: "agent-token-1234567890",
			Enabled: true,
		}},
		Tunnels: []model.Tunnel{{
			ID: "tun_abc123", Name: "SSH", NodeID: "node_abc123", Engine: model.EngineGREFRP,
			Protocol: "tcp", Enabled: true, PublicPort: 2022, TargetPort: 22,
			ControlPort: 7100, GreLocalIP: "10.210.0.1", GreRemoteIP: "10.210.0.2",
			Secret: "tunnel-secret-1234567890", EngineConfig: map[string]any{"k": "v"},
		}},
	}
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	state := sampleState()
	data, err := Encrypt(state, "backup-password-1")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if !bytes.HasPrefix(data, []byte(magic)) {
		t.Fatal("missing magic header")
	}
	// Plaintext secrets must never appear in the ciphertext.
	for _, secret := range []string{"agent-token-1234567890", "tunnel-secret-1234567890", "session-secret-value"} {
		if bytes.Contains(data, []byte(secret)) {
			t.Fatalf("ciphertext leaks %q", secret)
		}
	}
	env, err := Decrypt(data, "backup-password-1")
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if env.Version != 1 || env.State.Settings.AdminUser != "admin" {
		t.Fatalf("unexpected envelope: %+v", env)
	}
	if len(env.State.Nodes) != 1 || env.State.Nodes[0].AgentToken != "agent-token-1234567890" {
		t.Fatalf("node not preserved: %+v", env.State.Nodes)
	}
	if len(env.State.Tunnels) != 1 || env.State.Tunnels[0].Secret != "tunnel-secret-1234567890" {
		t.Fatalf("tunnel not preserved: %+v", env.State.Tunnels)
	}
	if env.State.Tunnels[0].EngineConfig["k"] != "v" {
		t.Fatalf("engine config not preserved: %+v", env.State.Tunnels[0].EngineConfig)
	}
}

func TestDecryptRejectsBadInput(t *testing.T) {
	data, err := Encrypt(sampleState(), "backup-password-1")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if _, err := Decrypt(data, "wrong-password-1"); err == nil {
		t.Fatal("wrong password accepted")
	}
	tampered := append([]byte(nil), data...)
	tampered[len(tampered)-5] ^= 0xff
	if _, err := Decrypt(tampered, "backup-password-1"); err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
	if _, err := Decrypt([]byte("not a backup at all, just some text that is long enough"), "backup-password-1"); err == nil {
		t.Fatal("garbage accepted")
	}
	if _, err := Decrypt(data[:20], "backup-password-1"); err == nil {
		t.Fatal("truncated backup accepted")
	}
}

func TestEncryptInputLimits(t *testing.T) {
	if _, err := Encrypt(sampleState(), "short"); err == nil {
		t.Fatal("short password accepted")
	}
	st := sampleState()
	st.Settings.AdminHash = ""
	if _, err := Encrypt(st, "backup-password-1"); err != nil {
		t.Fatalf("Encrypt without admin hash should still succeed: %v", err)
	}
}

func TestWriteAndReadFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "backup.svpnbk")
	if err := WriteFile(path, sampleState(), "backup-password-1"); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	env, err := ReadFile(path, "backup-password-1")
	if err != nil || len(env.State.Nodes) != 1 {
		t.Fatalf("ReadFile: %+v %v", env, err)
	}
	if _, err := ReadFile(path, "wrong-password-1"); err == nil {
		t.Fatal("wrong password read succeeded")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Fatal("empty backup file")
	}
}

func TestSettingsSummary(t *testing.T) {
	sum := SettingsSummary(sampleState())
	if sum["role"] != model.RoleHub || sum["nodes"] != 1 || sum["tunnels"] != 1 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
}
