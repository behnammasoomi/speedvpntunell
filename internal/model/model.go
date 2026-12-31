package model

import (
	"strings"
	"time"

	"speedvpntunell/internal/randutil"
)

const (
	RoleHub  = "hub"
	RoleNode = "node"

	EngineGREFRP   = "gre-frp"
	EngineGRELink  = "gre-link"
	EngineBackhaul = "backhaul"
	EngineXray     = "xray"

	StatusStopped  = "stopped"
	StatusRunning  = "running"
	StatusDegraded = "degraded"
	StatusError    = "error"

	StateVersion = 1
)

// Settings holds panel-wide configuration and secrets.
type Settings struct {
	Version        int         `json:"version"`
	PanelPort      int         `json:"panel_port"`
	PanelPath      string      `json:"panel_path"`
	AdminUser      string      `json:"admin_user"`
	AdminHash      string      `json:"admin_hash"`
	SessionSecret  string      `json:"session_secret"`
	TOTPSecret     string      `json:"totp_secret,omitempty"`
	TOTPEnabled    bool        `json:"totp_enabled"`
	Role           string      `json:"role"`
	NodeID         string      `json:"node_id"`
	NodeName       string      `json:"node_name"`
	ListenAddr     string      `json:"listen_addr"`
	AgentPort      int         `json:"agent_port"`
	AgentListen    string      `json:"agent_listen"`
	AgentToken     string      `json:"agent_token"`
	PublicIP       string      `json:"public_ip"`
	HubAgentURL    string      `json:"hub_agent_url,omitempty"`
	HubGreIP       string      `json:"hub_gre_ip,omitempty"`
	DryRun         bool        `json:"dry_run"`
	FRPSBinary     string      `json:"frps_binary,omitempty"`
	FRPCBinary     string      `json:"frpc_binary,omitempty"`
	XrayBinary     string      `json:"xray_binary,omitempty"`
	BackhaulBinary string      `json:"backhaul_binary,omitempty"`
	TelegramToken  string      `json:"telegram_token,omitempty"`
	TelegramChat   string      `json:"telegram_chat_id,omitempty"`
	WebhookURL     string      `json:"webhook_url,omitempty"`
	XUI            XUISettings `json:"xui,omitempty"`
	InitializedAt  time.Time   `json:"initialized_at"`
	UpdatedAt      time.Time   `json:"updated_at"`
}

// Metrics is a point-in-time snapshot of a server's health.
type Metrics struct {
	Hostname   string    `json:"hostname"`
	OS         string    `json:"os"`
	Arch       string    `json:"arch"`
	NumCPU     int       `json:"num_cpu"`
	UptimeSec  uint64    `json:"uptime_sec"`
	Load1      float64   `json:"load1"`
	Load5      float64   `json:"load5"`
	Load15     float64   `json:"load15"`
	CPUPercent float64   `json:"cpu_percent"`
	MemTotal   uint64    `json:"mem_total"`
	MemUsed    uint64    `json:"mem_used"`
	DiskTotal  uint64    `json:"disk_total"`
	DiskUsed   uint64    `json:"disk_used"`
	RXBytes    uint64    `json:"rx_bytes"`
	TXBytes    uint64    `json:"tx_bytes"`
	RXRate     float64   `json:"rx_rate"`
	TXRate     float64   `json:"tx_rate"`
	Timestamp  time.Time `json:"timestamp"`
}

