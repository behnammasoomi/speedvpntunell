package model

import (
	"bytes"
	"encoding/json"
	"time"
)

// ──────────────────────────────────────────────────────────────
// Extended Models for hashem-panel parity
// ──────────────────────────────────────────────────────────────

// EngineType represents all supported tunnel engines
type EngineType string

// Additional engines (beyond base model.go)
const (
	EngineBaqer EngineType = "baqer" // FRP over SSH
	EngineSpoof EngineType = "spoof" // Spoofed IP + WireGuard
	EngineRaket EngineType = "raket" // KCP in raw TCP
	EngineSarab EngineType = "sarab" // Userspace multipath TCP relay (no kernel MPTCP required)
)

// GRECoverType represents GRE encapsulation methods
type GRECoverType string

const (
	GRECoverDirect GRECoverType = "direct" // Protocol 47
	GRECoverWSS    GRECoverType = "wss"    // TLS on web port
	GRECover6to4   GRECoverType = "6to4"   // Protocol 41
	GRECover4in6   GRECoverType = "4in6"   // IPv6
)

// TunnelProtocol represents the inner protocol
type TunnelProtocol string

const (
	ProtoTCP TunnelProtocol = "tcp"
	ProtoUDP TunnelProtocol = "udp"
)

// HealthStatus represents unified health model
type HealthStatus string

const (
	HealthOK       HealthStatus = "ok"
	HealthWarning  HealthStatus = "warning"
	HealthCritical HealthStatus = "critical"
	HealthUnknown  HealthStatus = "unknown"
)

// CarrierHealth represents health of a single carrier (transport)
type CarrierHealth struct {
	Engine       EngineType   `json:"engine"`
	Cover        GRECoverType `json:"cover,omitempty"` // for GRE
	Reachable    bool         `json:"reachable"`
	LatencyMS    float64      `json:"latency_ms"`
	LossPct      float64      `json:"loss_pct"`
	LastTestedAt time.Time    `json:"last_tested_at"`
	Message      string       `json:"message,omitempty"`
}

// TunnelHealth aggregates health for a tunnel
type TunnelHealth struct {
	TunnelID      string          `json:"tunnel_id"`
	Overall       HealthStatus    `json:"overall"`
	Carriers      []CarrierHealth `json:"carriers"`
	ActiveCarrier string          `json:"active_carrier"` // "engine:cover"
	LastCheckAt   time.Time       `json:"last_check_at"`
	NextCheckAt   time.Time       `json:"next_check_at"`
	UptimeSec     uint64          `json:"uptime_sec"`
	RXBytes       uint64          `json:"rx_bytes"`
	TXBytes       uint64          `json:"tx_bytes"`
	RXRate        float64         `json:"rx_rate"`
	TXRate        float64         `json:"tx_rate"`
}

// NodeHealth aggregates health for a node
type NodeHealth struct {
	NodeID       string         `json:"node_id"`
	Online       bool           `json:"online"`
	LatencyMS    float64        `json:"latency_ms"`
	LastSeenAt   time.Time      `json:"last_seen_at"`
	Tunnels      []TunnelHealth `json:"tunnels"`
	HubReachable bool           `json:"hub_reachable"`
	HubLatencyMS float64        `json:"hub_latency_ms"`
	Metrics      Metrics        `json:"metrics"`
}

// ──────────────────────────────────────────────────────────────
// Autopilot & Carrier Switching
// ──────────────────────────────────────────────────────────────

// AutopilotConfig holds autopilot settings per tunnel
type AutopilotConfig struct {
	Enabled           bool     `json:"enabled"`
	CheckIntervalSec  int      `json:"check_interval_sec"` // default 60
	FailureThreshold  int      `json:"failure_threshold"`  // consecutive failures before switch
	RecoveryThreshold int      `json:"recovery_threshold"` // successes before considering recovery
	MinLatencyMS      float64  `json:"min_latency_ms"`     // minimum latency to consider healthy
	MaxLatencyMS      float64  `json:"max_latency_ms"`     // maximum latency before switch
	MaxLossPct        float64  `json:"max_loss_pct"`       // packet loss % threshold
	PreferredCarriers []string `json:"preferred_carriers"` // ordered list: "engine:cover"
	AllowedCarriers   []string `json:"allowed_carriers"`   // carriers allowed to switch to
	CooldownSec       int      `json:"cooldown_sec"`       // minimum time between switches
	NotifyOnSwitch    bool     `json:"notify_on_switch"`   // send webhook/telegram on switch
}

