package tunnel

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"speedvpntunell/internal/system"
)

type procEntry struct {
	cancel    context.CancelFunc
	running   bool
	logPath   string
	startedAt time.Time
	lastErr   string
	dry       bool
}

// ProcessManager owns long-running tunnel helper processes (frps, frpc,
// backhaul, xray) started by the panel or node agent.
type ProcessManager struct {
	mu    sync.Mutex
	procs map[string]*procEntry
	dry   bool
}

func NewProcessManager(dry bool) *ProcessManager {
	return &ProcessManager{procs: make(map[string]*procEntry), dry: dry}
}

func (p *ProcessManager) DryRun() bool { return p.dry }

// Start launches bin with args, logging to logPath. An existing process for
// key is stopped first so the operation is idempotent.
func (p *ProcessManager) Start(ctx context.Context, key, logPath, bin string, args ...string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("empty process key")
	}
	if err := system.ValidateArg(bin); err != nil {
		return fmt.Errorf("invalid binary: %w", err)
	}
	p.Stop(key)

	p.mu.Lock()
	defer p.mu.Unlock()
	entry := &procEntry{logPath: logPath, startedAt: time.Now(), dry: p.dry}
	if p.dry {
		entry.running = true
		p.procs[key] = entry
		_ = os.MkdirAll(filepath.Dir(logPath), 0o755)
		_ = os.WriteFile(logPath, []byte(fmt.Sprintf("[dry-run] %s %s\n", bin, strings.Join(args, " "))), 0o644)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return err
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	cctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(cctx, bin, args...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Env = append(os.Environ(), "PATH="+os.Getenv("PATH"))
	if err := cmd.Start(); err != nil {
		cancel()
		logFile.Close()
		entry.lastErr = err.Error()
		p.procs[key] = entry
		return fmt.Errorf("start %s: %w", filepath.Base(bin), err)
	}
	_ = logFile.Close()
	entry.cancel = cancel
	entry.running = true
	p.procs[key] = entry

	go func() {
		waitErr := cmd.Wait()
		p.mu.Lock()
		defer p.mu.Unlock()
		cur, ok := p.procs[key]
		if ok && cur == entry {
			cur.running = false
			cur.cancel = nil
			if waitErr != nil {
				cur.lastErr = waitErr.Error()
			}
		}
	}()
	return nil
}

// Stop terminates the process for key if present and waits briefly.
func (p *ProcessManager) Stop(key string) {
	p.mu.Lock()
	entry, ok := p.procs[key]
	if ok {
		entry.running = false
		if entry.cancel != nil {
			entry.cancel()
			entry.cancel = nil
		}
		delete(p.procs, key)
	}
	p.mu.Unlock()
	if ok && !p.dry {
		time.Sleep(80 * time.Millisecond)
	}
}

// StopPrefix stops every process whose key starts with prefix.
func (p *ProcessManager) StopPrefix(prefix string) {
	p.mu.Lock()
	var keys []string
	for k := range p.procs {
		if strings.HasPrefix(k, prefix) {
			keys = append(keys, k)
		}
	}
	p.mu.Unlock()
	for _, k := range keys {
		p.Stop(k)
	}
}

func (p *ProcessManager) StopAll() {
	p.mu.Lock()
	var keys []string
	for k := range p.procs {
		keys = append(keys, k)
	}
	p.mu.Unlock()
	for _, k := range keys {
		p.Stop(k)
	}
}

func (p *ProcessManager) Running(key string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	e, ok := p.procs[key]
	return ok && e.running
}

func (p *ProcessManager) LastError(key string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if e, ok := p.procs[key]; ok {
		return e.lastErr
	}
	return ""
}

func (p *ProcessManager) LogPath(key string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if e, ok := p.procs[key]; ok {
		return e.logPath
	}
	return ""
}

func (p *ProcessManager) ActiveKeys() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]string, 0, len(p.procs))
	for k, e := range p.procs {
		if e.running {
			out = append(out, k)
		}
	}
	return out
}
