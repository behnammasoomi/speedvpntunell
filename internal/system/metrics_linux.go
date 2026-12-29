//go:build linux

package system

import (
	"bufio"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

func readPlatformMetrics() (rawMetrics, error) {
	var r rawMetrics
	r.OS = runtime.GOOS
	r.Arch = runtime.GOARCH
	r.NumCPU = runtime.NumCPU()
	r.Hostname, _ = os.Hostname()

	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		fields := strings.Fields(string(b))
		if len(fields) > 0 {
			if f, err := strconv.ParseFloat(fields[0], 64); err == nil {
				r.UptimeSec = uint64(f)
			}
		}
	}
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		fields := strings.Fields(string(b))
		if len(fields) >= 3 {
			r.Load1, _ = strconv.ParseFloat(fields[0], 64)
			r.Load5, _ = strconv.ParseFloat(fields[1], 64)
			r.Load15, _ = strconv.ParseFloat(fields[2], 64)
		}
	}
	if b, err := os.ReadFile("/proc/stat"); err == nil {
		lines := strings.Split(string(b), "\n")
		if len(lines) > 0 && strings.HasPrefix(lines[0], "cpu ") {
			fields := strings.Fields(lines[0])[1:]
			var total, idle uint64
			for i, f := range fields {
				v, _ := strconv.ParseUint(f, 10, 64)
				total += v
				if i == 3 || i == 4 { // idle + iowait
					idle += v
				}
			}
			if total > 0 {
				r.CPUTotal, r.CPUIdle, r.HasCPU = total, idle, true
			}
		}
	}
	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		sc := bufio.NewScanner(strings.NewReader(string(b)))
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "MemTotal:") {
				r.MemTotal = parseKB(line) * 1024
			} else if strings.HasPrefix(line, "MemAvailable:") {
				r.MemAvail = parseKB(line) * 1024
			}
		}
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs("/", &st); err == nil {
		r.DiskTotal = st.Blocks * uint64(st.Bsize)
		free := st.Bavail * uint64(st.Bsize)
		r.DiskUsed = subClamp(r.DiskTotal, free)
	}
	if b, err := os.ReadFile("/proc/net/dev"); err == nil {
		sc := bufio.NewScanner(strings.NewReader(string(b)))
		var rx, tx uint64
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if !strings.Contains(line, ":") {
				continue
			}
			parts := strings.SplitN(line, ":", 2)
			name := strings.TrimSpace(parts[0])
			if name == "lo" {
				continue
			}
			fields := strings.Fields(parts[1])
			if len(fields) < 16 {
				continue
			}
			a, _ := strconv.ParseUint(fields[0], 10, 64)
			b, _ := strconv.ParseUint(fields[8], 10, 64)
			rx += a
			tx += b
		}
		r.RXBytes, r.TXBytes, r.HasNet = rx, tx, true
	}
	return r, nil
}

func parseKB(line string) uint64 {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return 0
	}
	v, _ := strconv.ParseUint(fields[1], 10, 64)
	return v
}
