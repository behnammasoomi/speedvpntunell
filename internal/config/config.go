package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// DefaultDataDir returns the default state directory for the current OS.
func DefaultDataDir() string {
	if v := strings.TrimSpace(os.Getenv("SPEEDVPNTUNELL_DATA")); v != "" {
		return v
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(".", "data")
	}
	return "/etc/speedvpntunell"
}

// ResolveDataDir picks an explicit value, then env, then the platform default.
func ResolveDataDir(explicit string) string {
	if strings.TrimSpace(explicit) != "" {
		return explicit
	}
	return DefaultDataDir()
}
