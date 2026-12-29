package system

import (
	"sync"
	"time"

	"speedvpntunell/internal/model"
)

type rawMetrics struct {
	Hostname  string
	OS        string
	Arch      string
	NumCPU    int
	UptimeSec uint64
	Load1     float64
	Load5     float64
	Load15    float64
	CPUTotal  uint64
	CPUIdle   uint64
	MemTotal  uint64
	MemAvail  uint64
	DiskTotal uint64
	DiskUsed  uint64
	RXBytes   uint64
	TXBytes   uint64
	HasCPU    bool
	HasNet    bool
}

// Collector keeps previous CPU/network counters to compute deltas.
type Collector struct {
	mu       sync.Mutex
	prev     rawMetrics
	prevTime time.Time
	hasPrev  bool
}

func NewCollector() *Collector { return &Collector{} }

// Collect returns a metrics snapshot with CPU percent and RX/TX rates.
func (c *Collector) Collect() model.Metrics {
	now := time.Now()
	raw, err := readPlatformMetrics()
	if err != nil {
		return model.Metrics{Timestamp: now.UTC()}
	}
	m := model.Metrics{
		Hostname:  raw.Hostname,
		OS:        raw.OS,
		Arch:      raw.Arch,
		NumCPU:    raw.NumCPU,
		UptimeSec: raw.UptimeSec,
		Load1:     raw.Load1,
		Load5:     raw.Load5,
		Load15:    raw.Load15,
		MemTotal:  raw.MemTotal,
		MemUsed:   subClamp(raw.MemTotal, raw.MemAvail),
		DiskTotal: raw.DiskTotal,
		DiskUsed:  raw.DiskUsed,
		RXBytes:   raw.RXBytes,
		TXBytes:   raw.TXBytes,
		Timestamp: now.UTC(),
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.hasPrev {
		elapsed := now.Sub(c.prevTime).Seconds()
		if elapsed > 0.05 {
			if raw.HasCPU && c.prev.HasCPU {
				dt := raw.CPUTotal - c.prev.CPUTotal
				di := raw.CPUIdle - c.prev.CPUIdle
				if dt > 0 && di <= dt {
					m.CPUPercent = round1(float64(dt-di) / float64(dt) * 100)
				}
			}
			if raw.HasNet && c.prev.HasNet {
				if raw.RXBytes >= c.prev.RXBytes {
					m.RXRate = float64(raw.RXBytes-c.prev.RXBytes) / elapsed
				}
				if raw.TXBytes >= c.prev.TXBytes {
					m.TXRate = float64(raw.TXBytes-c.prev.TXBytes) / elapsed
				}
			}
		}
	}
	c.prev = raw
	c.prevTime = now
	c.hasPrev = true
	return m
}

func subClamp(total, avail uint64) uint64 {
	if avail >= total {
		return 0
	}
	return total - avail
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10
}
