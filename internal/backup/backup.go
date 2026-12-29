package backup

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"speedvpntunell/internal/model"
	"speedvpntunell/internal/store"
)

const magic = "SVPNBK1\n"

const (
	saltLen   = 16
	nonceLen  = 12
	keyLen    = 32
	iterCount = 210000
)

// Envelope is the plaintext metadata encrypted inside the backup.
type Envelope struct {
	Version   int         `json:"version"`
	CreatedAt time.Time   `json:"created_at"`
	Hostname  string      `json:"hostname,omitempty"`
	State     store.State `json:"state"`
}

// Encrypt serializes and encrypts a state snapshot with AES-256-GCM.
func Encrypt(state store.State, password string) ([]byte, error) {
	if len(password) < 8 {
		return nil, errors.New("backup password must be at least 8 characters")
	}
	host, _ := os.Hostname()
	env := Envelope{Version: 1, CreatedAt: time.Now().UTC(), Hostname: host, State: state}
	plain, err := json.Marshal(env)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	key := pbkdf2SHA256([]byte(password), salt, iterCount, keyLen)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, nonceLen)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	sealed := gcm.Seal(nil, nonce, plain, nil)
	out := make([]byte, 0, len(magic)+8+saltLen+nonceLen+len(sealed))
	out = append(out, magic...)
	var iter [8]byte
	binary.BigEndian.PutUint64(iter[:], uint64(iterCount))
	out = append(out, iter[:]...)
	out = append(out, salt...)
	out = append(out, nonce...)
	out = append(out, sealed...)
	return out, nil
}

// Decrypt verifies and decrypts a backup file created by Encrypt.
func Decrypt(data []byte, password string) (Envelope, error) {
	var env Envelope
	if len(data) < len(magic)+8+saltLen+nonceLen+16 || string(data[:len(magic)]) != magic {
		return env, errors.New("not a speedvpntunell encrypted backup")
	}
	p := len(magic)
	iter := int(binary.BigEndian.Uint64(data[p : p+8]))
	p += 8
	if iter < 10000 || iter > 2000000 {
		return env, errors.New("unsupported backup format")
	}
	salt := data[p : p+saltLen]
	p += saltLen
	nonce := data[p : p+nonceLen]
	p += nonceLen
	sealed := data[p:]
	key := pbkdf2SHA256([]byte(password), salt, iter, keyLen)
	block, err := aes.NewCipher(key)
	if err != nil {
		return env, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return env, err
	}
	plain, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		return env, errors.New("wrong password or corrupted backup")
	}
	if err := json.Unmarshal(plain, &env); err != nil {
		return env, fmt.Errorf("invalid backup payload: %w", err)
	}
	if env.Version != 1 {
		return env, fmt.Errorf("unsupported backup payload version %d", env.Version)
	}
	if env.State.Settings.AdminUser == "" || env.State.Settings.AdminHash == "" {
		return env, errors.New("backup payload is missing admin credentials")
	}
	return env, nil
}

// WriteFile encrypts state and writes it with 0600 permissions.
func WriteFile(path string, state store.State, password string) error {
	data, err := Encrypt(state, password)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// ReadFile reads and decrypts a backup file.
func ReadFile(path, password string) (Envelope, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Envelope{}, err
	}
	return Decrypt(data, password)
}

// SettingsSummary returns non-secret parts of state for display.
func SettingsSummary(state store.State) map[string]any {
	return map[string]any{
		"nodes":     len(state.Nodes),
		"tunnels":   len(state.Tunnels),
		"role":      state.Settings.Role,
		"node_name": state.Settings.NodeName,
		"version":   model.StateVersion,
	}
}

func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	prf := hmac.New(sha256.New, password)
	hLen := prf.Size()
	numBlocks := (keyLen + hLen - 1) / hLen
	dk := make([]byte, 0, numBlocks*hLen)
	U := make([]byte, hLen)
	T := make([]byte, hLen)
	buf := make([]byte, 4)
	for block := 1; block <= numBlocks; block++ {
		prf.Reset()
		prf.Write(salt)
		binary.BigEndian.PutUint32(buf, uint32(block))
		prf.Write(buf)
		U = prf.Sum(U[:0])
		copy(T, U)
		for n := 2; n <= iter; n++ {
			prf.Reset()
			prf.Write(U)
			U = prf.Sum(U[:0])
			for i := range T {
				T[i] ^= U[i]
			}
		}
		dk = append(dk, T...)
	}
	return dk[:keyLen]
}