// CarrierSwitchEvent records a carrier switch
type CarrierSwitchEvent struct {
	ID           string    `json:"id"`
	TunnelID     string    `json:"tunnel_id"`
	FromCarrier  string    `json:"from_carrier"`
	ToCarrier    string    `json:"to_carrier"`
	Reason       string    `json:"reason"`
	FromLatency  float64   `json:"from_latency_ms"`
	ToLatency    float64   `json:"to_latency_ms"`
	FromLoss     float64   `json:"from_loss_pct"`
	ToLoss       float64   `json:"to_loss_pct"`
	TriggeredBy  string    `json:"triggered_by"` // "autopilot" | "manual" | "watchdog"
	CreatedAt    time.Time `json:"created_at"`
	Success      bool      `json:"success"`
	ErrorMessage string    `json:"error_message,omitempty"`
}

// ──────────────────────────────────────────────────────────────
// Cluster Configuration
// ──────────────────────────────────────────────────────────────

// ClusterStrategy represents load balancing strategy
type ClusterStrategy string

const (
	ClusterStrategyFailover     ClusterStrategy = "failover"      // primary -> backup
	ClusterStrategyBalance      ClusterStrategy = "balance"       // round-robin
	ClusterStrategySticky       ClusterStrategy = "sticky"        // consistent hash by client IP
	ClusterStrategyLeastLatency ClusterStrategy = "least_latency" // lowest latency
	ClusterStrategyLeastConns   ClusterStrategy = "least_conns"   // fewest active connections
)

// ClusterConfig represents a cluster of foreign servers behind one Iran port
type ClusterConfig struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Strategy         ClusterStrategy `json:"strategy"`
	HubPort          int             `json:"hub_port"` // public port on Iran
	Enabled          bool            `json:"enabled"`
	MaxConcurrent    int             `json:"max_concurrent"`     // 0 = unlimited
	StickyTimeoutSec int             `json:"sticky_timeout_sec"` // for sticky strategy
	HealthCheckSec   int             `json:"health_check_sec"`   // interval
	Nodes            []ClusterNode   `json:"nodes"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

// ClusterNode represents a foreign server in a cluster
type ClusterNode struct {
	NodeID      string    `json:"node_id"`
	Weight      int       `json:"weight"`    // for balance strategy
	Priority    int       `json:"priority"`  // for failover (lower = higher priority)
	MaxConns    int       `json:"max_conns"` // 0 = unlimited
	Enabled     bool      `json:"enabled"`
	BackupOnly  bool      `json:"backup_only"` // only used when primary fails
	LatencyMS   float64   `json:"latency_ms"`  // current measured latency
	Online      bool      `json:"online"`
	LastCheckAt time.Time `json:"last_check_at"`
}

// ──────────────────────────────────────────────────────────────
// Path Test / Benchmark
// ──────────────────────────────────────────────────────────────

// PathTestConfig holds configuration for path testing
type PathTestConfig struct {
	TargetHubIP  string   `json:"target_hub_ip"`
	TargetNodeIP string   `json:"target_node_ip"`
	Engines      []string `json:"engines"`      // engine names to test
	Covers       []string `json:"covers"`       // GRE covers to test
	DurationSec  int      `json:"duration_sec"` // test duration per carrier
	PacketSize   int      `json:"packet_size"`  // test packet size
	IntervalMS   int      `json:"interval_ms"`  // packet interval
	TimeoutSec   int      `json:"timeout_sec"`  // overall timeout
	Concurrency  int      `json:"concurrency"`  // parallel tests
}

// PathTestResultSummary aggregates path test results
type PathTestResultSummary struct {
	TargetNodeIP string           `json:"target_node_ip"`
	TestedAt     time.Time        `json:"tested_at"`
	DurationSec  int              `json:"duration_sec"`
	Results      []PathTestResult `json:"results"`      // uses base model PathTestResult
	BestCarrier  string           `json:"best_carrier"` // "engine:cover"
	Recommend    string           `json:"recommend"`    // human-readable recommendation
}

// ──────────────────────────────────────────────────────────────
// Direct Download (XHTTP downloadSettings)
// ──────────────────────────────────────────────────────────────

// DownloadConfig holds XHTTP downloadSettings
type DownloadConfig struct {
	Enabled   bool   `json:"enabled"`
	Address   string `json:"address"`  // foreign download server address:port
	Network   string `json:"network"`  // xhttp, tcp, etc.
	Security  string `json:"security"` // reality, tls, none
	SNI       string `json:"sni,omitempty"`
	FP        string `json:"fp,omitempty"`
	PublicKey string `json:"public_key,omitempty"`
	ShortID   string `json:"short_id,omitempty"`
	SpiderX   string `json:"spider_x,omitempty"`
	Path      string `json:"path,omitempty"`
	Host      string `json:"host,omitempty"`
	Mode      string `json:"mode,omitempty"`
	Extra     string `json:"extra,omitempty"` // JSON string for additional xhttp settings
}

// ──────────────────────────────────────────────────────────────
// 3x-ui Integration Models
// ──────────────────────────────────────────────────────────────

// XUIInbound represents a 3x-ui inbound configuration
type XUIInbound struct {
	ID             int64           `json:"id"`
	Port           int             `json:"port"`
	Protocol       string          `json:"protocol"` // vless, vmess, trojan, etc.
	Tag            string          `json:"tag"`
	Listen         string          `json:"listen"`
	Remark         string          `json:"remark"`
	Enable         bool            `json:"enable"`
	Settings       string          `json:"settings"`       // JSON string
	StreamSettings string          `json:"streamSettings"` // JSON string
	Sniffing       string          `json:"sniffing"`       // JSON string
	Allocate       string          `json:"allocate"`       // JSON string
	Stats          XUIInboundStats `json:"stats,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

