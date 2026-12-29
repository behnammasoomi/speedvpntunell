//go:build !linux

package system

import (
	"os"
	"runtime"
	"time"
)

// readPlatformMetrics provides a reduced snapshot on non-Linux systems so the
// panel can be developed and previewed on Windows/macOS.
func readPlatformMetrics() (rawMetrics, error) {
	var r rawMetrics
	r.OS = runtime.GOOS
	r.Arch = runtime.GOARCH
	r.NumCPU = runtime.NumCPU()
	r.Hostname, _ = os.Hostname()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	r.MemTotal = ms.Sys
	r.MemAvail = ms.HeapReleased
	r.UptimeSec = uint64(time.Since(processStart).Seconds())
	return r, nil
}

var processStart = time.Now()
