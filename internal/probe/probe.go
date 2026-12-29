package probe

import (
	"context"
	"math"
	"net"
	"strconv"
	"time"

	"speedvpntunell/internal/model"
)

// TCP measures connection-establishment latency to host:port over several
// attempts. It never needs root privileges and works for any TCP service.
func TCP(ctx context.Context, host string, port, count int, timeout time.Duration) model.PathTestResult {
	res := model.PathTestResult{Target: net.JoinHostPort(host, strconv.Itoa(port)), TestedAt: time.Now().UTC()}
	if count <= 0 {
		count = 5
	}
	if count > 20 {
		count = 20
	}
	if timeout <= 0 {
		timeout = 1500 * time.Millisecond
	}
	d := net.Dialer{Timeout: timeout}
	var total float64
	for i := 0; i < count; i++ {
		start := time.Now()
		conn, err := d.DialContext(ctx, "tcp", res.Target)
		if err == nil {
			ms := float64(time.Since(start).Microseconds()) / 1000.0
			res.Samples = append(res.Samples, round2(ms))
			total += ms
			_ = conn.Close()
		}
	}
	if len(res.Samples) == 0 {
		res.LossPct = 100
		res.Message = "target did not accept TCP connections"
		return res
	}
	res.Reachable = true
	res.LossPct = round2(float64(count-len(res.Samples)) / float64(count) * 100)
	res.AvgMS = round2(total / float64(len(res.Samples)))
	res.MinMS = res.Samples[0]
	res.MaxMS = res.Samples[0]
	var jitterSum float64
	for i, s := range res.Samples {
		if s < res.MinMS {
			res.MinMS = s
		}
		if s > res.MaxMS {
			res.MaxMS = s
		}
		if i > 0 {
			jitterSum += math.Abs(s - res.Samples[i-1])
		}
	}
	if len(res.Samples) > 1 {
		res.JitterMS = round2(jitterSum / float64(len(res.Samples)-1))
	}
	return res
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
