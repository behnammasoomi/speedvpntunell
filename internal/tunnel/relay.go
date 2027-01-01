package tunnel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

type relayHandle struct {
	ln      net.Listener
	cancel  context.CancelFunc
	done    chan struct{}
	listen  string
	target  string
	lastErr string
	handle  func(context.Context, net.Conn)
}

// RelayManager runs in-process TCP relays on the hub. A relay accepts user
// connections on a public port and forwards them over the GRE tunnel to a
// service on the foreign node (used by the Xray and GRE-link engines).
type RelayManager struct {
	mu     sync.Mutex
	dry    bool
	relays map[string]*relayHandle
}

func NewRelayManager(dry bool) *RelayManager {
	return &RelayManager{relays: make(map[string]*relayHandle), dry: dry}
}

func (m *RelayManager) Ensure(key, listenAddr, targetAddr string) error {
	if key == "" || listenAddr == "" || targetAddr == "" {
		return errors.New("relay key, listen and target are required")
	}
	m.Stop(key)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dry {
		m.relays[key] = &relayHandle{listen: listenAddr, target: targetAddr}
		return nil
	}
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", listenAddr, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	h := &relayHandle{ln: ln, cancel: cancel, done: make(chan struct{}), listen: listenAddr, target: targetAddr}
	m.relays[key] = h
	go m.serve(ctx, h, ln)
	return nil
}

// EnsureFunc starts an in-process TCP listener whose accepted connections are
// handled by the supplied function. It is used by the Sarab multipath engine
// (hub ingress and node data listener). In dry-run mode the listener is only
// recorded so status reports stay deterministic.
func (m *RelayManager) EnsureFunc(key, listenAddr string, handle func(context.Context, net.Conn)) error {
	if key == "" || listenAddr == "" || handle == nil {
		return errors.New("relay key, listen and handler are required")
	}
	m.Stop(key)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dry {
		m.relays[key] = &relayHandle{listen: listenAddr, handle: handle}
		return nil
	}
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", listenAddr, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	h := &relayHandle{ln: ln, cancel: cancel, done: make(chan struct{}), listen: listenAddr, handle: handle}
	m.relays[key] = h
	go m.serve(ctx, h, ln)
	return nil
}

func (m *RelayManager) serve(ctx context.Context, h *relayHandle, ln net.Listener) {
	if h.done != nil {
		defer close(h.done)
	}
	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return
			default:
				return
			}
		}
		if h.handle != nil {
			go h.handle(ctx, conn)
			continue
		}
		go relayConn(ctx, conn, h.target)
	}
}

func relayConn(ctx context.Context, client net.Conn, target string) {
	defer client.Close()
	d := net.Dialer{Timeout: 8 * time.Second}
	up, err := d.DialContext(ctx, "tcp", target)
	if err != nil {
		return
	}
	defer up.Close()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(up, client)
		if tc, ok := up.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(client, up)
		if tc, ok := client.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
	}()
	wg.Wait()
}

func (m *RelayManager) Stop(key string) {
	m.mu.Lock()
	h, ok := m.relays[key]
	if ok {
		delete(m.relays, key)
	}
	m.mu.Unlock()
	if ok && h != nil {
		if h.cancel != nil {
			h.cancel()
		}
		if h.ln != nil {
			_ = h.ln.Close()
		}
	}
}

func (m *RelayManager) StopAll() {
	m.mu.Lock()
	keys := make([]string, 0, len(m.relays))
	for k := range m.relays {
		keys = append(keys, k)
	}
	m.mu.Unlock()
	for _, k := range keys {
		m.Stop(k)
	}
}

func (m *RelayManager) Active(key string) bool {
	m.mu.Lock()
	h, ok := m.relays[key]
	m.mu.Unlock()
	if !ok || h == nil {
		return false
	}
	if h.done != nil {
		select {
		case <-h.done:
			return false
		default:
		}
	}
	return true
}

func (m *RelayManager) Target(key string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if h, ok := m.relays[key]; ok {
		return h.target
	}
	return ""
}