// UnmarshalJSON accepts both the legacy 3x-ui string-encoded settings fields and
// the v3 nested JSON objects, normalising them to JSON strings.
func (in *XUIInbound) UnmarshalJSON(raw []byte) error {
	type alias struct {
		ID             int64           `json:"id"`
		Port           int             `json:"port"`
		Protocol       string          `json:"protocol"`
		Tag            string          `json:"tag"`
		Listen         string          `json:"listen"`
		Remark         string          `json:"remark"`
		Enable         bool            `json:"enable"`
		Settings       json.RawMessage `json:"settings"`
		StreamSettings json.RawMessage `json:"streamSettings"`
		Sniffing       json.RawMessage `json:"sniffing"`
		Allocate       json.RawMessage `json:"allocate"`
		Stats          XUIInboundStats `json:"stats"`
		CreatedAt      json.RawMessage `json:"created_at"`
		UpdatedAt      json.RawMessage `json:"updated_at"`
	}
	var a alias
	if err := json.Unmarshal(raw, &a); err != nil {
		return err
	}
	in.ID = a.ID
	in.Port = a.Port
	in.Protocol = a.Protocol
	in.Tag = a.Tag
	in.Listen = a.Listen
	in.Remark = a.Remark
	in.Enable = a.Enable
	in.Stats = a.Stats
	in.Settings = normalizeRawJSON(a.Settings)
	in.StreamSettings = normalizeRawJSON(a.StreamSettings)
	in.Sniffing = normalizeRawJSON(a.Sniffing)
	in.Allocate = normalizeRawJSON(a.Allocate)
	in.CreatedAt = parseFlexibleTime(a.CreatedAt)
	in.UpdatedAt = parseFlexibleTime(a.UpdatedAt)
	return nil
}

