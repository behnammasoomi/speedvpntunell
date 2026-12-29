package system

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// Runner executes system commands for tunnel engines.
type Runner interface {
	Run(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error)
	LookPath(file string) (string, error)
	DryRun() bool
}

// ExecRunner is the production command runner. When Dry is true, commands are
// recorded as no-ops so the panel can run in preview mode on any OS.
type ExecRunner struct {
	Dry bool
}

func (r *ExecRunner) DryRun() bool { return r.Dry }

func (r *ExecRunner) LookPath(file string) (string, error) {
	if r.Dry {
		return file, nil
	}
	return exec.LookPath(file)
}

func (r *ExecRunner) Run(ctx context.Context, timeout time.Duration, name string, args ...string) (string, error) {
	if r.Dry {
		return fmt.Sprintf("[dry-run] %s %s", name, strings.Join(args, " ")), nil
	}
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, name, args...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	out := strings.TrimSpace(buf.String())
	if cctx.Err() == context.DeadlineExceeded {
		return out, fmt.Errorf("%s timed out after %s", name, timeout)
	}
	if err != nil {
		if out != "" {
			return out, fmt.Errorf("%s: %w: %s", name, err, truncate(out, 300))
		}
		return out, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}

// RunShell executes a small POSIX shell script (used only for static, trusted
// templates with no user interpolation).
func RunShell(ctx context.Context, r Runner, timeout time.Duration, script string) (string, error) {
	if r.DryRun() {
		return "[dry-run] sh -c " + truncate(strings.ReplaceAll(strings.TrimSpace(script), "\n", "; "), 240), nil
	}
	return r.Run(ctx, timeout, "sh", "-c", script)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// ValidateArg rejects empty values or values starting with '-' so callers can
// never smuggle an option into a command.
func ValidateArg(v string) error {
	if strings.TrimSpace(v) == "" {
		return errors.New("empty command argument")
	}
	if strings.HasPrefix(v, "-") {
		return errors.New("argument must not start with '-'")
	}
	if strings.ContainsAny(v, "\x00\r\n") {
		return errors.New("argument contains control characters")
	}
	return nil
}