// Node is a foreign server managed by the hub (the hub itself is implicit).
type Node struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	PublicIP   string    `json:"public_ip"`
	Region     string    `json:"region,omitempty"`
	Provider   string    `json:"provider,omitempty"`
	AgentURL   string    `json:"agent_url"`
	AgentToken string    `json:"agent_token"`
	Enabled    bool      `json:"enabled"`
	Online     bool      `json:"online"`
	LastSeen   time.Time `json:"last_seen,omitempty"`
	LatencyMS  float64   `json:"latency_ms"`
	LastError  string    `json:"last_error,omitempty"`
	Metrics    Metrics   `json:"metrics"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Tunnel describes a link between the Iran hub and one foreign node.
type Tunnel struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	NodeID        string         `json:"node_id"`
	Engine        string         `json:"engine"`
	Protocol      string         `json:"protocol"` // tcp or udp
	Enabled       bool           `json:"enabled"`
	AutoStart     bool           `json:"auto_start"`
	AutoRestart   bool           `json:"auto_restart"`
	HubPublicIP   string         `json:"hub_public_ip,omitempty"`
	HubIface      string         `json:"hub_iface,omitempty"`
	GreLocalIP    string         `json:"gre_local_ip,omitempty"`  // hub side of the /30
	GreRemoteIP   string         `json:"gre_remote_ip,omitempty"` // node side of the /30
	GreKey        int            `json:"gre_key,omitempty"`
	ControlPort   int            `json:"control_port"`
	PublicPort    int            `json:"public_port"`
	TargetHost    string         `json:"target_host,omitempty"`
	TargetPort    int            `json:"target_port,omitempty"`
	Secret        string         `json:"secret,omitempty"`
	Path          string         `json:"path,omitempty"`
	EngineConfig  map[string]any `json:"engine_config,omitempty"`
	Status        string         `json:"status"`
	StatusMessage string         `json:"status_message,omitempty"`
	LastCheck     time.Time      `json:"last_check,omitempty"`
	LatencyMS     float64        `json:"latency_ms,omitempty"`
	RXBytes       uint64         `json:"rx_bytes,omitempty"`
	TXBytes       uint64         `json:"tx_bytes,omitempty"`
	CustomerID    string         `json:"customer_id,omitempty"` // owning customer; empty for operator tunnels
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

// AuditEntry is one immutable record in the panel audit log.
type AuditEntry struct {
	ID     string    `json:"id"`
	Time   time.Time `json:"time"`
	User   string    `json:"user"`
	Action string    `json:"action"`
	Target string    `json:"target,omitempty"`
	Detail string    `json:"detail,omitempty"`
	IP     string    `json:"ip,omitempty"`
}

// AgentTunnelStatus is reported by a node for one applied tunnel.
type AgentTunnelStatus struct {
	ID         string    `json:"id"`
	Engine     string    `json:"engine"`
	Active     bool      `json:"active"`
	Status     string    `json:"status"`
	Message    string    `json:"message,omitempty"`
	TargetPort int       `json:"target_port,omitempty"`
	LatencyMS  float64   `json:"latency_ms,omitempty"`
	RXBytes    uint64    `json:"rx_bytes,omitempty"`
	TXBytes    uint64    `json:"tx_bytes,omitempty"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// AgentStatus is the status payload returned by a node agent.
type AgentStatus struct {
	NodeID       string                       `json:"node_id"`
	NodeName     string                       `json:"node_name"`
	Version      string                       `json:"version"`
	Time         time.Time                    `json:"time"`
	Metrics      Metrics                      `json:"metrics"`
	Tunnels      map[string]AgentTunnelStatus `json:"tunnels"`
	HubReachable bool                         `json:"hub_reachable"`
	HubLatencyMS float64                      `json:"hub_latency_ms"`
}

// ApplyRequest is sent by the hub to a node agent to build or update a tunnel.
type ApplyRequest struct {
	Tunnel       Tunnel `json:"tunnel"`
	HubPublicIP  string `json:"hub_public_ip"`
	HubGreIP     string `json:"hub_gre_ip"`
	NodePublicIP string `json:"node_public_ip"`
	NodeGreIP    string `json:"node_gre_ip"`
}

// SetupBundle is exchanged between servers during setup.
type SetupBundle struct {
	Kind        string    `json:"kind"`
	Version     int       `json:"version"`
	HubPublicIP string    `json:"hub_public_ip"`
	HubAgentURL string    `json:"hub_agent_url"`
	HubToken    string    `json:"hub_token,omitempty"`
	Node        Node      `json:"node"`
	CreatedAt   time.Time `json:"created_at"`
}

// PathTestResult summarizes a path measurement between two hosts.
type PathTestResult struct {
	Target    string    `json:"target"`
	Reachable bool      `json:"reachable"`
	Samples   []float64 `json:"samples,omitempty"`
	MinMS     float64   `json:"min_ms"`
	AvgMS     float64   `json:"avg_ms"`
	MaxMS     float64   `json:"max_ms"`
	JitterMS  float64   `json:"jitter_ms"`
	LossPct   float64   `json:"loss_pct"`
	Message   string    `json:"message,omitempty"`
	TestedAt  time.Time `json:"tested_at"`
}

// NewID returns a short random identifier with a readable prefix.
func NewID(prefix string) string {
	return prefix + "_" + strings.ToLower(strings.TrimSpace(randutil.Hex(6)))
}