func normalizeRawJSON(raw json.RawMessage) string {
	s := trimSpaceBytes(raw)
	if len(s) == 0 || string(s) == "null" {
		return ""
	}
	if s[0] == '"' {
		var str string
		if err := json.Unmarshal(s, &str); err == nil {
			return str
		}
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, s); err == nil {
		return compact.String()
	}
	return string(s)
}

func trimSpaceBytes(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\n' || b[0] == '\r' || b[0] == '\t') {
		b = b[1:]
	}
	for len(b) > 0 && (b[len(b)-1] == ' ' || b[len(b)-1] == '\n' || b[len(b)-1] == '\r' || b[len(b)-1] == '\t') {
		b = b[:len(b)-1]
	}
	return b
}

func parseFlexibleTime(raw json.RawMessage) time.Time {
	s := trimSpaceBytes(raw)
	if len(s) == 0 || string(s) == "null" {
		return time.Time{}
	}
	var t time.Time
	if s[0] == '"' {
		if json.Unmarshal(s, &t) == nil {
			return t
		}
		return time.Time{}
	}
	var ms int64
	if json.Unmarshal(s, &ms) == nil && ms > 0 {
		if ms > 1e12 {
			return time.UnixMilli(ms).UTC()
		}
		return time.Unix(ms, 0).UTC()
	}
	return time.Time{}
}

// XUIInboundStats holds traffic stats for an inbound
type XUIInboundStats struct {
	TotalTraffic int64 `json:"total"`
	Uplink       int64 `json:"uplink"`
	Downlink     int64 `json:"downlink"`
}

// XUIClient represents a 3x-ui client (user)
type XUIClient struct {
	ID         string    `json:"id"`
	Email      string    `json:"email"`
	Enable     bool      `json:"enable"`
	ExpiryTime int64     `json:"expiryTime"` // milliseconds
	TotalGB    int64     `json:"totalGB"`    // bytes
	Reset      int64     `json:"reset"`      // 0 = no reset
	SubID      string    `json:"subId"`
	Flow       string    `json:"flow,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// XUISettings holds connection settings for 3x-ui panel
type XUISettings struct {
	URL         string `json:"url"`                     // e.g., https://panel.example.com:2052
	Username    string `json:"username"`                // admin username
	Password    string `json:"password,omitempty"`      // admin password (never returned by the API)
	WebBasePath string `json:"web_base_path,omitempty"` // e.g., /secret/
	Enabled     bool   `json:"enabled"`
	AutoCreate  bool   `json:"auto_create"`        // automatically create/find an inbound for Xray tunnels
	InboundID   int64  `json:"inbound_id"`         // preferred existing inbound (0 = find by tag or create)
	Protocol    string `json:"protocol,omitempty"` // default protocol for new inbounds (vless)
	Domain      string `json:"domain,omitempty"`   // XHTTP host/domain written into new inbounds
}

// XUICredentials for login
type XUICredentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// XUILoginResponse from 3x-ui
type XUILoginResponse struct {
	Success bool   `json:"success"`
	Msg     string `json:"msg"`
	Obj     string `json:"obj"` // session cookie
}

// XUIAPIResponse generic response
type XUIAPIResponse struct {
	Success bool        `json:"success"`
	Msg     string      `json:"msg"`
	Obj     interface{} `json:"obj"`
}

// ──────────────────────────────────────────────────────────────
// Helpers
// ──────────────────────────────────────────────────────────────

// NewTunnelID creates a new tunnel ID
func NewTunnelID() string {
	return NewID("tun")
}

// NewNodeID creates a new node ID
func NewNodeID() string {
	return NewID("node")
}

// NewCustomerID creates a new customer ID
func NewCustomerID() string {
	return NewID("cus")
}

// NewPlanID creates a new plan ID
func NewPlanID() string {
	return NewID("plan")
}

// NewClusterID creates a new cluster ID
func NewClusterID() string {
	return NewID("clu")
}

// NewAutopilotID creates a new autopilot event ID
func NewAutopilotID() string {
	return NewID("apt")
}

// NewSwitchID creates a new carrier switch ID
func NewSwitchID() string {
	return NewID("sw")
}

// NewPathTestID creates a new path test ID
func NewPathTestID() string {
	return NewID("pt")
}
